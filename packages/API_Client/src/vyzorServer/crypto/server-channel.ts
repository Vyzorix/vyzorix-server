/**
 * The sealed channel between this console and the API server.
 *
 * TLS already protects the wire, but it ends at the first hop that terminates it:
 * the console's proxy, a reverse proxy, a load balancer, an APM agent. This layer
 * is end-to-end between the browser and the API process, so those hops carry
 * ciphertext and nothing else.
 *
 * It is the same envelope the device-local channel uses (`lib/terminal/local-crypto.ts`),
 * with a different domain string, so one mental model covers both. It is a
 * *transport*, never an authorization: every request still carries its session
 * cookie and is authorized exactly as before.
 *
 * Trust model: the server publishes its signing key over TLS, and this module pins
 * it in localStorage on first use (trust on first use, like an SSH host key). From
 * then on a handshake signed by a different key is refused, so a proxy cannot
 * silently substitute its own channel. It cannot defend against a compromised
 * server or against the very first connection being intercepted — the same limits
 * a certificate authority has.
 */

import { getRESTConfig } from '../config';

const DOMAIN = 'vyzorix-server-channel-v1';
const VERSION = 1;
const MESSAGE_ID_BYTES = 16;
const NONCE_BYTES = 12;
const ENVELOPE_HEADER = 1 + MESSAGE_ID_BYTES + NONCE_BYTES;

const DIRECTION_TO_SERVER = 1;
const DIRECTION_TO_CONSOLE = 2;

/** Plaintext bytes a single envelope carries; larger bodies are framed. */
const MAX_FRAME = 256 * 1024;

const PIN_KEY = 'vyzorix.e2e.server-key';

/**
 * The handshake path, built on the same base the rest client uses.
 *
 * The console reaches the API at `/api` by default (the proxy strips it) or at
 * whatever `VITE_API_URL` names, so a hardcoded `/v1` would miss the API entirely
 * on a deployment that sets a base.
 */
function channelUrl(): string {
  const base = (getRESTConfig().baseURL ?? '').replace(/\/$/, '');

  return `${base}/v1/crypto/channel`;
}

export const SEALED_CONTENT_TYPE = 'application/vnd.vyzorix.sealed';
export const HEADER_CHANNEL = 'X-Vyzorix-Channel';
export const HEADER_SEALED = 'X-Vyzorix-Sealed';
export const HEADER_ORIGINAL_TYPE = 'X-Vyzorix-Content-Type';

export interface ServerChannel {
  readonly channelId: string;
  readonly fingerprint: string;
  /** Seals one socket frame. */
  seal(plaintext: Uint8Array): Promise<Uint8Array>;
  /** Opens one socket frame, or null when it does not authenticate. */
  open(envelope: Uint8Array): Promise<Uint8Array | null>;
  /** Seals an HTTP body, framed so a large one stays bounded. */
  sealBody(body: Uint8Array): Promise<Uint8Array>;
  /** Opens an HTTP body. */
  openBody(framed: Uint8Array): Promise<Uint8Array | null>;
}

export function toBase64Url(bytes: Uint8Array): string {
  let binary = '';
  for (const byte of bytes) binary += String.fromCharCode(byte);

  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

export function fromBase64Url(value: string): Uint8Array<ArrayBuffer> {
  const padded = value.replace(/-/g, '+').replace(/_/g, '/');
  const binary = atob(padded.padEnd(Math.ceil(padded.length / 4) * 4, '='));
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);

  return bytes;
}

