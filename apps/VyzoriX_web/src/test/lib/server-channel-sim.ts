const DOMAIN = 'vyzorix-server-channel-v1';
const VERSION = 1;
const HEADER = 1 + 16 + 12;
const MAX_FRAME = 256 * 1024;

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
    { name: 'HKDF', hash: 'SHA-256', salt, info: new TextEncoder().encode(`${DOMAIN} ${label}`) },
    base,
    256,
  );

  return crypto.subtle.importKey('raw', bits, 'AES-GCM', false, ['encrypt', 'decrypt']);
}

export interface SimulatedServerChannel {
  sealBody: (body: Uint8Array) => Promise<Uint8Array>;
  openBody: (framed: Uint8Array) => Promise<Uint8Array | null>;
  sealFrame: (frame: Uint8Array) => Promise<Uint8Array>;
  openFrame: (envelope: Uint8Array) => Promise<Uint8Array | null>;
}

export interface SimulatedServer {
  fingerprint: string;

  fingerprintOfAnotherKey: () => Promise<string>;
  respond: (request: {
    clientPub: string;
    nonce: string;
  }) => Promise<{ body: Record<string, unknown>; channel: SimulatedServerChannel }>;
}

export async function simulateServer(): Promise<SimulatedServer> {
  const identity = await crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, true, [
    'sign',
    'verify',
  ]);
  const keyDer = new Uint8Array(await crypto.subtle.exportKey('spki', identity.publicKey));
  const keyPem = pemOf(keyDer);
  const fingerprint = base64Url(new Uint8Array(await crypto.subtle.digest('SHA-256', keyDer)));

  const other = await crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, true, [
    'sign',
    'verify',
  ]);
  const otherDer = new Uint8Array(await crypto.subtle.exportKey('spki', other.publicKey));

  return {
    fingerprint,
    fingerprintOfAnotherKey: async () =>
      base64Url(new Uint8Array(await crypto.subtle.digest('SHA-256', otherDer))),
    async respond({ clientPub, nonce }) {
      const ephemeral = await crypto.subtle.generateKey(
        { name: 'ECDH', namedCurve: 'P-256' },
        true,
        ['deriveBits'],
      );
      const serverPub = base64Url(new Uint8Array(await crypto.subtle.exportKey('spki', ephemeral.publicKey)));
      const transcript = [DOMAIN, clientPub, serverPub, nonce].join('|');
      const signature = new Uint8Array(
        await crypto.subtle.sign(
          { name: 'ECDSA', hash: 'SHA-256' },
          identity.privateKey,
          new TextEncoder().encode(transcript),
        ),
      );

      const peer = await crypto.subtle.importKey(
        'spki',
        unBase64Url(clientPub),
        { name: 'ECDH', namedCurve: 'P-256' },
        false,
        [],
      );
      const shared = new Uint8Array(
        await crypto.subtle.deriveBits({ name: 'ECDH', public: peer }, ephemeral.privateKey, 256),
      ) as Uint8Array<ArrayBuffer>;
      const salt = new Uint8Array(
        await crypto.subtle.digest('SHA-256', new TextEncoder().encode(transcript)),
      ) as Uint8Array<ArrayBuffer>;

      const keys = {
        httpToServer: await hkdf(shared, salt, 'http c2s'),
        httpToConsole: await hkdf(shared, salt, 'http s2c'),
        wsToServer: await hkdf(shared, salt, 'ws c2s'),
        wsToConsole: await hkdf(shared, salt, 'ws s2c'),
      };

      const seen = new Set<string>();

      const openWith = async (
        key: CryptoKey,
        envelope: Uint8Array,
      ): Promise<Uint8Array | null> => {
        if (envelope.length <= HEADER || envelope[0] !== VERSION) return null;
        const id = envelope.slice(1, 17);
        const iv = envelope.slice(17, HEADER);
        try {
          const opened = await crypto.subtle.decrypt(
            { name: 'AES-GCM', iv, additionalData: aad(id, 1) },
            key,
            envelope.slice(HEADER),
          );
          const idText = base64Url(id);
          if (seen.has(idText)) return null;
          seen.add(idText);

          return new Uint8Array(opened);
        } catch {
          return null;
        }
      };

      const sealWith = async (
        key: CryptoKey,
        plaintext: Uint8Array,
      ): Promise<Uint8Array<ArrayBuffer>> => {
        const id = crypto.getRandomValues(new Uint8Array(16));
        const iv = crypto.getRandomValues(new Uint8Array(12));
        const copy = new Uint8Array(plaintext.byteLength);
        copy.set(plaintext);
        const sealed = new Uint8Array(
          await crypto.subtle.encrypt(
            { name: 'AES-GCM', iv, additionalData: aad(id, 2) },
            key,
            copy,
          ),
        );
        const envelope = new Uint8Array(HEADER + sealed.length);
        envelope[0] = VERSION;
        envelope.set(id, 1);
        envelope.set(iv, 17);
        envelope.set(sealed, HEADER);

        return envelope;
      };

      const channel: SimulatedServerChannel = {
        sealFrame: (frame) => sealWith(keys.wsToConsole, frame),
        openFrame: (envelope) => openWith(keys.wsToServer, envelope),

        async sealBody(body) {
          const frames: Uint8Array[] = [];
          for (let offset = 0; offset < body.length || offset === 0; offset += MAX_FRAME) {
            const envelope = await sealWith(
              keys.httpToConsole,
              body.slice(offset, Math.min(offset + MAX_FRAME, body.length)),
            );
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
            const length = new DataView(
              framed.buffer,
              framed.byteOffset + offset,
              4,
            ).getUint32(0, false);
            if (length === 0 || offset + 4 + length > framed.length) return null;
            const opened = await openWith(
              keys.httpToServer,
              framed.slice(offset + 4, offset + 4 + length),
            );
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

      return {
        body: {
          v: VERSION,
          channelId: base64Url(crypto.getRandomValues(new Uint8Array(16))),
          serverPub,
          serverKey: keyPem,
          signature: base64Url(signature),
          fingerprint,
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
