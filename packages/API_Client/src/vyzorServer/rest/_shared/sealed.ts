/**
 * The axios-side glue for the sealed console<->server channel.
 *
 * It seals a request body and opens a sealed response body, so every generated
 * endpoint keeps its own URL, its own params and its own types: the difference is
 * the transport, not the API. Callers see exactly what they saw before.
 */
import type { AxiosRequestConfig, AxiosResponse } from 'axios';

import {
  HEADER_CHANNEL,
  HEADER_ORIGINAL_TYPE,
  HEADER_SEALED,
  SEALED_CONTENT_TYPE,
  ensureServerChannel,
  getServerChannel,
  resetServerChannel,
} from '../../crypto/server-channel';

const encoder = new TextEncoder();
const decoder = new TextDecoder();

/** A body we can seal: its bytes and the content type those bytes are in. */
export interface SerializableBody {
  bytes: Uint8Array;
  contentType: string;
}

/**
 * The bytes of a request body, or null when it cannot be buffered.
 *
 * A `FormData` body is serialised through a throwaway `Request`, because only the
 * platform knows the multipart boundary it will use — and the same call returns
 * the content type naming that boundary. Sending a JSON-stringified FormData
 * (which is `{}`) would silently destroy an upload, so anything that cannot be
 * buffered is returned as null and travels unsealed instead.
 */
export async function serializeBody(
  data: unknown,
  fallbackContentType = 'application/json',
): Promise<SerializableBody | null> {
  if (data === undefined || data === null) return null;
  if (typeof data === 'string') {
    return { bytes: encoder.encode(data), contentType: fallbackContentType };
  }
  if (data instanceof Uint8Array) return { bytes: data, contentType: fallbackContentType };
  if (data instanceof ArrayBuffer) {
    return { bytes: new Uint8Array(data), contentType: fallbackContentType };
  }
  if (typeof Blob !== 'undefined' && data instanceof Blob) {
    return {
      bytes: new Uint8Array(await data.arrayBuffer()),
      contentType: data.type || fallbackContentType,
    };
  }
  if (typeof FormData !== 'undefined' && data instanceof FormData) {
    const probe = new Request('http://sealed.invalid/', { method: 'POST', body: data });
    const bytes = new Uint8Array(await probe.arrayBuffer());

    return {
      bytes,
      contentType: probe.headers.get('content-type') ?? 'multipart/form-data',
    };
  }
  if (typeof URLSearchParams !== 'undefined' && data instanceof URLSearchParams) {
    return {
      bytes: encoder.encode(data.toString()),
      contentType: 'application/x-www-form-urlencoded',
    };
  }
  // A stream cannot be buffered, so it cannot be sealed: it travels as it is.
  if (typeof ReadableStream !== 'undefined' && data instanceof ReadableStream) return null;

  try {
    return { bytes: encoder.encode(JSON.stringify(data)), contentType: fallbackContentType };
  } catch {
    return null;
  }
}

/**
 * Paths the console proxy reads to manage the session.
 *
 * They are the proxy's own intercept list: it parses the login and refresh bodies
 * to capture the signing key and access token it injects into later requests. A
 * sealed body would be unreadable to it, so these travel under TLS alone. Nothing
 * here carries device data, and the proxy is on the trusted path by definition.
 */
const UNSEALED_PATHS = [
  '/v1/auth/login',
  '/v1/auth/refresh',
  '/v1/auth/csrf-token',
  '/v1/auth/register',
  '/v1/auth/mfa',
  '/v1/auth/organizations/select',
  '/v1/auth/logout',
];

function shouldSeal(url: string | undefined): boolean {
  if (!url) return true;

  return !UNSEALED_PATHS.some((path) => url.includes(path));
}

function contentTypeOf(config: AxiosRequestConfig): string {
  const headers = config.headers;
  if (!headers) return 'application/json';
  const value =
    typeof headers.get === 'function'
      ? headers.get('Content-Type')
      : ((headers as Record<string, unknown>)['Content-Type'] ??
        (headers as Record<string, unknown>)['content-type']);

  return typeof value === 'string' && value.length > 0 ? value : 'application/json';
}

/**
 * Seals the request body and asks for a sealed answer.
 *
 * Returns false when there is no channel (an older server, or the very first
 * request before the handshake): the request then travels exactly as it used to.
 */