function pemToDer(pem: string): Uint8Array<ArrayBuffer> {
  const body = pem
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line.length > 0 && !line.startsWith('-----'))
    .join('');

  return fromBase64Url(body.replace(/\+/g, '-').replace(/\//g, '_'));
}

async function fingerprintOf(pem: string): Promise<string> {
  const digest = await crypto.subtle.digest('SHA-256', pemToDer(pem));

  return toBase64Url(new Uint8Array(digest));
}

function transcript(clientPublicKey: string, serverPublicKey: string, nonce: string): string {
  return [DOMAIN, clientPublicKey, serverPublicKey, nonce].join('|');
}

interface Keys {
  httpToServer: CryptoKey;
  httpToConsole: CryptoKey;
  wsToServer: CryptoKey;
  wsToConsole: CryptoKey;
}

function pair(keys: Keys, transport: 'http' | 'ws') {
  if (transport === 'http') return { send: keys.httpToServer, receive: keys.httpToConsole };

  return { send: keys.wsToServer, receive: keys.wsToConsole };
}

async function hkdf(
  shared: Uint8Array<ArrayBuffer>,
  salt: Uint8Array<ArrayBuffer>,
  label: string,
): Promise<CryptoKey> {
  const base = await crypto.subtle.importKey('raw', shared, 'HKDF', false, ['deriveBits']);
  const bits = await crypto.subtle.deriveBits(
    { name: 'HKDF', hash: 'SHA-256', salt, info: new TextEncoder().encode(`${DOMAIN} ${label}`) },
    base,
    256,
  );

  return crypto.subtle.importKey('raw', bits, 'AES-GCM', false, ['encrypt', 'decrypt']);
}

/** The pinned server key fingerprint, if this browser has ever completed a handshake. */
export function pinnedServerKey(): string | null {
  try {
    return window.localStorage.getItem(PIN_KEY);
  } catch {
    return null;
  }
}

function pinServerKey(fingerprint: string): void {
  try {
    window.localStorage.setItem(PIN_KEY, fingerprint);
  } catch {
    // A browser that refuses storage still gets a working channel for this page;
    // it just cannot detect a substituted key on the next load.
  }
}

/** Forgets the pin, so the next handshake re-establishes trust. */
export function forgetPinnedServerKey(): void {
  try {
    window.localStorage.removeItem(PIN_KEY);
  } catch {
    // Nothing to do.
  }
}

let current: ServerChannel | null = null;
let inflight: Promise<ServerChannel | null> | null = null;
let enabled = true;

/**
 * Turns the channel on or off, forgetting any channel already established.
 *
 * A mode change is a clean slate: keeping a channel across one would leave the
 * console sealing with keys the new mode may not want.
 */
export function setE2EEnabled(value: boolean): void {
  enabled = value;
  current = null;
  inflight = null;
}

export function getServerChannel(): ServerChannel | null {
  return current;
}

/**
 * Forgets the established channel but keeps the pin, so the next request
 * handshakes again.
 *
 * A channel expires on the server after an idle period, and a long-lived tab then
 * holds a dead id: without this every later request would be refused with the same
 * "not established" error and the tab could never recover.
 */
export function resetServerChannel(): void {
  current = null;
  inflight = null;
}

/**
 * Returns the page's channel, establishing it once.
 *
 * Returns null only when the server does not offer the channel at all (an older
 * build) and nothing is pinned yet. A pinned fingerprint that the handshake does
 * not match is an error, never a fallback: that is a substitution attempt.
 */
export async function ensureServerChannel(): Promise<ServerChannel | null> {
  if (!enabled) return null;
  if (current) return current;
  if (inflight) return inflight;

  inflight = establish().finally(() => {
    inflight = null;
  });

  return inflight;
}

async function establish(): Promise<ServerChannel | null> {
  if (!crypto?.subtle) return null;

  const pinned = pinnedServerKey();
  try {
    return await establishWith(pinned);
  } catch (error) {
    // With a pin, any failure is a refusal: a handshake that suddenly does not
    // work is exactly what a substitution attempt looks like. Without one, the
    // server simply may not offer the channel, and TLS still protects the wire.
    if (pinned) throw error;

    return null;
  }
}

async function establishWith(pinned: string | null): Promise<ServerChannel | null> {
  const ephemeral = await crypto.subtle.generateKey({ name: 'ECDH', namedCurve: 'P-256' }, true, [
    'deriveBits',
  ]);
  const clientPublicKey = toBase64Url(
    new Uint8Array(await crypto.subtle.exportKey('spki', ephemeral.publicKey)),
  );
  const nonce = toBase64Url(crypto.getRandomValues(new Uint8Array(16)));

  let response: Response;
  try {
    response = await fetch(channelUrl(), {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ v: VERSION, clientPub: clientPublicKey, nonce }),
    });
  } catch (e) {
    if (pinned) throw e;

    return null;
  }
  if (response.status === 404 || response.status === 503) {
    // The server does not offer the channel. Plain TLS still protects the wire, so
    // this is a capability gap, not a downgrade of a channel that existed.
    return null;
  }
  if (!response.ok) {
    throw new Error(`the server refused the sealed channel (${response.status})`);
  }

  const answer = (await response.json()) as {
    v: number;
    channelId: string;
    serverPub: string;
    serverKey: string;
    signature: string;
    fingerprint: string;
  };
  if (answer.v !== VERSION) throw new Error('the server answered an unknown channel version');

  if (pinned && pinned !== answer.fingerprint) {
    throw new Error('the server key does not match the one this browser pinned');
  }
  if ((await fingerprintOf(answer.serverKey)) !== answer.fingerprint) {
    throw new Error('the server key does not match its own fingerprint');
  }

  const serverKey = await crypto.subtle.importKey(
    'spki',
    pemToDer(answer.serverKey),
    { name: 'ECDSA', namedCurve: 'P-256' },
    false,
    ['verify'],
  );
  const authentic = await crypto.subtle.verify(
    { name: 'ECDSA', hash: 'SHA-256' },
    serverKey,
    fromBase64Url(answer.signature),
    new TextEncoder().encode(transcript(clientPublicKey, answer.serverPub, nonce)),
  );
  if (!authentic) throw new Error('the server could not prove it holds the pinned key');

  if (!pinned) pinServerKey(answer.fingerprint);

  const peer = await crypto.subtle.importKey(
    'spki',
    fromBase64Url(answer.serverPub),
    { name: 'ECDH', namedCurve: 'P-256' },
    false,
    [],
  );
  const shared = new Uint8Array(
    await crypto.subtle.deriveBits({ name: 'ECDH', public: peer }, ephemeral.privateKey, 256),
  ) as Uint8Array<ArrayBuffer>;
  const salt = new Uint8Array(
    await crypto.subtle.digest(
      'SHA-256',
      new TextEncoder().encode(transcript(clientPublicKey, answer.serverPub, nonce)),
    ),
  ) as Uint8Array<ArrayBuffer>;

  const keys: Keys = {
    httpToServer: await hkdf(shared, salt, 'http c2s'),
    httpToConsole: await hkdf(shared, salt, 'http s2c'),
    wsToServer: await hkdf(shared, salt, 'ws c2s'),
    wsToConsole: await hkdf(shared, salt, 'ws s2c'),
  };

  current = createChannel(answer.channelId, answer.fingerprint, keys);

  return current;
}

