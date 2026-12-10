import { describe, expect, it } from 'vitest';
import {
  establishChannel,
  fingerprintOf,
  fromBase64Url,
  handshakeTranscript,
  pemToDer,
  toBase64Url,
} from '@/lib/terminal/local-crypto';
import { simulateDevice } from './local-device-sim';

const DEVICE_ID = 'device-1';
const ORIGIN = 'http://127.0.0.1:8765';

function handshakeFetch(
  respond: (clientPub: string, nonce: string) => Promise<Record<string, unknown>>,
): typeof fetch {
  return (async (_input: RequestInfo | URL, init?: RequestInit) => {
    const request = JSON.parse(String(init?.body)) as { clientPub: string; nonce: string };
    const body = await respond(request.clientPub, request.nonce);

    return new Response(JSON.stringify(body), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    });
  }) as typeof fetch;
}

describe('local channel', () => {
  it('authenticates the device and round-trips both directions', async () => {
    const device = await simulateDevice();
    let channel: Awaited<ReturnType<typeof device.respond>>['channel'] | null = null;

    const client = await establishChannel(
      DEVICE_ID,
      ORIGIN,
      device.fingerprint,
      handshakeFetch(async (clientPub, nonce) => {
        const answer = await device.respond(clientPub, nonce, DEVICE_ID);
        channel = answer.channel;

        return answer.body;
      }),
    );

    expect(client.channelId).toBeTruthy();
    expect(client.deviceKeyFingerprint).toBe(device.fingerprint);

    const toDevice = new TextEncoder().encode('{"type":"hello","grant":"lease"}');
    const sealedForDevice = await client.seal('http', toDevice);
    expect(Array.from((await channel!.open('http', sealedForDevice)) ?? [])).toEqual(
      Array.from(toDevice),
    );

    const toConsole = new TextEncoder().encode('{"status":200}');
    const sealedForConsole = await channel!.seal('http', toConsole);
    expect(Array.from((await client.open('http', sealedForConsole)) ?? [])).toEqual(
      Array.from(toConsole),
    );
  });

  it('refuses a device whose key is not the one the lease names', async () => {
    const device = await simulateDevice();

    await expect(
      establishChannel(
        DEVICE_ID,
        ORIGIN,
        'a-different-fingerprint',
        handshakeFetch(async (clientPub, nonce) => (await device.respond(clientPub, nonce, DEVICE_ID)).body),
      ),
    ).rejects.toThrow(/does not match the one this lease names/);
  });

  it('refuses a handshake whose signature does not cover our key', async () => {
    const device = await simulateDevice();
    const impostor = await simulateDevice();

    await expect(
      establishChannel(
        DEVICE_ID,
        ORIGIN,
        device.fingerprint,
        handshakeFetch(async (clientPub, nonce) => {

          const body = (await device.respond(clientPub, nonce, DEVICE_ID)).body;
          const forged = (await impostor.respond(clientPub, nonce, DEVICE_ID)).body;

          return { ...body, signature: forged.signature };
        }),
      ),
    ).rejects.toThrow(/could not prove it holds the leased key/);
  });

  it('refuses to run without a lease fingerprint', async () => {
    await expect(establishChannel(DEVICE_ID, ORIGIN, '', handshakeFetch(async () => ({})))).rejects.toThrow(
      /does not name a device key/,
    );
  });

  it('drops a tampered envelope instead of opening it', async () => {
    const device = await simulateDevice();
    let channel: Awaited<ReturnType<typeof device.respond>>['channel'] | null = null;
    const client = await establishChannel(
      DEVICE_ID,
      ORIGIN,
      device.fingerprint,
      handshakeFetch(async (clientPub, nonce) => {
        const answer = await device.respond(clientPub, nonce, DEVICE_ID);
        channel = answer.channel;

        return answer.body;
      }),
    );

    const sealed = await client.seal('ws', new TextEncoder().encode('keystroke'));
    sealed[sealed.length - 1] = (sealed[sealed.length - 1] ?? 0) ^ 0xff;

    expect(await channel!.open('ws', sealed)).toBeNull();
  });

  it('drops a replayed device message', async () => {
    const device = await simulateDevice();
    let channel: Awaited<ReturnType<typeof device.respond>>['channel'] | null = null;
    const client = await establishChannel(
      DEVICE_ID,
      ORIGIN,
      device.fingerprint,
      handshakeFetch(async (clientPub, nonce) => {
        const answer = await device.respond(clientPub, nonce, DEVICE_ID);
        channel = answer.channel;

        return answer.body;
      }),
    );

    const sealed = await channel!.seal('http', new TextEncoder().encode('{"status":200}'));
    expect(await client.open('http', sealed)).not.toBeNull();

    expect(await client.open('http', sealed)).toBeNull();
  });

  it('computes the fingerprint over the key, not the PEM text', async () => {
    const device = await simulateDevice();
    const reformatted = device.deviceKeyPem.replace(/\n/g, '\r\n');

    expect(await fingerprintOf(reformatted)).toBe(device.fingerprint);
    expect(pemToDer(device.deviceKeyPem).length).toBeGreaterThan(0);
  });

  it('builds the transcript both sides sign', () => {
    expect(handshakeTranscript('d', 'c', 's', 'n')).toBe('vyzorix-local-channel-v1|d|c|s|n');
  });

  it('round-trips base64url without padding', () => {
    const bytes = new Uint8Array([0, 1, 2, 250, 251, 252]);

    expect(toBase64Url(bytes)).not.toContain('=');
    expect(fromBase64Url(toBase64Url(bytes))).toEqual(bytes);
  });
});
