import { afterEach, describe, expect, it, vi } from 'vitest';
import { FormatterClient } from '@/lib/terminal/ptyfmt';
import type { PtyFormatRequest, PtyFormatResponse } from '@/lib/terminal/ptyfmt-protocol';

class FakeWorker {
  readonly posted: PtyFormatRequest[] = [];
  terminated = false;
  transform: (bytes: Uint8Array) => Uint8Array = (bytes) => bytes;
  respond = true;
  private readonly listeners = new Map<string, ((event: MessageEvent | Event) => void)[]>();

  addEventListener(type: string, listener: (event: MessageEvent | Event) => void): void {
    const listeners = this.listeners.get(type) ?? [];
    listeners.push(listener);
    this.listeners.set(type, listeners);
  }

  postMessage(message: PtyFormatRequest): void {
    this.posted.push(message);
    if (!this.respond) return;
    if (message.type === 'format') {
      const bytes = this.transform(message.bytes);
      queueMicrotask(() => this.emit({ type: 'result', seq: message.seq, bytes }));
    } else if (message.type === 'flush') {
      queueMicrotask(() => this.emit({ type: 'result', seq: message.seq, bytes: new Uint8Array([0x0a]) }));
    }
  }

  emit(message: PtyFormatResponse): void {
    for (const listener of this.listeners.get('message') ?? []) {
      listener({ data: message } as MessageEvent);
    }
  }

  fail(): void {
    for (const listener of this.listeners.get('error') ?? []) listener(new Event('error'));
  }

  terminate(): void {
    this.terminated = true;
  }
}

function client(fake: FakeWorker): FormatterClient {
  return new FormatterClient(() => fake as unknown as Worker);
}

const bytes = (...values: number[]) => new Uint8Array(values);

afterEach(() => {
  vi.useRealTimers();
});

describe('local formatter client', () => {
  it('creates a worker session with the highlight preference', () => {
    const fake = new FakeWorker();
    const session = client(fake).create(false);

    expect(session).not.toBeNull();
    expect(fake.posted[0]).toEqual({ type: 'create', id: session!.id, highlight: false });
  });

  it('returns null when the browser cannot spawn a worker', () => {
    expect(new FormatterClient(() => null).create(true)).toBeNull();
  });

  it('returns null when spawning throws', () => {
    const spawn = () => {
      throw new Error('blocked');
    };
    expect(new FormatterClient(spawn).create(true)).toBeNull();
  });

  it('resolves formatted bytes from the worker', async () => {
    const fake = new FakeWorker();
    fake.transform = (input) => new Uint8Array([...input].map((value) => value + 1));
    const session = client(fake).create(true)!;

    const output = await session.format(bytes(1, 2, 3));

    expect(Array.from(output)).toEqual([2, 3, 4]);
  });

  it('keeps concurrent formats in call order by serialising them', async () => {
    const fake = new FakeWorker();
    const session = client(fake).create(true)!;

    const first = session.format(bytes(1));
    const second = session.format(bytes(2));
    await Promise.resolve();

    expect(fake.posted.filter((message) => message.type === 'format')).toHaveLength(1);

    await expect(first).resolves.toEqual(bytes(1));
    await expect(second).resolves.toEqual(bytes(2));
    expect(fake.posted.filter((message) => message.type === 'format')).toHaveLength(2);
  });

  it('falls back to the raw bytes when the wasm breaks', async () => {
    const fake = new FakeWorker();
    fake.respond = false;
    const session = client(fake).create(true)!;

    const pending = session.format(bytes(7, 8));
    fake.emit({ type: 'broken', message: 'no wasm' });

    await expect(pending).resolves.toEqual(bytes(7, 8));
    expect(fake.terminated).toBe(true);
    await expect(session.format(bytes(9))).resolves.toEqual(bytes(9));
  });

  it('falls back to the raw bytes when the worker errors', async () => {
    const fake = new FakeWorker();
    fake.respond = false;
    const session = client(fake).create(true)!;

    const pending = session.format(bytes(4, 5));
    fake.fail();

    await expect(pending).resolves.toEqual(bytes(4, 5));
    expect(fake.terminated).toBe(true);
  });

  it('forwards typing, reset, highlight and release to the worker', async () => {
    const fake = new FakeWorker();
    const session = client(fake).create(true)!;

    session.typed(bytes(0x68));
    session.reset();
    session.setHighlight(false);
    session.release();
    await Promise.resolve();

    const id = session.id;
    expect(fake.posted).toContainEqual({ type: 'typed', id, bytes: bytes(0x68) });
    expect(fake.posted).toContainEqual({ type: 'reset', id });
    expect(fake.posted).toContainEqual({ type: 'highlight', id, highlight: false });
    expect(fake.posted).toContainEqual({ type: 'release', id });
  });

  it('flushes a buffered partial after the stream goes quiet', async () => {
    vi.useFakeTimers();
    const fake = new FakeWorker();
    const session = client(fake).create(true)!;
    const flushed = vi.fn();
    session.onFlush(flushed);

    await session.format(bytes(0x7b));
    expect(fake.posted.some((message) => message.type === 'flush')).toBe(false);

    await vi.advanceTimersByTimeAsync(250);

    expect(fake.posted.some((message) => message.type === 'flush')).toBe(true);
    expect(flushed).toHaveBeenCalledWith(bytes(0x0a));
  });

  it('does not deliver a late flush after release', async () => {
    vi.useFakeTimers();
    const fake = new FakeWorker();
    const session = client(fake).create(true)!;
    const flushed = vi.fn();
    session.onFlush(flushed);

    await session.format(bytes(0x7b));
    session.release();
    await vi.advanceTimersByTimeAsync(500);

    expect(flushed).not.toHaveBeenCalled();
  });
});
