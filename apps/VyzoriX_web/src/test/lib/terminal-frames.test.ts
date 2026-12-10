import { describe, expect, it } from 'vitest';
import {
  MAX_PTY_PAYLOAD,
  MAX_PTY_SESSION_ID_LEN,
  PTY_CHANNEL,
  PtyFrameError,
  PtyFrameType,
  decodeFrame,
  decodeResize,
  decodeSessionData,
  decodeSessionOpen,
  encodeCloseFrame,
  encodeDataFrame,
  encodeFrame,
  encodeResize,
  encodeResizeFrame,
  encodeSessionData,
  encodeSessionOpen,
  parseServerMessage,
} from '@/lib/terminal/frames';

const bytes = (...values: number[]) => new Uint8Array(values);

describe('terminal frames', () => {
  it('encodes a data frame with the session prefix in big-endian order', () => {
    expect(Array.from(encodeDataFrame('abc', bytes(0x68, 0x69)))).toEqual([
      0x01, 0x01, 0x00, 0x06,
      0x03, 0x61, 0x62, 0x63,
      0x68, 0x69,
    ]);
  });

  it('round-trips a data frame', () => {
    const frame = decodeFrame(encodeDataFrame('pty_1', bytes(1, 2, 3)));
    expect(frame.channel).toBe(PTY_CHANNEL);
    expect(frame.type).toBe(PtyFrameType.Data);
    expect(Array.from(decodeSessionData(frame.payload).data)).toEqual([1, 2, 3]);
    expect(decodeSessionData(frame.payload).sessionId).toBe('pty_1');
  });

  it('encodes resize as four big-endian bytes', () => {
    expect(Array.from(encodeResize(24, 80))).toEqual([0x00, 0x18, 0x00, 0x50]);
    expect(decodeResize(encodeResize(24, 80))).toEqual({ rows: 24, cols: 80 });
  });

  it('encodes a resize frame for a session', () => {
    const frame = decodeFrame(encodeResizeFrame('s', 24, 80));
    expect(frame.type).toBe(PtyFrameType.Resize);
    expect(Array.from(decodeSessionData(frame.payload).data)).toEqual([0x00, 0x18, 0x00, 0x50]);
  });

  it('encodes a close frame with an empty payload', () => {
    const frame = decodeFrame(encodeCloseFrame('s'));
    expect(frame.type).toBe(PtyFrameType.Close);
    expect(decodeSessionData(frame.payload).data.length).toBe(0);
  });

  it('encodes an OPEN without an identity', () => {
    expect(Array.from(encodeSessionOpen('s', 24, 80))).toEqual([
      0x01, 0x73, 0x00, 0x18, 0x00, 0x50,
    ]);
    expect(decodeSessionOpen(encodeSessionOpen('s', 24, 80))).toEqual({
      sessionId: 's',
      rows: 24,
      cols: 80,
      identity: null,
    });
  });

  it('round-trips an OPEN with an identity', () => {
    const identity = {
      user: 'u1',
      name: 'Oscar',
      email: 'o@example.com',
      org: 'o1',
      orgName: 'Acme',
      role: 'admin',
      roleLabel: 'Admin',
      allowlist: ['battery'],
      tier: 1,
      expiresAt: 123,
    };
    expect(decodeSessionOpen(encodeSessionOpen('s', 10, 20, identity))).toEqual({
      sessionId: 's',
      rows: 10,
      cols: 20,
      identity,
    });
  });

  it('rejects a payload larger than the frame maximum', () => {
    expect(() => encodeFrame(PTY_CHANNEL, PtyFrameType.Data, new Uint8Array(MAX_PTY_PAYLOAD + 1)))
      .toThrow(PtyFrameError);
  });

  it('rejects a frame shorter than the header', () => {
    expect(() => decodeFrame(bytes(1, 2, 3))).toThrow(PtyFrameError);
  });

  it('rejects a frame that declares more payload than it carries', () => {
    expect(() => decodeFrame(bytes(0x01, 0x01, 0x00, 0x05, 0x01))).toThrow(PtyFrameError);
  });

  it('rejects an empty or oversized session id', () => {
    expect(() => encodeSessionData('', bytes(1))).toThrow(PtyFrameError);
    expect(() => encodeSessionData('x'.repeat(MAX_PTY_SESSION_ID_LEN + 1), bytes(1)))
      .toThrow(PtyFrameError);
  });

  it('parses server control messages and ignores anything else', () => {
    expect(parseServerMessage('{"type":"pty_opened","sessionId":"s"}')).toEqual({
      type: 'pty_opened',
      sessionId: 's',
    });
    expect(parseServerMessage('not json')).toBeNull();
    expect(parseServerMessage('{"type":"telemetry"}')).toBeNull();
  });
});
