import { describe, expect, it } from 'vitest';
import { annexbToAvcc, avcDescription, parseScreenConfig } from '@/lib/screens/frames';

const SPS = new Uint8Array([0, 0, 0, 1, 0x67, 0x42, 0x00, 0x1e]);
const PPS = new Uint8Array([0, 0, 0, 1, 0x68, 0xce, 0x3c, 0x80]);

function configPayload(screenId: string): Uint8Array {
  const id = new TextEncoder().encode(screenId);
  const payload = new Uint8Array(1 + id.length + 2 + SPS.length + 2 + PPS.length);
  let offset = 0;
  payload[offset++] = id.length;
  payload.set(id, offset);
  offset += id.length;
  payload[offset++] = (SPS.length >> 8) & 0xff;
  payload[offset++] = SPS.length & 0xff;
  payload.set(SPS, offset);
  offset += SPS.length;
  payload[offset++] = (PPS.length >> 8) & 0xff;
  payload[offset++] = PPS.length & 0xff;
  payload.set(PPS, offset);

  return payload;
}

describe('screen frames', () => {
  it('parses the helper config frame', () => {
    const config = parseScreenConfig(configPayload('s1'));

    expect(config.screenId).toBe('s1');
    expect(Array.from(config.csd0)).toEqual(Array.from(SPS));
    expect(Array.from(config.csd1)).toEqual(Array.from(PPS));
  });

  it('builds an AVCDecoderConfigurationRecord', () => {
    const description = avcDescription(SPS, PPS);

    expect(description[0]).toBe(1);
    expect(description[1]).toBe(0x42);
    expect(description[5]).toBe(0xe1);
    expect(description[6]).toBe(0);
    expect(description[7]).toBe(SPS.length - 4);
    expect(description[8 + (SPS.length - 4)]).toBe(1);
  });

  it('converts Annex-B NAL units to AVCC', () => {
    const annexb = new Uint8Array([0, 0, 0, 1, 0x65, 0xaa, 0xbb, 0, 0, 0, 1, 0x41, 0xcc]);
    const avcc = annexbToAvcc(annexb);

    expect(Array.from(avcc)).toEqual([
      0, 0, 0, 3, 0x65, 0xaa, 0xbb, 0, 0, 0, 2, 0x41, 0xcc,
    ]);
  });
});
