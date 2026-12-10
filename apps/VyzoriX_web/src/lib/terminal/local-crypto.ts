const DOMAIN = 'vyzorix-local-channel-v1';
const VERSION = 1;
const MESSAGE_ID_BYTES = 16;
const NONCE_BYTES = 12;
const ENVELOPE_HEADER = 1 + MESSAGE_ID_BYTES + NONCE_BYTES;

const DIRECTION_TO_DEVICE = 1;
const DIRECTION_TO_CONSOLE = 2;

export type LocalTransport = 'http' | 'ws';

export interface LocalChannel {
  readonly channelId: string;
  readonly deviceKeyFingerprint: string;
  seal(transport: LocalTransport, plaintext: Uint8Array): Promise<Uint8Array<ArrayBuffer>>;

  open(transport: LocalTransport, envelope: Uint8Array): Promise<Uint8Array | null>;
}

export interface HandshakeResponse {
  v: number;
  channelId: string;
  devicePub: string;
  deviceKey: string;
  signature: string;
  keyFingerprint: string;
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

export function pemToDer(pem: string): Uint8Array<ArrayBuffer> {
  const body = pem
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line.length > 0 && !line.startsWith('-----'))
    .join('');

  return fromBase64Url(body.replace(/\+/g, '-').replace(/\//g, '_'));
}

export async function fingerprintOf(pem: string): Promise<string> {
  const digest = await crypto.subtle.digest('SHA-256', pemToDer(pem));

  return toBase64Url(new Uint8Array(digest));
}

export function handshakeTranscript(
  deviceId: string,
  clientPublicKey: string,
  devicePublicKey: string,
  nonce: string,
): string {
  return `${DOMAIN}|${deviceId}|${clientPublicKey}|${devicePublicKey}|${nonce}`;
}

interface Keys {
  httpToDevice: CryptoKey;
  httpToConsole: CryptoKey;
  wsToDevice: CryptoKey;
  wsToConsole: CryptoKey;
}

function keyPair(keys: Keys, transport: LocalTransport) {
  if (transport === 'http') return { send: keys.httpToDevice, receive: keys.httpToConsole };

  return { send: keys.wsToDevice, receive: keys.wsToConsole };
}

async function hkdf(
  shared: Uint8Array<ArrayBuffer>,
  salt: Uint8Array<ArrayBuffer>,
  info: string,
): Promise<CryptoKey> {
  const base = await crypto.subtle.importKey('raw', shared, 'HKDF', false, ['deriveBits']);
  const bits = await crypto.subtle.deriveBits(
    { name: 'HKDF', hash: 'SHA-256', salt, info: new TextEncoder().encode(`${DOMAIN} ${info}`) },
    base,
    256,
  );

  return crypto.subtle.importKey('raw', bits, 'AES-GCM', false, ['encrypt', 'decrypt']);
}

export async function establishChannel(
  deviceId: string,
  origin: string,
  leaseFingerprint: string,
  fetchImpl: typeof fetch = fetch,
): Promise<LocalChannel> {
  if (!leaseFingerprint) {
    throw new Error('this lease does not name a device key, so the channel cannot be authenticated');
  }
  if (!crypto?.subtle) {
    throw new Error('this browser cannot encrypt the local channel');
  }

  const ephemeral = await crypto.subtle.generateKey({ name: 'ECDH', namedCurve: 'P-256' }, true, [
    'deriveBits',
  ]);
  const clientPublicKey = toBase64Url(new Uint8Array(await crypto.subtle.exportKey('spki', ephemeral.publicKey)));
  const nonce = toBase64Url(crypto.getRandomValues(new Uint8Array(16)));

  const response = await fetchImpl(`${origin}/__local/handshake`, {
    method: 'POST',
    credentials: 'omit',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ v: VERSION, clientPub: clientPublicKey, nonce }),
  });
  if (!response.ok) {
    throw new Error(`the device refused the encrypted channel (${response.status})`);
  }