function createChannel(channelId: string, fingerprint: string, keys: Keys): ServerChannel {
  const seen = new Set<string>();

  const sealWith = async (
    transport: 'http' | 'ws',
    plaintext: Uint8Array,
  ): Promise<Uint8Array<ArrayBuffer>> => {
    const messageId = crypto.getRandomValues(new Uint8Array(MESSAGE_ID_BYTES));
    const nonce = crypto.getRandomValues(new Uint8Array(NONCE_BYTES));
    const copy = new Uint8Array(plaintext.byteLength);
    copy.set(plaintext);
    const sealed = new Uint8Array(
      await crypto.subtle.encrypt(
        { name: 'AES-GCM', iv: nonce, additionalData: aad(messageId, DIRECTION_TO_SERVER) },
        pair(keys, transport).send,
        copy,
      ),
    );

    const envelope = new Uint8Array(ENVELOPE_HEADER + sealed.length);
    envelope[0] = VERSION;
    envelope.set(messageId, 1);
    envelope.set(nonce, 1 + MESSAGE_ID_BYTES);
    envelope.set(sealed, ENVELOPE_HEADER);

    return envelope;
  };

  const openWith = async (
    transport: 'http' | 'ws',
    envelope: Uint8Array,
  ): Promise<Uint8Array | null> => {
    if (envelope.length <= ENVELOPE_HEADER || envelope[0] !== VERSION) return null;

    const messageId = envelope.slice(1, 1 + MESSAGE_ID_BYTES);
    const nonce = envelope.slice(1 + MESSAGE_ID_BYTES, ENVELOPE_HEADER);

    let plaintext: ArrayBuffer;
    try {
      plaintext = await crypto.subtle.decrypt(
        { name: 'AES-GCM', iv: nonce, additionalData: aad(messageId, DIRECTION_TO_CONSOLE) },
        pair(keys, transport).receive,
        envelope.slice(ENVELOPE_HEADER),
      );
    } catch {
      return null;
    }

    const id = toBase64Url(messageId);
    if (seen.has(id)) return null;
    seen.add(id);
    if (seen.size > 4096) {
      const oldest = seen.values().next();
      if (!oldest.done) seen.delete(oldest.value);
    }

    return new Uint8Array(plaintext);
  };

  return {
    channelId,
    fingerprint,
    seal: (plaintext) => sealWith('ws', plaintext),
    open: (envelope) => openWith('ws', envelope),

    async sealBody(body) {
      const frames: Uint8Array[] = [];
      for (let offset = 0; offset < body.length || offset === 0; offset += MAX_FRAME) {
        const chunk = body.slice(offset, Math.min(offset + MAX_FRAME, body.length));
        const envelope = await sealWith('http', chunk);
        const header = new Uint8Array(4);
        new DataView(header.buffer).setUint32(0, envelope.length, false);
        frames.push(header, envelope);
        if (body.length === 0) break;
      }

      const total = frames.reduce((sum, part) => sum + part.length, 0);
      const framed = new Uint8Array(total);
      let offset = 0;
      for (const part of frames) {
        framed.set(part, offset);
        offset += part.length;
      }

      return framed;
    },

    async openBody(framed) {
      const parts: Uint8Array[] = [];
      let offset = 0;
      while (offset < framed.length) {
        if (offset + 4 > framed.length) return null;
        const length = new DataView(framed.buffer, framed.byteOffset + offset, 4).getUint32(0, false);
        if (length === 0 || offset + 4 + length > framed.length) return null;

        const opened = await openWith('http', framed.slice(offset + 4, offset + 4 + length));
        if (!opened) return null;
        parts.push(opened);
        offset += 4 + length;
      }

      const total = parts.reduce((sum, part) => sum + part.length, 0);
      const body = new Uint8Array(total);
      let written = 0;
      for (const part of parts) {
        body.set(part, written);
        written += part.length;
      }

      return body;
    },
  };
}

function aad(messageId: Uint8Array, direction: number): Uint8Array<ArrayBuffer> {
  const aadBytes = new Uint8Array(2 + messageId.length);
  aadBytes[0] = VERSION;
  aadBytes[1] = direction;
  aadBytes.set(messageId, 2);

  return aadBytes;
}
