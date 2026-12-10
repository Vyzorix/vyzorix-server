import { useQueryClient } from '@tanstack/react-query';
import { customAxios } from '@vyzorix/api-client/generated';
import type { WebAuthnCredential as WebAuthnCredentialWire } from '@vyzorix/api-client';
import {
  invalidateGetAuthWebauthnCredentials,
  postAuthStepUpWebauthnBegin,
  postAuthStepUpWebauthnFinish,
  postAuthWebauthnRegisterBegin,
  postAuthWebauthnRegisterFinish,
  useDeleteAuthWebauthnCredentialsId,
  useGetAuthWebauthnCredentials,
} from '@/generated-rq/webauthn/webauthn';

export interface WebAuthnCredential {
  id: string;
  label: string;
  created_at: number;
  last_used_at?: number;
}

export function isWebAuthnSupported(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.PublicKeyCredential !== 'undefined' &&
    typeof navigator !== 'undefined' &&
    typeof navigator.credentials !== 'undefined'
  );
}

export function isAndroidBrowser(): boolean {
  return typeof navigator !== 'undefined' && /android/i.test(navigator.userAgent);
}

export function isPasskeyCancelled(error: unknown): boolean {
  if (error == null || typeof error !== 'object') return false;
  const { name, message } = error as { name?: unknown; message?: unknown };
  if (name === 'NotAllowedError' || name === 'AbortError') return true;
  return typeof message === 'string' && /cancel/i.test(message);
}

function base64urlToBuffer(value: string): ArrayBuffer {
  const padded = value.replace(/-/g, '+').replace(/_/g, '/').padEnd(Math.ceil(value.length / 4) * 4, '=');
  const binary = window.atob(padded);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
  return bytes.buffer;
}

function bufferToBase64url(buffer: ArrayBuffer): string {
  const bytes = new Uint8Array(buffer);
  let binary = '';
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return window.btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

function decodeCreationOptions(options: any): PublicKeyCredentialCreationOptions {
  const publicKey = options?.publicKey ?? options?.public_key ?? options;
  return {
    ...publicKey,
    challenge: base64urlToBuffer(publicKey.challenge),
    user: { ...publicKey.user, id: base64urlToBuffer(publicKey.user.id) },
    excludeCredentials: (publicKey.excludeCredentials ?? []).map((credential: any) => ({
      ...credential,
      id: base64urlToBuffer(credential.id),
    })),
  } as PublicKeyCredentialCreationOptions;
}

function decodeRequestOptions(options: any): PublicKeyCredentialRequestOptions {
  const publicKey = options?.publicKey ?? options?.public_key ?? options;
  return {
    ...publicKey,
    challenge: base64urlToBuffer(publicKey.challenge),
    allowCredentials: (publicKey.allowCredentials ?? []).map((credential: any) => ({
      ...credential,
      id: base64urlToBuffer(credential.id),
    })),
  } as PublicKeyCredentialRequestOptions;
}

function credentialToJSON(credential: PublicKeyCredential): WebAuthnCredentialWire {
  const response = credential.response as any;
  const json: Record<string, unknown> = {
    id: credential.id,
    rawId: bufferToBase64url(credential.rawId),
    type: credential.type,
    clientExtensionResults: credential.getClientExtensionResults(),
    response: {
      clientDataJSON: bufferToBase64url(response.clientDataJSON),
    },
  };
  const body = json.response as Record<string, unknown>;
  if (response.attestationObject) {
    body.attestationObject = bufferToBase64url(response.attestationObject);
  }
  if (response.authenticatorData) {
    body.authenticatorData = bufferToBase64url(response.authenticatorData);
    body.signature = bufferToBase64url(response.signature);
    body.userHandle = response.userHandle ? bufferToBase64url(response.userHandle) : null;
  }
  return json as WebAuthnCredentialWire;
}

export function useWebAuthnCredentials() {
  return useGetAuthWebauthnCredentials<{ credentials: WebAuthnCredential[] }>({
    query: {
      staleTime: 30_000,
      select: (data) => ({
        credentials: (data.credentials ?? []).map((credential) => ({
          id: credential.id ?? '',
          label: credential.label ?? '',
          created_at: credential.created_at ?? 0,
          last_used_at: credential.last_used_at,
        })),
      }),
    },
  });
}

export function useDeleteWebAuthnCredential() {
  const queryClient = useQueryClient();

  return useDeleteAuthWebauthnCredentialsId({
    mutation: {
      onSuccess: () => {
        void invalidateGetAuthWebauthnCredentials(queryClient);
      },
    },
  });
}

export async function registerWebAuthnPasskey(label: string): Promise<WebAuthnCredential> {
  const begin = await postAuthWebauthnRegisterBegin();

  const credential = (await navigator.credentials.create({
    publicKey: decodeCreationOptions(begin.public_key),
  })) as PublicKeyCredential | null;
  if (!credential) throw new Error('passkey registration was cancelled');

  const result = await postAuthWebauthnRegisterFinish(credentialToJSON(credential), {
    session_id: begin.session_id ?? '',
    label,
  });
  return {
    id: result.id ?? '',
    label: result.label ?? label,
    created_at: result.created_at ?? Date.now(),
    last_used_at: result.last_used_at,
  };
}

export async function stepUpWithPasskey(challengeID: string): Promise<void> {
  const begin = await postAuthStepUpWebauthnBegin({ challenge_id: challengeID });

  const credential = (await navigator.credentials.get({
    publicKey: decodeRequestOptions(begin.public_key),
  })) as PublicKeyCredential | null;
  if (!credential) throw new Error('device unlock was cancelled');

  await postAuthStepUpWebauthnFinish(credentialToJSON(credential), { challenge_id: challengeID });
}

export async function signInWithPasskey(): Promise<void> {
  const begin = await customAxios<{ session_id: string; public_key: unknown }>({
    url: '/auth/webauthn/login/begin',
    method: 'POST',
  });

  const credential = (await navigator.credentials.get({
    publicKey: decodeRequestOptions(begin.public_key),
  })) as PublicKeyCredential | null;
  if (!credential) throw new Error('passkey sign-in was cancelled');

  await customAxios<{ message: string }>({
    url: '/auth/webauthn/login/finish',
    method: 'POST',
    params: { session_id: begin.session_id },
    data: credentialToJSON(credential),
  });
}
