export const PTY_FRAME_HEADER_SIZE = 4;
export const MAX_PTY_PAYLOAD = 64 * 1024;
export const MAX_PTY_SESSION_ID_LEN = 64;

export const PTY_CHANNEL = 0x01;

export const PtyFrameType = {
  Data: 0x01,
  Ack: 0x02,
  Open: 0x03,
  Close: 0x04,
  Resize: 0x05,
  Error: 0x06,
} as const;

export type PtyFrameTypeValue = (typeof PtyFrameType)[keyof typeof PtyFrameType];

export interface PtyFrame {
  channel: number;
  type: number;
  payload: Uint8Array;
}

export interface SessionIdentity {
  user: string;
  name: string;
  email: string;
  org: string;
  orgName: string;
  role: string;
  roleLabel: string;
  allowlist: string[];
  tier: number;
  expiresAt: number;
}

export interface SessionOpen {
  sessionId: string;
  rows: number;
  cols: number;
  identity: SessionIdentity | null;
}

export type PtyControlMessage =
  | { type: 'pty_open'; sessionId: string; record: boolean; ttlSeconds?: number; highlight?: boolean }
  | { type: 'pty_options'; sessionId: string; highlight: boolean }
  | { type: 'pty_resize'; sessionId: string; rows: number; cols: number }
  | { type: 'pty_ack'; sessionId: string; credits: number }
  | { type: 'pty_close'; sessionId: string; reason: string };

export type PtyServerMessage =
  | { type: 'pty_opened'; sessionId: string; expiresAt?: number }
  | { type: 'pty_closed'; sessionId: string; reason: string }
  | { type: 'pty_error'; sessionId: string; error: string }

  | { type: 'hello_ok'; deviceId: string };

export class PtyFrameError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'PtyFrameError';
  }
}

const encoder = new TextEncoder();
const decoder = new TextDecoder();

function sessionIdBytes(sessionId: string): Uint8Array {
  const id = encoder.encode(sessionId);
  if (id.length === 0 || id.length > MAX_PTY_SESSION_ID_LEN) {
    throw new PtyFrameError('pty session id length is invalid');
  }
  return id;
}

export function encodeFrame(channel: number, type: number, payload: Uint8Array): Uint8Array {
  if (payload.length > MAX_PTY_PAYLOAD) {
    throw new PtyFrameError('pty payload exceeds maximum');
  }
  const out = new Uint8Array(PTY_FRAME_HEADER_SIZE + payload.length);
  out[0] = channel & 0xff;
  out[1] = type & 0xff;
  new DataView(out.buffer).setUint16(2, payload.length, false);
  out.set(payload, PTY_FRAME_HEADER_SIZE);
  return out;
}

export function decodeFrame(raw: Uint8Array): PtyFrame {
  if (raw.length < PTY_FRAME_HEADER_SIZE) {
    throw new PtyFrameError('pty frame shorter than header');
  }
  const length = new DataView(raw.buffer, raw.byteOffset, raw.byteLength).getUint16(2, false);
  if (length > MAX_PTY_PAYLOAD) {
    throw new PtyFrameError('pty frame exceeds maximum payload');
  }
  if (raw.length < PTY_FRAME_HEADER_SIZE + length) {
    throw new PtyFrameError('pty frame declares more payload than it carries');
  }
  return {
    channel: raw[0] ?? 0,
    type: raw[1] ?? 0,
    payload: raw.subarray(PTY_FRAME_HEADER_SIZE, PTY_FRAME_HEADER_SIZE + length),
  };
}

export function encodeResize(rows: number, cols: number): Uint8Array {
  const out = new Uint8Array(4);
  const view = new DataView(out.buffer);
  view.setUint16(0, rows, false);
  view.setUint16(2, cols, false);
  return out;
}

export function decodeResize(payload: Uint8Array): { rows: number; cols: number } {
  if (payload.length < 4) {
    throw new PtyFrameError('pty resize payload shorter than 4 bytes');
  }
  const view = new DataView(payload.buffer, payload.byteOffset, payload.byteLength);
  return { rows: view.getUint16(0, false), cols: view.getUint16(2, false) };
}

export function encodeSessionData(sessionId: string, data: Uint8Array): Uint8Array {
  const id = sessionIdBytes(sessionId);
  const out = new Uint8Array(1 + id.length + data.length);
  out[0] = id.length;
  out.set(id, 1);
  out.set(data, 1 + id.length);
  return out;
}

export function decodeSessionData(payload: Uint8Array): { sessionId: string; data: Uint8Array } {
  if (payload.length < 1) {
    throw new PtyFrameError('pty session header missing');
  }
  const idLen = payload[0] ?? 0;
  if (idLen === 0 || idLen > MAX_PTY_SESSION_ID_LEN || payload.length < 1 + idLen) {
    throw new PtyFrameError('pty session header is invalid');
  }
  return {
    sessionId: decoder.decode(payload.subarray(1, 1 + idLen)),
    data: payload.subarray(1 + idLen),
  };
}

export function encodeSessionOpen(
  sessionId: string,
  rows: number,
  cols: number,
  identity?: SessionIdentity,
): Uint8Array {
  const size = encodeResize(rows, cols);
  const identityBytes = identity ? encoder.encode(JSON.stringify(identity)) : new Uint8Array(0);
  const body = new Uint8Array(size.length + identityBytes.length);
  body.set(size, 0);
  body.set(identityBytes, size.length);
  return encodeSessionData(sessionId, body);
}

export function decodeSessionOpen(payload: Uint8Array): SessionOpen {
  const { sessionId, data } = decodeSessionData(payload);
  const { rows, cols } = decodeResize(data);
  const rest = data.subarray(4);
  if (rest.length === 0) {
    return { sessionId, rows, cols, identity: null };
  }
  try {
    return { sessionId, rows, cols, identity: JSON.parse(decoder.decode(rest)) as SessionIdentity };
  } catch {
    return { sessionId, rows, cols, identity: null };
  }
}

export function encodeDataFrame(sessionId: string, data: Uint8Array): Uint8Array {
  return encodeFrame(PTY_CHANNEL, PtyFrameType.Data, encodeSessionData(sessionId, data));
}

export function encodeResizeFrame(sessionId: string, rows: number, cols: number): Uint8Array {
  return encodeFrame(PTY_CHANNEL, PtyFrameType.Resize, encodeSessionData(sessionId, encodeResize(rows, cols)));
}

export function encodeCloseFrame(sessionId: string): Uint8Array {
  return encodeFrame(PTY_CHANNEL, PtyFrameType.Close, encodeSessionData(sessionId, new Uint8Array(0)));
}

export function encodeControl(message: PtyControlMessage): string {
  return JSON.stringify(message);
}

export function parseServerMessage(raw: string): PtyServerMessage | null {
  try {
    const parsed = JSON.parse(raw) as { type?: unknown };
    if (parsed && parsed.type === 'hello_ok') {
      return parsed as PtyServerMessage;
    }
    if (parsed && typeof parsed.type === 'string' && parsed.type.startsWith('pty_')) {
      return parsed as PtyServerMessage;
    }
  } catch {
    return null;
  }
  return null;
}
