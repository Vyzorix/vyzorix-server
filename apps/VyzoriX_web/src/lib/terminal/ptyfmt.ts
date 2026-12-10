import type { PtyFormatRequest, PtyFormatResponse } from './ptyfmt-protocol';

const FLUSH_IDLE_MS = 250;

const EMPTY = new Uint8Array(0);

export type FormatterWorkerFactory = () => Worker | null;

interface Pending {
  resolve: (bytes: Uint8Array) => void;
  input: Uint8Array;
}

export class FormatterClient {
  private worker: Worker | null | undefined;
  private broken = false;
  private nextId = 1;
  private nextSeq = 1;
  private readonly pending = new Map<number, Pending>();

  constructor(private readonly spawn: FormatterWorkerFactory) {}

  create(highlight: boolean): FormatterSession | null {
    const worker = this.ensure();
    if (!worker) return null;

    const id = this.nextId++;
    worker.postMessage({ type: 'create', id, highlight } satisfies PtyFormatRequest);

    return new FormatterSession(this, id);
  }

  format(id: number, bytes: Uint8Array): Promise<Uint8Array> {
    return this.request(bytes, (seq) => ({ type: 'format', id, seq, bytes }));
  }

  flush(id: number): Promise<Uint8Array> {
    return this.request(EMPTY, (seq) => ({ type: 'flush', id, seq }));
  }

  typed(id: number, bytes: Uint8Array): void {
    this.send({ type: 'typed', id, bytes });
  }

  highlight(id: number, on: boolean): void {
    this.send({ type: 'highlight', id, highlight: on });
  }

  reset(id: number): void {
    this.send({ type: 'reset', id });
  }

  release(id: number): void {
    this.send({ type: 'release', id });
  }

  private request(
    input: Uint8Array,
    build: (seq: number) => PtyFormatRequest,
  ): Promise<Uint8Array> {
    const worker = this.worker;
    if (!worker || this.broken) return Promise.resolve(input);

    const seq = this.nextSeq++;
    return new Promise((resolve) => {
      this.pending.set(seq, { resolve, input });
      worker.postMessage(build(seq));
    });
  }

  private send(request: PtyFormatRequest): void {
    if (!this.worker || this.broken) return;
    this.worker.postMessage(request);
  }

  private ensure(): Worker | null {
    if (this.broken) return null;
    if (this.worker !== undefined) return this.worker;

    try {
      const worker = this.spawn();
      if (!worker) {
        this.broken = true;
        return null;
      }
      worker.addEventListener('message', this.onMessage);
      worker.addEventListener('error', this.onError);
      this.worker = worker;

      return worker;
    } catch {
      this.broken = true;
      return null;
    }
  }

  private readonly onMessage = (event: MessageEvent<PtyFormatResponse>): void => {
    const message = event.data;
    if (message.type === 'broken') {
      this.fail();
      return;
    }

    const pending = this.pending.get(message.seq);
    if (!pending) return;
    this.pending.delete(message.seq);
    pending.resolve(message.bytes);
  };

  private readonly onError = (): void => this.fail();

  private fail(): void {
    this.broken = true;
    this.worker?.terminate();
    this.worker = null;
    for (const pending of this.pending.values()) pending.resolve(pending.input);
    this.pending.clear();
  }
}

export class FormatterSession {
  private chain: Promise<void> = Promise.resolve();
  private timer: ReturnType<typeof setTimeout> | null = null;
  private flushHandler: ((bytes: Uint8Array) => void) | null = null;
  private released = false;

  constructor(
    private readonly client: FormatterClient,
    readonly id: number,
  ) {}

  onFlush(handler: (bytes: Uint8Array) => void): void {
    this.flushHandler = handler;
  }

  format(bytes: Uint8Array): Promise<Uint8Array> {
    if (this.released) return Promise.resolve(bytes);

    const result = this.enqueue(() => this.client.format(this.id, bytes));

    void result.then(
      () => {
        if (!this.released) this.scheduleFlush();
      },
      () => undefined,
    );

    return result;
  }

  typed(bytes: Uint8Array): void {
    if (!this.released) this.client.typed(this.id, bytes);
  }

  setHighlight(on: boolean): void {
    if (!this.released) this.client.highlight(this.id, on);
  }

  reset(): void {
    if (this.released) return;
    this.clearFlush();
    this.client.reset(this.id);
  }

  release(): void {
    if (this.released) return;
    this.released = true;
    this.clearFlush();
    void this.enqueue(() => {
      this.client.release(this.id);
      return Promise.resolve(EMPTY);
    });
  }

  private enqueue<T>(task: () => Promise<T>): Promise<T> {
    const run = this.chain.then(task);
    this.chain = run.then(
      () => undefined,
      () => undefined,
    );

    return run;
  }

  private scheduleFlush(): void {
    this.clearFlush();
    this.timer = setTimeout(() => {
      this.timer = null;

      void this.enqueue(async () => {
        const bytes = await this.client.flush(this.id);
        if (bytes.length > 0 && !this.released) this.flushHandler?.(bytes);
      });
    }, FLUSH_IDLE_MS);
  }

  private clearFlush(): void {
    if (this.timer === null) return;
    clearTimeout(this.timer);
    this.timer = null;
  }
}

export function spawnFormatterWorker(): Worker | null {
  if (typeof Worker === 'undefined') return null;

  return new Worker(new URL('./ptyfmt.worker.ts', import.meta.url), { type: 'module' });
}

let shared: FormatterClient | null = null;

export function getFormatterClient(): FormatterClient {
  shared ??= new FormatterClient(spawnFormatterWorker);

  return shared;
}
