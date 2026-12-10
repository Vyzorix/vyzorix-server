import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  ensureServerChannel,
  forgetPinnedServerKey,
  getServerChannel,
  pinnedServerKey,
  setE2EEnabled,
} from '@vyzorix/api-client/crypto/server-channel';
import {
  openResponse,
  recoverFromStaleChannel,
  sealRequest,
  serializeBody,
} from '@vyzorix/api-client/rest/sealed';
import { simulateServer, type SimulatedServerChannel } from './server-channel-sim';

const PIN_KEY = 'vyzorix.e2e.server-key';

function handshakeFetch(server: Awaited<ReturnType<typeof simulateServer>>) {
  let channel: SimulatedServerChannel | null = null;

  const fetchMock = vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
    const request = JSON.parse(String(init?.body)) as { clientPub: string; nonce: string };
    const answer = await server.respond(request);
    channel = answer.channel;

    return new Response(JSON.stringify(answer.body), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    });
  });

  return { fetchMock, channel: () => channel };
}

describe('console<->server channel', () => {
  beforeEach(() => {
    window.localStorage.clear();
    setE2EEnabled(true);
    vi.restoreAllMocks();
  });

  afterEach(() => {
    forgetPinnedServerKey();
    setE2EEnabled(true);
  });

  it('authenticates the server, pins its key, and round-trips a body', async () => {
    const server = await simulateServer();
    const { fetchMock, channel } = handshakeFetch(server);
    vi.stubGlobal('fetch', fetchMock);

    const established = await ensureServerChannel();

    expect(established).not.toBeNull();
    expect(pinnedServerKey()).toBe(server.fingerprint);
    expect(established?.fingerprint).toBe(server.fingerprint);

    const body = new TextEncoder().encode('{"hello":"server"}');
    const sealed = await established!.sealBody(body);
    expect(Array.from((await channel()!.openBody(sealed)) ?? [])).toEqual(Array.from(body));

    const reply = new TextEncoder().encode('{"hello":"console"}');
    const sealedReply = await channel()!.sealBody(reply);
    expect(Array.from((await established!.openBody(sealedReply)) ?? [])).toEqual(
      Array.from(reply),
    );
  });

  it('frames a body larger than one envelope', async () => {
    const server = await simulateServer();
    const { fetchMock, channel } = handshakeFetch(server);
    vi.stubGlobal('fetch', fetchMock);

    const established = await ensureServerChannel();

    const body = new Uint8Array(700 * 1024).fill(7);

    const sealed = await established!.sealBody(body);
    expect(sealed.length).toBeGreaterThan(body.length);
    expect(Array.from((await channel()!.openBody(sealed)) ?? [])).toEqual(Array.from(body));
  });

  it('refuses a server whose key does not match the pinned one', async () => {
    const server = await simulateServer();
    const other = await server.fingerprintOfAnotherKey();
    window.localStorage.setItem(PIN_KEY, other);

    const { fetchMock } = handshakeFetch(server);
    vi.stubGlobal('fetch', fetchMock);

    await expect(ensureServerChannel()).rejects.toThrow(/does not match the one this browser pinned/);
    expect(getServerChannel()).toBeNull();
  });

  it('refuses a handshake signed by another key', async () => {
    const server = await simulateServer();
    const impostor = await simulateServer();

    window.localStorage.setItem(PIN_KEY, server.fingerprint);

    const fetchMock = vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
      const request = JSON.parse(String(init?.body)) as { clientPub: string; nonce: string };
      const real = await server.respond(request);
      const forged = await impostor.respond(request);

      return new Response(
        JSON.stringify({ ...real.body, signature: forged.body.signature }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      );
    });
    vi.stubGlobal('fetch', fetchMock);

    await expect(ensureServerChannel()).rejects.toThrow(/could not prove it holds the pinned key/);
  });

  it('treats a server without the channel as a capability gap', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('{"error":"not found"}', { status: 404 })),
    );

    await expect(ensureServerChannel()).resolves.toBeNull();
    expect(getServerChannel()).toBeNull();
  });

  it('does nothing when the channel is disabled', async () => {
    setE2EEnabled(false);

    await expect(ensureServerChannel()).resolves.toBeNull();
  });

  it('reuses one channel for the whole page', async () => {
    const server = await simulateServer();
    const { fetchMock } = handshakeFetch(server);
    vi.stubGlobal('fetch', fetchMock);

    const first = await ensureServerChannel();
    const second = await ensureServerChannel();

    expect(first).toBe(second);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('drops a replayed response frame', async () => {
    const server = await simulateServer();
    const { fetchMock, channel } = handshakeFetch(server);
    vi.stubGlobal('fetch', fetchMock);

    const established = await ensureServerChannel();
    const sealed = await channel()!.sealBody(new TextEncoder().encode('{"status":200}'));

    expect(await established!.openBody(sealed)).not.toBeNull();
    expect(await established!.openBody(sealed)).toBeNull();
  });

  it('drops a tampered response frame', async () => {
    const server = await simulateServer();
    const { fetchMock, channel } = handshakeFetch(server);
    vi.stubGlobal('fetch', fetchMock);

    const established = await ensureServerChannel();
    const sealed = await channel()!.sealBody(new TextEncoder().encode('{"status":200}'));
    sealed[sealed.length - 1] = (sealed[sealed.length - 1] ?? 0) ^ 0xff;

    expect(await established!.openBody(sealed)).toBeNull();
  });
});

