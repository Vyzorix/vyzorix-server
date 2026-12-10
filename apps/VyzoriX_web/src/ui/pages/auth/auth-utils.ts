import { useState } from 'react';
import { parseApiError } from '@/lib/error';

export const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export function authErrorMessage(error: unknown, fallback: string): string {
  const parsed = parseApiError(error);

  return parsed.message || fallback;
}

export function useQueryParam(name: string): string | null {
  const [value] = useState(() => {
    if (typeof window === 'undefined') return null;

    return new URLSearchParams(window.location.search).get(name);
  });

  return value;
}
