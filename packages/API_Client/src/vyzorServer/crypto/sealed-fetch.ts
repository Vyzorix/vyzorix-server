/**
 * `fetch` with the sealed channel applied.
 *
 * The generated client goes through axios and is sealed by its interceptors; a
 * handful of call sites (a raw file upload, a recording download) use `fetch`
 * directly. This is the same treatment for them, so no data path is left as the
 * one exception.
 */
import {
  HEADER_CHANNEL,
  HEADER_ORIGINAL_TYPE,
  HEADER_SEALED,
  SEALED_CONTENT_TYPE,
  ensureServerChannel,
} from './server-channel';
import { serializeBody } from '../rest/_shared/sealed';

export async function sealedFetch(input: string, init: RequestInit = {}): Promise<Response> {
  const channel = await ensureServerChannel();
  if (!channel) return fetch(input, init);

  const headers = new Headers(init.headers);
  headers.set(HEADER_CHANNEL, channel.channelId);

  const serialized = await serializeBody(init.body, headers.get('Content-Type') ?? 'application/json');
  let body: BodyInit | null | undefined = init.body;
  if (serialized) {
    headers.set(HEADER_ORIGINAL_TYPE, serialized.contentType);
    headers.set(HEADER_SEALED, '1');
    headers.set('Content-Type', SEALED_CONTENT_TYPE);
    body = (await channel.sealBody(serialized.bytes)) as BodyInit;
  }

  const response = await fetch(input, { ...init, headers, body });

  const sealedType = response.headers.get('Content-Type') ?? '';
  if (!sealedType.includes(SEALED_CONTENT_TYPE)) return response;

  const opened = await channel.openBody(new Uint8Array(await response.arrayBuffer()));
  if (!opened) throw new Error('the response did not authenticate');

  return new Response(opened as BodyInit, {
    status: response.status,
    statusText: response.statusText,
    headers: {
      'Content-Type': response.headers.get(HEADER_ORIGINAL_TYPE) ?? 'application/octet-stream',
    },
  });
}
