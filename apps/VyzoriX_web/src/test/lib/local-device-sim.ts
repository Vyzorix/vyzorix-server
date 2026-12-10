const DOMAIN = 'vyzorix-local-channel-v1';
const VERSION = 1;
const HEADER = 1 + 16 + 12;

export function base64Url(bytes: Uint8Array): string {
  let binary = '';
  for (const byte of bytes) binary += String.fromCharCode(byte);

  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

export function unBase64Url(value: string): Uint8Array<ArrayBuffer> {
  const padded = value.replace(/-/g, '+').replace(/_/g, '/');
  const binary = atob(padded.padEnd(Math.ceil(padded.length / 4) * 4, '='));
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);

  return bytes;
}

export function pemOf(der: Uint8Array): string {
  const body = btoa(String.fromCharCode(...der)).match(/.{1,64}/g)?.join('\n') ?? '';

  return `-----BEGIN PUBLIC KEY-----\n${body}\n-----END PUBLIC KEY-----\n`;
}

async function hkdf(
  shared: Uint8Array<ArrayBuffer>,
  salt: Uint8Array<ArrayBuffer>,
  label: string,
): Promise<CryptoKey> {
  const base = await crypto.subtle.importKey('raw', shared, 'HKDF', false, ['deriveBits']);
  const bits = await crypto.subtle.deriveBits(
    {
      name: 'HKDF',
      hash: 'SHA-256',
      salt,
      info: new TextEncoder().encode(`${DOMAIN} ${label}`),
    },
    base,
    256,
  );

  return crypto.subtle.importKey('raw', bits, 'AES-GCM', false, ['encrypt', 'decrypt']);
}

export interface SimulatedDevice {
  deviceKeyPem: string;
  fingerprint: string;

  respond: (
    clientPublicKey: string,
    nonce: string,
    deviceId: string,
  ) => Promise<{ body: Record<string, unknown>; channel: SimulatedChannel }>;
}

export interface SimulatedChannel {

  seal: (transport: 'http' | 'ws', plaintext: Uint8Array) => Promise<Uint8Array>;

  open: (transport: 'http' | 'ws', envelope: Uint8Array) => Promise<Uint8Array | null>;
  seen: Set<string>;
}

export async function simulateDevice(): Promise<SimulatedDevice> {
  const identity = await crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, true, [
    'sign',
    'verify',
  ]);
  const deviceKeyDer = new Uint8Array(await crypto.subtle.exportKey('spki', identity.publicKey));
  const deviceKeyPem = pemOf(deviceKeyDer);
  const fingerprint = base64Url(new Uint8Array(await crypto.subtle.digest('SHA-256', deviceKeyDer)));

  return {
    deviceKeyPem,
    fingerprint,
    async respond(clientPublicKey, nonce, deviceId) {
      const ephemeral = await crypto.subtle.generateKey({ name: 'ECDH', namedCurve: 'P-256' }, true, [
        'deriveBits',
      ]);
      const devicePub = base64Url(new Uint8Array(await crypto.subtle.exportKey('spki', ephemeral.publicKey)));
      const transcript = `${DOMAIN}|${deviceId}|${clientPublicKey}|${devicePub}|${nonce}`;
      const signature = new Uint8Array(
        await crypto.subtle.sign(
          { name: 'ECDSA', hash: 'SHA-256' },
          identity.privateKey,
          new TextEncoder().encode(transcript),
        ),
      );

      const peer = await crypto.subtle.importKey(
        'spki',
        unBase64Url(clientPublicKey),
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

      const keys = {
        httpToDevice: await hkdf(shared, salt, 'http c2s'),
        httpToConsole: await hkdf(shared, salt, 'http s2c'),
        wsToDevice: await hkdf(shared, salt, 'ws c2s'),
        wsToConsole: await hkdf(shared, salt, 'ws s2c'),
      };

      const channel: SimulatedChannel = {
        seen: new Set<string>(),
        async seal(transport, plaintext) {
          const id = crypto.getRandomValues(new Uint8Array(16));
          const iv = crypto.getRandomValues(new Uint8Array(12));
          const copy = new Uint8Array(plaintext.byteLength);
          copy.set(plaintext);
          const sealed = new Uint8Array(
            await crypto.subtle.encrypt(
              { name: 'AES-GCM', iv, additionalData: aad(id, 2) },
              transport === 'http' ? keys.httpToConsole : keys.wsToConsole,
              copy,
            ),
          );
          const envelope = new Uint8Array(HEADER + sealed.length);
          envelope[0] = VERSION;
          envelope.set(id, 1);
          envelope.set(iv, 17);
          envelope.set(sealed, HEADER);

          return envelope;
        },
        async open(transport, envelope) {
          if (envelope.length <= HEADER || envelope[0] !== VERSION) return null;
          const id = envelope.slice(1, 17);
          const iv = envelope.slice(17, HEADER);
          try {
            const opened = await crypto.subtle.decrypt(
              { name: 'AES-GCM', iv, additionalData: aad(id, 1) },
              transport === 'http' ? keys.httpToDevice : keys.wsToDevice,
              envelope.slice(HEADER),
            );

            return new Uint8Array(opened);
          } catch {
            return null;
          }
        },
      };

      return {
        body: {
          v: VERSION,
          channelId: base64Url(crypto.getRandomValues(new Uint8Array(16))),
          devicePub,
          deviceKey: deviceKeyPem,
          signature: base64Url(signature),
          keyFingerprint: fingerprint,
        },
        channel,
      };
    },
  };
}

function aad(messageId: Uint8Array, direction: number): Uint8Array<ArrayBuffer> {
  const out = new Uint8Array(2 + messageId.length);
  out[0] = VERSION;
  out[1] = direction;
  out.set(messageId, 2);

  return out;
}
