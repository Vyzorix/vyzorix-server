const MAX_BYTES = 256 * 1024;

const buffers = new Map<string, Uint8Array>();

function concat(existing: Uint8Array | undefined, chunk: Uint8Array): Uint8Array {
  if (!existing || existing.length === 0) return chunk.slice();
  const next = new Uint8Array(existing.length + chunk.length);
  next.set(existing, 0);
  next.set(chunk, existing.length);
  return next;
}

export function appendTerminalOutput(sessionId: string, chunk: Uint8Array): void {
  if (!sessionId || chunk.length === 0) return;

  let next = concat(buffers.get(sessionId), chunk);
  if (next.length > MAX_BYTES) {
    let start = next.length - MAX_BYTES;
    const newline = next.indexOf(0x0a, start);
    if (newline >= 0) start = newline + 1;
    next = next.slice(start);
  }
  buffers.set(sessionId, next);
}

export function getTerminalOutput(sessionId: string): Uint8Array | null {
  const value = buffers.get(sessionId);
  return value && value.length > 0 ? value : null;
}

export function clearTerminalOutput(sessionId: string): void {
  buffers.delete(sessionId);
}
