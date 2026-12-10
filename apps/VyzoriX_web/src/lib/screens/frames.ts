export const SCREEN_CHANNEL = 0x02;

export const ScreenFrameType = {
  VideoConfig: 0x01,
  VideoFrame: 0x02,
  JpegFrame: 0x03,
  Input: 0x04,
  Ack: 0x05,
  Error: 0x06,
  Icon: 0x07,
} as const;

export type ScreenFrameTypeValue = (typeof ScreenFrameType)[keyof typeof ScreenFrameType];

export interface ScreenFrame {
  channel: number;
  type: number;
  payload: Uint8Array;
}

export class ScreenFrameError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'ScreenFrameError';
  }
}

export function decodeScreenFrame(raw: Uint8Array): ScreenFrame {
  if (raw.length < 4) throw new ScreenFrameError('screen frame shorter than header');
  const length = ((raw[2] ?? 0) << 8) | (raw[3] ?? 0);
  if (raw.length < 4 + length) throw new ScreenFrameError('screen frame truncated');

  return {
    channel: raw[0] ?? 0,
    type: raw[1] ?? 0,
    payload: raw.subarray(4, 4 + length),
  };
}

export function splitScreenId(payload: Uint8Array): { screenId: string; body: Uint8Array } {
  const idLength = payload[0] ?? 0;
  if (payload.length < 1 + idLength) throw new ScreenFrameError('screen id truncated');

  return {
    screenId: new TextDecoder().decode(payload.subarray(1, 1 + idLength)),
    body: payload.subarray(1 + idLength),
  };
}

export function encodeScreenInput(
  screenId: string,
  action: number,
  x: number,
  y: number,
  x2 = 0,
  y2 = 0,
  durationMs = 0,
): Uint8Array {
  const id = new TextEncoder().encode(screenId);
  const payload = new Uint8Array(1 + id.length + 11);
  payload[0] = id.length;
  payload.set(id, 1);
  const offset = 1 + id.length;
  payload[offset] = action;
  const put = (at: number, value: number) => {
    payload[at] = (value >> 8) & 0xff;
    payload[at + 1] = value & 0xff;
  };
  put(offset + 1, x);
  put(offset + 3, y);
  put(offset + 5, x2);
  put(offset + 7, y2);
  put(offset + 9, durationMs);

  const frame = new Uint8Array(4 + payload.length);
  frame[0] = SCREEN_CHANNEL;
  frame[1] = ScreenFrameType.Input;
  frame[2] = (payload.length >> 8) & 0xff;
  frame[3] = payload.length & 0xff;
  frame.set(payload, 4);

  return frame;
}

export function isKeyFrame(bytes: Uint8Array): boolean {
  for (let i = 0; i + 4 < bytes.length; i++) {
    if (bytes[i] !== 0 || bytes[i + 1] !== 0 || bytes[i + 2] !== 1) continue;
    const nalType = (bytes[i + 3] ?? 0) & 0x1f;
    if (nalType === 5 || nalType === 7 || nalType === 8) return true;
  }

  return false;
}

export interface ScreenConfig {
  screenId: string;
  csd0: Uint8Array;
  csd1: Uint8Array;
}

export function parseScreenConfig(payload: Uint8Array): ScreenConfig {
  const { screenId, body } = splitScreenId(payload);
  let offset = 0;
  const spsLength = ((body[offset] ?? 0) << 8) | (body[offset + 1] ?? 0);
  offset += 2;
  const csd0 = body.subarray(offset, offset + spsLength);
  offset += spsLength;
  const ppsLength = ((body[offset] ?? 0) << 8) | (body[offset + 1] ?? 0);
  offset += 2;
  const csd1 = body.subarray(offset, offset + ppsLength);

  return { screenId, csd0, csd1 };
}

function stripStartCode(nal: Uint8Array): Uint8Array {
  if (nal.length >= 4 && nal[0] === 0 && nal[1] === 0 && nal[2] === 0 && nal[3] === 1) {
    return nal.subarray(4);
  }
  if (nal.length >= 3 && nal[0] === 0 && nal[1] === 0 && nal[2] === 1) {
    return nal.subarray(3);
  }

  return nal;
}

export function avcDescription(csd0: Uint8Array, csd1: Uint8Array): Uint8Array {
  const sps = stripStartCode(csd0);
  const pps = stripStartCode(csd1);
  if (sps.length < 4 || pps.length === 0) return new Uint8Array(0);

  const out = new Uint8Array(11 + sps.length + pps.length);
  out[0] = 1;
  out[1] = sps[1] ?? 0x42;
  out[2] = sps[2] ?? 0;
  out[3] = sps[3] ?? 0;
  out[4] = 0xff;
  out[5] = 0xe1;
  out[6] = (sps.length >> 8) & 0xff;
  out[7] = sps.length & 0xff;
  out.set(sps, 8);
  let offset = 8 + sps.length;
  out[offset++] = 1;
  out[offset++] = (pps.length >> 8) & 0xff;
  out[offset++] = pps.length & 0xff;
  out.set(pps, offset);

  return out;
}

export function annexbToAvcc(bytes: Uint8Array): Uint8Array {
  const nextStart = (from: number): { index: number; length: number } | null => {
    for (let i = from; i + 3 < bytes.length; i++) {
      if (
        i + 4 <= bytes.length &&
        bytes[i] === 0 &&
        bytes[i + 1] === 0 &&
        bytes[i + 2] === 0 &&
        bytes[i + 3] === 1
      ) {
        return { index: i, length: 4 };
      }
      if (bytes[i] === 0 && bytes[i + 1] === 0 && bytes[i + 2] === 1) {
        return { index: i, length: 3 };
      }
    }

    return null;
  };

  const nals: Uint8Array[] = [];
  let cursor = nextStart(0);
  while (cursor) {
    const start = cursor.index + cursor.length;
    const next = nextStart(start);
    const end = next ? next.index : bytes.length;
    if (end > start) nals.push(bytes.subarray(start, end));
    cursor = next;
  }
  if (nals.length === 0) return bytes;

  const total = nals.reduce((sum, nal) => sum + 4 + nal.length, 0);
  const out = new Uint8Array(total);
  let offset = 0;
  for (const nal of nals) {
    const length = nal.length;
    out[offset] = (length >>> 24) & 0xff;
    out[offset + 1] = (length >>> 16) & 0xff;
    out[offset + 2] = (length >>> 8) & 0xff;
    out[offset + 3] = length & 0xff;
    offset += 4;
    out.set(nal, offset);
    offset += length;
  }

  return out;
}
