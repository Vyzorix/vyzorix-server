import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import {
  PTY_CHANNEL,
  PtyFrameType,
  decodeFrame,
  decodeResize,
  decodeSessionData,
  decodeSessionOpen,
  encodeFrame,
  encodeResize,
  encodeSessionData,
  encodeSessionOpen,
  type SessionIdentity,
} from '@/lib/terminal/frames';

interface GoldenCase {
  name: string;
  channel: number;
  type: number;
  sessionId: string;
  dataHex?: string;
  rows?: number;
  cols?: number;
  identity?: SessionIdentity;
  frameHex: string;
}

const fixture = JSON.parse(
  readFileSync(resolve(process.cwd(), '../../apps/api/internal/ws/testdata/pty_frames.json'), 'utf8'),
) as { cases: GoldenCase[] };

function fromHex(value: string): Uint8Array {
  const bytes = new Uint8Array(value.length / 2);
  for (let index = 0; index < bytes.length; index += 1) {
    bytes[index] = Number.parseInt(value.slice(index * 2, index * 2 + 2), 16);
  }
  return bytes;
}

function toHex(value: Uint8Array): string {
  return Array.from(value, (byte) => byte.toString(16).padStart(2, '0')).join('');
}

describe('pty frame golden vectors shared with the Go encoder', () => {
  it('has cases', () => {
    expect(fixture.cases.length).toBeGreaterThan(0);
  });

  for (const golden of fixture.cases) {
    it(`decodes and re-encodes ${golden.name}`, () => {
      const frame = decodeFrame(fromHex(golden.frameHex));
      expect(frame.channel).toBe(golden.channel);
      expect(frame.type).toBe(golden.type);

      let rebuilt: Uint8Array;
      if (golden.type === PtyFrameType.Open) {
        const open = decodeSessionOpen(frame.payload);
        expect(open.sessionId).toBe(golden.sessionId);
        expect(open.rows).toBe(golden.rows);
        expect(open.cols).toBe(golden.cols);
        expect(open.identity).toEqual(golden.identity ?? null);
        rebuilt = encodeFrame(
          PTY_CHANNEL,
          PtyFrameType.Open,
          encodeSessionOpen(open.sessionId, open.rows, open.cols, open.identity ?? undefined),
        );
      } else if (golden.type === PtyFrameType.Resize) {
        const { sessionId, data } = decodeSessionData(frame.payload);
        const { rows, cols } = decodeResize(data);
        expect(sessionId).toBe(golden.sessionId);
        expect({ rows, cols }).toEqual({ rows: golden.rows, cols: golden.cols });
        rebuilt = encodeFrame(PTY_CHANNEL, PtyFrameType.Resize, encodeSessionData(sessionId, encodeResize(rows, cols)));
      } else {
        const { sessionId, data } = decodeSessionData(frame.payload);
        expect(sessionId).toBe(golden.sessionId);
        expect(toHex(data)).toBe(golden.dataHex ?? '');
        rebuilt = encodeFrame(PTY_CHANNEL, golden.type, encodeSessionData(sessionId, data));
      }

      expect(toHex(rebuilt)).toBe(golden.frameHex);
    });
  }
});
