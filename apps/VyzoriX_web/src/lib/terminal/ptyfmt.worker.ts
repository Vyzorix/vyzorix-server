import type { PtyFormatRequest, PtyFormatResponse } from './ptyfmt-protocol';

interface PtyFormatApi {
  create(highlight: boolean): number;
  format(handle: number, bytes: Uint8Array): Uint8Array;
  flush(handle: number): Uint8Array;
  typed(handle: number, bytes: Uint8Array): void;
  highlight(handle: number, on: boolean): void;
  reset(handle: number): void;
  release(handle: number): void;
}

interface GoRuntime {
  importObject: WebAssembly.Imports;
  run(instance: WebAssembly.Instance): Promise<void>;
}

interface WorkerScope {
  readonly location: { readonly origin: string };
  postMessage(message: PtyFormatResponse, transfer?: Transferable[]): void;
  onmessage: ((event: MessageEvent<PtyFormatRequest>) => void) | null;
}

const scope = self as unknown as WorkerScope;

const handles = new Map<number, number>();
let formatter: PtyFormatApi | null = null;
let failure: string | null = null;
let loading: Promise<PtyFormatApi> | null = null;
let queue: Promise<void> = Promise.resolve();

function post(message: PtyFormatResponse, transfer: Transferable[] = []): void {
  scope.postMessage(message, transfer);
}

function describe(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

async function load(): Promise<PtyFormatApi> {
  if (formatter) return formatter;
  if (failure) throw new Error(failure);

  loading ??= start();
  try {
    return await loading;
  } catch (error) {
    failure = describe(error);
    throw error;
  }
}

async function start(): Promise<PtyFormatApi> {
  const base = new URL(import.meta.env.BASE_URL || '/', scope.location.origin);

  await import( new URL('wasm/wasm_exec.js', base).href);

  const Runtime = (globalThis as unknown as { Go?: new () => GoRuntime }).Go;
  if (!Runtime) throw new Error('the Go runtime shim did not load');

  const runtime = new Runtime();
  const instance = await instantiate(new URL('wasm/ptyfmt.wasm', base), runtime.importObject);
  void runtime.run(instance);

  const api = (globalThis as unknown as { vyzorixPtyFormat?: PtyFormatApi }).vyzorixPtyFormat;
  if (!api) throw new Error('the formatter did not register');

  formatter = api;
  return api;
}

async function instantiate(url: URL, imports: WebAssembly.Imports): Promise<WebAssembly.Instance> {
  const response = await fetch(url, { credentials: 'omit' });
  if (!response.ok) throw new Error(`ptyfmt.wasm answered ${response.status}`);

  try {
    return (await WebAssembly.instantiateStreaming(response, imports)).instance;
  } catch {

    const bytes = await fetch(url, { credentials: 'omit' }).then((retry) => retry.arrayBuffer());
    return (await WebAssembly.instantiate(bytes, imports)).instance;
  }
}

async function handle(request: PtyFormatRequest): Promise<void> {
  const api = await load();

  switch (request.type) {
    case 'create': {
      handles.set(request.id, api.create(request.highlight));
      return;
    }
    case 'format': {
      const handle = handles.get(request.id);
      const bytes = handle === undefined ? request.bytes : api.format(handle, request.bytes);
      post({ type: 'result', seq: request.seq, bytes }, [bytes.buffer as ArrayBuffer]);
      return;
    }
    case 'flush': {
      const handle = handles.get(request.id);
      const bytes = handle === undefined ? new Uint8Array(0) : api.flush(handle);
      post({ type: 'result', seq: request.seq, bytes }, [bytes.buffer as ArrayBuffer]);
      return;
    }
    case 'typed': {
      const handle = handles.get(request.id);
      if (handle !== undefined) api.typed(handle, request.bytes);
      return;
    }
    case 'highlight': {
      const handle = handles.get(request.id);
      if (handle !== undefined) api.highlight(handle, request.highlight);
      return;
    }
    case 'reset': {
      const handle = handles.get(request.id);
      if (handle !== undefined) api.reset(handle);
      return;
    }
    case 'release': {
      const handle = handles.get(request.id);
      if (handle !== undefined) {
        api.release(handle);
        handles.delete(request.id);
      }
      return;
    }
  }
}

scope.onmessage = (event: MessageEvent<PtyFormatRequest>) => {
  const request = event.data;
  queue = queue.then(() => handle(request)).catch((error: unknown) => {
    post({ type: 'broken', message: describe(error) });
  });
};