export async function sealRequest(config: AxiosRequestConfig): Promise<boolean> {
  // The rest client retries some requests by re-issuing the same config (a step-up
  // challenge, a token refresh). The body it holds on the retry is the *sealed*
  // bytes from the first attempt, so it is restored before sealing again — sealing
  // ciphertext would produce a body the server can never open.
  const replayable = config as AxiosRequestConfig & {
    __e2eOriginal?: { data: unknown; contentType: string };
  };
  if (replayable.__e2eOriginal) {
    config.data = replayable.__e2eOriginal.data;
    config.headers = config.headers ?? {};
    const restored = config.headers as unknown as { set?: (k: string, v: string) => void };
    const applyRestored = (name: string, value: string) => {
      if (typeof restored.set === 'function') restored.set(name, value);
      else (config.headers as Record<string, string>)[name] = value;
    };
    applyRestored('Content-Type', replayable.__e2eOriginal.contentType);
  }

  if (!shouldSeal(config.url)) return false;

  const channel = await ensureServerChannel();
  if (!channel) return false;

  config.headers = config.headers ?? {};
  const headers = config.headers as unknown as { set?: (k: string, v: string) => void };
  const apply = (name: string, value: string) => {
    if (typeof headers.set === 'function') headers.set(name, value);
    else (config.headers as Record<string, string>)[name] = value;
  };

  apply(HEADER_CHANNEL, channel.channelId);

  const body = await serializeBody(config.data, contentTypeOf(config));
  if (body) {
    replayable.__e2eOriginal = { data: config.data, contentType: body.contentType };
    apply(HEADER_ORIGINAL_TYPE, body.contentType);
    apply(HEADER_SEALED, '1');
    apply('Content-Type', SEALED_CONTENT_TYPE);
    config.data = await channel.sealBody(body.bytes);
  }

  // Axios would otherwise hand us a string for an unknown content type, which is
  // lossy for binary. Buffer everything and let the response side decide.
  if (config.responseType === undefined) config.responseType = 'arraybuffer';

  return true;
}

async function toBytes(data: unknown): Promise<Uint8Array | null> {
  if (data === undefined || data === null) return null;
  if (data instanceof Uint8Array) return data;
  if (data instanceof ArrayBuffer) return new Uint8Array(data);
  if (typeof Blob !== 'undefined' && data instanceof Blob) {
    return new Uint8Array(await data.arrayBuffer());
  }
  if (typeof data === 'string') return encoder.encode(data);

  return null;
}

/**
 * Reads a header from whatever shape axios is holding.
 *
 * An axios config carries an `AxiosHeaders` instance, which exposes values only
 * through `get()` — plain property access silently returns undefined, which is how
 * a stale-channel refusal went unnoticed instead of being recovered from.
 */
function headerValue(headers: unknown, name: string): string {
  if (!headers || typeof headers !== 'object') return '';

  const withGet = headers as { get?: (key: string) => unknown };
  if (typeof withGet.get === 'function') {
    const value = withGet.get(name);
    if (typeof value === 'string') return value;
  }

  const record = headers as Record<string, unknown>;
  const direct = record[name] ?? record[name.toLowerCase()];
  if (typeof direct === 'string') return direct;

  for (const key of Object.keys(record)) {
    if (key.toLowerCase() === name.toLowerCase() && typeof record[key] === 'string') {
      return record[key] as string;
    }
  }

  return '';
}

/** Decodes a body the way the caller expects it, given its original content type. */
function decodeBody(bytes: Uint8Array, contentType: string, responseType?: string): unknown {
  if (responseType === 'blob' && typeof Blob !== 'undefined') {
    return new Blob([bytes as BlobPart], { type: contentType });
  }
  if (contentType.includes('json')) {
    const text = decoder.decode(bytes);

    return text.length === 0 ? null : JSON.parse(text);
  }
  if (contentType.startsWith('text/') || contentType.includes('csv') || contentType.includes('xml')) {
    return decoder.decode(bytes);
  }

  return bytes;
}

/**
 * Opens a sealed response body in place. A body that does not authenticate is an
 * error: there is no fallback to reading it as plaintext.
 */
export async function openResponse(response: AxiosResponse): Promise<void> {
  const contentType = headerValue(response.headers, 'content-type');
  if (!contentType.includes(SEALED_CONTENT_TYPE)) return;

  const channel = getServerChannel();
  if (!channel) throw new Error('a sealed response arrived with no channel');

  const raw = await toBytes(response.data);
  if (!raw) throw new Error('a sealed response could not be read');

  const opened = await channel.openBody(raw);
  if (!opened) throw new Error('the response did not authenticate');

  const original = headerValue(response.headers, HEADER_ORIGINAL_TYPE) || 'application/json';
  response.data = decodeBody(opened, original, response.config?.responseType);
}

/**
 * Drops a channel the server no longer knows.
 *
 * A channel expires server-side after an idle period; a tab that was left open then
 * holds a dead id. Clearing it makes the next request handshake again instead of
 * failing forever with the same refusal.
 */
export function recoverFromStaleChannel(status: number, headers: unknown): boolean {
  if (status !== 409) return false;

  const sent = headerValue(headers, 'x-vyzorix-channel');
  if (sent.length === 0) return false;

  resetServerChannel();

  return true;
}

/** True when this response body is sealed and still needs opening. */
export function isSealed(response: AxiosResponse | undefined): boolean {
  if (!response) return false;

  return headerValue(response.headers, 'content-type').includes(SEALED_CONTENT_TYPE);
}
