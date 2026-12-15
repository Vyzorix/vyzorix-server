import type { TerminalLocalGrant } from '@vyzorix/api-client/generated/schemas';
import {
  deleteDashboardDeviceImeiTerminalLocalGrantGrantId,
  postDashboardDeviceImeiTerminalLocalGrant,
} from '@/generated-rq/terminal/terminal';
import { establishChannel, fromBase64Url, toBase64Url, type LocalChannel } from './local-crypto';

export const LOCAL_PORT = 8765;
export const LOCAL_ORIGIN = `http://127.0.0.1:${LOCAL_PORT}`;
export const LOCAL_WS_ORIGIN = `ws://127.0.0.1:${LOCAL_PORT}`;

export interface LocalGrant {
  token: string;
  grantId: string;
  deviceId: string;
  expiresAt: number;
  idleExpiresAt: number;
  port: number;

  deviceKeyFingerprint: string;
}

let current: LocalGrant | null = null;
let probe: { at: number; ok: boolean } | null = null;
let inflight: { deviceId: string; promise: Promise<LocalGrant | null> } | null = null;
let channel: { grantId: string; deviceId: string; value: LocalChannel } | null = null;
let channelInflight: { grantId: string; promise: Promise<LocalChannel> } | null = null;

function normalize(grant: TerminalLocalGrant): LocalGrant | null {
  if (!grant.token) return null;

  return {
    token: grant.token,
    grantId: grant.grantId ?? '',
    deviceId: grant.deviceId ?? '',
    expiresAt: grant.expiresAt ?? 0,
    idleExpiresAt: grant.idleExpiresAt ?? 0,
    port: grant.port ?? LOCAL_PORT,
    deviceKeyFingerprint: grant.deviceKeyFingerprint ?? '',
  };
}

export function setLocalGrant(grant: TerminalLocalGrant | null): void {
  current = grant ? normalize(grant) : null;
  channel = null;
}

export function getLocalGrant(): LocalGrant | null {
  if (!current) return null;
  if (Date.now() >= current.expiresAt) {
    current = null;
    channel = null;
    return null;
  }

  return current;
}

export function clearLocalGrant(): void {
  current = null;
  channel = null;
}

export async function ensureLocalChannel(deviceId: string): Promise<LocalChannel> {
  const grant = getLocalGrant();
  if (!grant || grant.deviceId !== deviceId) {
    throw new Error('local mode is not enabled for this device');
  }
  if (channel && channel.grantId === grant.grantId) return channel.value;
  if (channelInflight?.grantId === grant.grantId) return channelInflight.promise;

  const promise = establishChannel(deviceId, LOCAL_ORIGIN, grant.deviceKeyFingerprint).then((value) => {
    channel = { grantId: grant.grantId, deviceId, value };

    return value;
  });
  channelInflight = { grantId: grant.grantId, promise };
  try {
    return await promise;
  } finally {
    if (channelInflight?.promise === promise) channelInflight = null;
  }
}

export async function probeLocal(force = false): Promise<boolean> {
  if (!force && probe && Date.now() - probe.at < 15_000) return probe.ok;

  const controller = new AbortController();
  const timer = window.setTimeout(() => controller.abort(), 3000);
  try {
    const response = await fetch(`${LOCAL_ORIGIN}/__local/health`, {
      credentials: 'omit',
      signal: controller.signal,
    });
    probe = { at: Date.now(), ok: response.ok };

    return response.ok;
  } catch {
    probe = { at: Date.now(), ok: false };

    return false;
  } finally {
    window.clearTimeout(timer);
  }
}

export async function mintLocalGrant(
  deviceId: string,
  confirmationToken?: () => Promise<string | null>,
  approvalId?: string | null,
): Promise<LocalGrant | null> {
  if (current && current.deviceId === deviceId && Date.now() < current.expiresAt - 60_000) {
    return current;
  }
  if (inflight?.deviceId === deviceId) return inflight.promise;

  const promise = (async () => {
    if (!(await probeLocal())) return null;

    const token = confirmationToken ? await confirmationToken() : null;
    const grant = await postDashboardDeviceImeiTerminalLocalGrant(
      deviceId,
      { ttlSeconds: 3600 },
      {
        ...(token ? { confirmation_token: token } : {}),
        ...(approvalId ? { approval: approvalId } : {}),
      },
    );
    setLocalGrant(grant);

    return getLocalGrant();
  })();
  inflight = { deviceId, promise };
  promise.finally(() => {
    if (inflight?.promise === promise) inflight = null;
  });

  return promise;
}

export function localWsUrl(channel: LocalChannel): string {
  return `${LOCAL_WS_ORIGIN}/__local/ws?channel=${encodeURIComponent(channel.channelId)}`;
}

export async function revokeLocalAccess(deviceId: string): Promise<boolean> {
  const grant = getLocalGrant();
  if (!grant) return false;
  if (!grant.grantId) {
    clearLocalGrant();

    return false;
  }

  await deleteDashboardDeviceImeiTerminalLocalGrantGrantId(deviceId, grant.grantId);
  clearLocalGrant();

  return true;
}

export function localFsPath(deviceId: string, suffix: string, query?: URLSearchParams): string {
  const text = query?.toString();

  return `/v1/dashboard/device/${encodeURIComponent(deviceId)}/fs${suffix}${text ? `?${text}` : ''}`;
}

export async function localFetch(path: string, init: RequestInit = {}): Promise<Response> {
  const grant = getLocalGrant();
  if (!grant) throw new Error('local mode is not enabled');

  const channel = await ensureLocalChannel(grant.deviceId);
  const body = init.body ? toBase64Url(await bodyBytes(init.body)) : '';
  const envelope = JSON.stringify({
    grant: grant.token,
    method: (init.method ?? 'GET').toUpperCase(),
    path,
    body,
  });

  const sealed = await channel.seal('http', new TextEncoder().encode(envelope));
  const response = await fetch(`${LOCAL_ORIGIN}/__local/rpc`, {
    method: 'POST',
    credentials: 'omit',
    headers: {
      'Content-Type': 'application/octet-stream',
      'X-Vyzorix-Channel': channel.channelId,
    },
    body: sealed,
  });
  if (!response.ok) {

    const reason = await response.text().catch(() => '');

    return new Response(reason || '{"error":{"message":"the device refused the request"}}', {
      status: response.status,
      headers: { 'Content-Type': 'application/json' },
    });
  }

  const opened = await channel.open('http', new Uint8Array(await response.arrayBuffer()));
  if (!opened) throw new Error('the device answer did not authenticate');

  const reply = JSON.parse(new TextDecoder().decode(opened)) as {
    status: number;
    contentType: string;
    body: string;
  };

  return new Response(fromBase64Url(reply.body), {
    status: reply.status,
    headers: { 'Content-Type': reply.contentType },
  });
}

async function bodyBytes(body: BodyInit): Promise<Uint8Array> {
  if (body instanceof Uint8Array) return body;
  if (body instanceof ArrayBuffer) return new Uint8Array(body);
  if (typeof body === 'string') return new TextEncoder().encode(body);
  if (body instanceof Blob) return new Uint8Array(await body.arrayBuffer());

  return new TextEncoder().encode(String(body));
}

export async function localRequest<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await localFetch(path, init);
  if (!response.ok) {
    let message = `request failed (${response.status})`;
    try {
      const body = (await response.json()) as { error?: string | { message?: string } };
      if (typeof body.error === 'string') message = body.error;
      else if (body.error?.message) message = body.error.message;
    } catch {}
    throw new Error(message);
  }

  return (await response.json()) as T;
}