  const handshake = (await response.json()) as HandshakeResponse;
  if (handshake.v !== VERSION) throw new Error('the device answered an unknown channel version');
  if (handshake.keyFingerprint !== leaseFingerprint) {
    throw new Error('the device key does not match the one this lease names');
  }
  if ((await fingerprintOf(handshake.deviceKey)) !== leaseFingerprint) {
    throw new Error('the device key does not match its own fingerprint');
  }

  const deviceKey = await crypto.subtle.importKey(
    'spki',
    pemToDer(handshake.deviceKey),
    { name: 'ECDSA', namedCurve: 'P-256' },
    false,
    ['verify'],
  );
  const transcript = handshakeTranscript(deviceId, clientPublicKey, handshake.devicePub, nonce);
  const authentic = await crypto.subtle.verify(
    { name: 'ECDSA', hash: 'SHA-256' },
    deviceKey,
    fromBase64Url(handshake.signature),
    new TextEncoder().encode(transcript),
  );
  if (!authentic) throw new Error('the device could not prove it holds the leased key');

  const peer = await crypto.subtle.importKey(
    'spki',
    fromBase64Url(handshake.devicePub),
    { name: 'ECDH', namedCurve: 'P-256' },
    false,
    [],
  );
  const shared = new Uint8Array(
    await crypto.subtle.deriveBits({ name: 'ECDH', public: peer }, ephemeral.privateKey, 256),
  );
  const salt = new Uint8Array(
    await crypto.subtle.digest('SHA-256', new TextEncoder().encode(transcript)),
  ) as Uint8Array<ArrayBuffer>;

  const keys: Keys = {
    httpToDevice: await hkdf(shared, salt, 'http c2s'),
    httpToConsole: await hkdf(shared, salt, 'http s2c'),
    wsToDevice: await hkdf(shared, salt, 'ws c2s'),
    wsToConsole: await hkdf(shared, salt, 'ws s2c'),
  };

  return createChannel(handshake.channelId, leaseFingerprint, keys);
}

function createChannel(channelId: string, deviceKeyFingerprint: string, keys: Keys): LocalChannel {

  const seen = new Set<string>();

  return {
    channelId,
    deviceKeyFingerprint,

    async seal(transport, plaintext) {
      const messageId = crypto.getRandomValues(new Uint8Array(MESSAGE_ID_BYTES));
      const nonce = crypto.getRandomValues(new Uint8Array(NONCE_BYTES));
      const copy = new Uint8Array(plaintext.byteLength);
      copy.set(plaintext);
      const sealed = new Uint8Array(
        await crypto.subtle.encrypt(
          { name: 'AES-GCM', iv: nonce, additionalData: additionalData(messageId, DIRECTION_TO_DEVICE) },
          keyPair(keys, transport).send,
          copy,
        ),
      );

      const envelope = new Uint8Array(ENVELOPE_HEADER + sealed.length);
      envelope[0] = VERSION;
      envelope.set(messageId, 1);
      envelope.set(nonce, 1 + MESSAGE_ID_BYTES);
      envelope.set(sealed, ENVELOPE_HEADER);

      return envelope;
    },

    async open(transport, envelope) {
      if (envelope.length <= ENVELOPE_HEADER || envelope[0] !== VERSION) return null;

      const messageId = envelope.slice(1, 1 + MESSAGE_ID_BYTES);
      const nonce = envelope.slice(1 + MESSAGE_ID_BYTES, ENVELOPE_HEADER);
      const sealed = envelope.slice(ENVELOPE_HEADER);

      let plaintext: ArrayBuffer;
      try {
        plaintext = await crypto.subtle.decrypt(
          { name: 'AES-GCM', iv: nonce, additionalData: additionalData(messageId, DIRECTION_TO_CONSOLE) },
          keyPair(keys, transport).receive,
          sealed,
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
    },
  };
}

function additionalData(messageId: Uint8Array, direction: number): Uint8Array<ArrayBuffer> {
  const aad = new Uint8Array(2 + messageId.length);
  aad[0] = VERSION;
  aad[1] = direction;
  aad.set(messageId, 2);

  return aad;
}