describe('sealed request/response glue', () => {
  beforeEach(() => {
    window.localStorage.clear();
    setE2EEnabled(true);
    vi.restoreAllMocks();
  });

  afterEach(() => {
    forgetPinnedServerKey();
    setE2EEnabled(true);
  });

  it('seals a JSON request body and asks for a sealed answer', async () => {
    const server = await simulateServer();
    const { fetchMock, channel } = handshakeFetch(server);
    vi.stubGlobal('fetch', fetchMock);
    await ensureServerChannel();

    const config = {
      method: 'POST',
      data: { secret: 'value' },
      headers: {} as Record<string, string>,
    };

    const sealed = await sealRequest(config);

    expect(sealed).toBe(true);
    expect((config.headers as Record<string, string>)['X-Vyzorix-Sealed']).toBe('1');
    expect((config.headers as Record<string, string>)['X-Vyzorix-Content-Type']).toBe(
      'application/json',
    );
    expect((config as { responseType?: string }).responseType).toBe('arraybuffer');

    const opened = await channel()!.openBody(config.data as unknown as Uint8Array);
    expect(new TextDecoder().decode(opened!)).toBe('{"secret":"value"}');
  });

  it('seals a multipart upload instead of destroying it', async () => {

    const server = await simulateServer();
    const { fetchMock, channel } = handshakeFetch(server);
    vi.stubGlobal('fetch', fetchMock);
    await ensureServerChannel();

    const form = new FormData();
    form.append('file', new Blob(['pixels'], { type: 'image/png' }), 'avatar.png');

    const serialized = await serializeBody(form);
    expect(serialized).not.toBeNull();
    expect(serialized!.contentType).toContain('multipart/form-data; boundary=');

    const config = {
      method: 'POST',
      data: form,
      headers: { 'Content-Type': 'multipart/form-data' } as Record<string, string>,
    };
    await sealRequest(config);

    expect((config.headers as Record<string, string>)['X-Vyzorix-Content-Type']).toContain(
      'multipart/form-data; boundary=',
    );

    const opened = await channel()!.openBody(config.data as unknown as Uint8Array);
    const text = new TextDecoder().decode(opened!);

    expect(text).toContain('Content-Disposition: form-data');
    expect(text).toContain('name="file"');
    expect(text).not.toBe('{}');
  });

  it('re-seals the original body when the client retries a request', async () => {

    const server = await simulateServer();
    const { fetchMock, channel } = handshakeFetch(server);
    vi.stubGlobal('fetch', fetchMock);
    await ensureServerChannel();

    const config = {
      method: 'POST',
      data: { secret: 'value' },
      headers: {} as Record<string, string>,
    };

    await sealRequest(config);
    const first = config.data;
    await sealRequest(config);

    expect(config.data).not.toEqual(first);
    const opened = await channel()!.openBody(config.data as unknown as Uint8Array);
    expect(new TextDecoder().decode(opened!)).toBe('{"secret":"value"}');
    expect((config.headers as Record<string, string>)['X-Vyzorix-Content-Type']).toBe(
      'application/json',
    );
  });

  it('recovers from a stale channel through an AxiosHeaders-shaped config', async () => {

    const server = await simulateServer();
    const { fetchMock } = handshakeFetch(server);
    vi.stubGlobal('fetch', fetchMock);
    const first = await ensureServerChannel();

    const axiosHeaders = new Map<string, string>([['x-vyzorix-channel', first!.channelId]]);
    const headersLikeAxios = {
      get: (key: string) => axiosHeaders.get(key.toLowerCase()),
      toJSON: () => Object.fromEntries(axiosHeaders),
    };

    expect(recoverFromStaleChannel(409, headersLikeAxios)).toBe(true);
    expect(getServerChannel()).toBeNull();

    expect(recoverFromStaleChannel(409, { get: () => undefined })).toBe(false);
  });

  it('opens a sealed response body into the object the caller expects', async () => {
    const server = await simulateServer();
    const { fetchMock, channel } = handshakeFetch(server);
    vi.stubGlobal('fetch', fetchMock);
    await ensureServerChannel();

    const payload = new TextEncoder().encode('{"devices":[{"imei":"1"}]}');
    const response = {
      data: await channel()!.sealBody(payload),
      headers: {
        'content-type': 'application/vnd.vyzorix.sealed',
        'x-vyzorix-content-type': 'application/json',
      },
      config: { responseType: 'arraybuffer' },
      status: 200,
      statusText: 'OK',
    };

    await openResponse(response as never);

    expect(response.data).toEqual({ devices: [{ imei: '1' }] });
  });

  it('leaves an unsealed response alone', async () => {
    const response = {
      data: '{"ok":true}',
      headers: { 'content-type': 'application/json' },
      config: {},
      status: 200,
      statusText: 'OK',
    };

    await openResponse(response as never);

    expect(response.data).toBe('{"ok":true}');
  });
});
