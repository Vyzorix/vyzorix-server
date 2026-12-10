import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { TerminalLocalGrant } from '@vyzorix/api-client/generated/schemas';
import {
  LOCAL_ORIGIN,
  LOCAL_PORT,
  LOCAL_WS_ORIGIN,
  clearLocalGrant,
  getLocalGrant,
  localFetch,
  localRequest,
  localWsUrl,
  revokeLocalAccess,
  setLocalGrant,
} from '@/lib/terminal/local-mode';
import { deleteDashboardDeviceImeiTerminalLocalGrantGrantId } from '@/generated-rq/terminal/terminal';
import { base64Url, simulateDevice } from './local-device-sim';

vi.mock('@/generated-rq/terminal/terminal', () => ({
  postDashboardDeviceImeiTerminalLocalGrant: vi.fn(),
  deleteDashboardDeviceImeiTerminalLocalGrantGrantId: vi.fn(),
}));

function grant(overrides: Partial<TerminalLocalGrant> = {}): TerminalLocalGrant {
  return {
    token: 'payload.signature',
    grantId: 'grant-1',
    deviceId: 'device-1',
    expiresAt: Date.now() + 60_000,
    idleExpiresAt: Date.now() + 30_000,
    port: LOCAL_PORT,
    deviceKeyFingerprint: 'fingerprint-1',
    ...overrides,
  };
}

async function deviceFetch() {
  const device = await simulateDevice();
  const channels = new Map<string, Awaited<ReturnType<typeof device.respond>>['channel']>();
  const seen: { grant?: string; method?: string; path?: string }[] = [];

  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    if (url.endsWith('/__local/handshake')) {
      const request = JSON.parse(String(init?.body)) as { clientPub: string; nonce: string };
      const answer = await device.respond(request.clientPub, request.nonce, 'device-1');
      channels.set(String(answer.body.channelId), answer.channel);

      return new Response(JSON.stringify(answer.body), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      });
    }

    const channelId = new Headers(init?.headers).get('X-Vyzorix-Channel') ?? '';
    const channel = channels.get(channelId);
    if (!channel) return new Response('{"error":"no channel"}', { status: 409 });

    const opened = await channel.open('http', new Uint8Array(init?.body as ArrayBuffer));
    if (!opened) return new Response('{"error":"unreadable"}', { status: 400 });

    const envelope = JSON.parse(new TextDecoder().decode(opened)) as {
      grant: string;
      method: string;
      path: string;
      body: string;
    };
    seen.push({ grant: envelope.grant, method: envelope.method, path: envelope.path });

    const reply = new TextEncoder().encode(
      JSON.stringify({
        status: 200,
        contentType: 'application/json',
        body: base64Url(new TextEncoder().encode('{"ok":true}')),
      }),
    );

    const sealed = await channel.seal('http', reply);

    return new Response(sealed.buffer as ArrayBuffer, { status: 200 });
  });

  return { fetchMock, seen, device };
}

describe('local mode', () => {
  beforeEach(() => {
    clearLocalGrant();
    vi.restoreAllMocks();
  });

  afterEach(() => clearLocalGrant());

  it('stores a grant until it expires', () => {
    setLocalGrant(grant());
    expect(getLocalGrant()?.token).toBe('payload.signature');

    setLocalGrant(grant({ expiresAt: Date.now() - 1 }));
    expect(getLocalGrant()).toBeNull();
  });

  it('builds a socket URL that carries only the channel id', () => {
    const url = localWsUrl({
      channelId: 'channel-1',
      deviceKeyFingerprint: 'f',
      seal: vi.fn(),
      open: vi.fn(),
    });

    expect(url).toBe(`${LOCAL_WS_ORIGIN}/__local/ws?channel=channel-1`);

    expect(url).not.toContain('grant');
  });

  it('seals a request and opens the sealed answer', async () => {
    const { fetchMock, seen, device } = await deviceFetch();
    vi.stubGlobal('fetch', fetchMock);

    setLocalGrant(grant({ deviceKeyFingerprint: device.fingerprint }));

    const response = await localRequest<{ ok: boolean }>(
      '/v1/dashboard/device/device-1/fs?path=/home',
    );

    expect(response).toEqual({ ok: true });
    expect(seen).toHaveLength(1);
    expect(seen[0]?.method).toBe('GET');

    expect(seen[0]?.path).toBe('/v1/dashboard/device/device-1/fs?path=/home');
    expect(seen[0]?.grant).toBe('payload.signature');

    const [url, init] = fetchMock.mock.calls[1] as [string, RequestInit];
    expect(url).toBe(`${LOCAL_ORIGIN}/__local/rpc`);
    expect(String(init.body)).not.toContain('path=/home');
  });

  it('refuses to talk to a device whose key the lease does not name', async () => {
    const { fetchMock } = await deviceFetch();
    vi.stubGlobal('fetch', fetchMock);

    setLocalGrant(grant({ deviceKeyFingerprint: 'some-other-key' }));

    await expect(localFetch('/v1/dashboard/device/device-1/fs?path=/')).rejects.toThrow(
      /does not match the one this lease names/,
    );
  });

  it('refuses to run when the lease names no key at all', async () => {
    const { fetchMock } = await deviceFetch();
    vi.stubGlobal('fetch', fetchMock);

    setLocalGrant(grant({ deviceKeyFingerprint: '' }));

    await expect(localFetch('/v1/dashboard/device/device-1/fs?path=/')).rejects.toThrow(
      /does not name a device key/,
    );
  });

  it('revokes the lease and forgets it', async () => {
    setLocalGrant(grant());

    await expect(revokeLocalAccess('device-1')).resolves.toBe(true);

    expect(deleteDashboardDeviceImeiTerminalLocalGrantGrantId).toHaveBeenCalledWith(
      'device-1',
      'grant-1',
    );
    expect(getLocalGrant()).toBeNull();
  });

  it('keeps the lease when the server refuses the revocation', async () => {
    setLocalGrant(grant());
    vi.mocked(deleteDashboardDeviceImeiTerminalLocalGrantGrantId).mockRejectedValueOnce(
      new Error('not permitted'),
    );

    await expect(revokeLocalAccess('device-1')).rejects.toThrow('not permitted');

    expect(getLocalGrant()?.grantId).toBe('grant-1');
  });

  it('revoking with no lease is a no-op', async () => {
    await expect(revokeLocalAccess('device-1')).resolves.toBe(false);

    expect(deleteDashboardDeviceImeiTerminalLocalGrantGrantId).not.toHaveBeenCalled();
  });
});
