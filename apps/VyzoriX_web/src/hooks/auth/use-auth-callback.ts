import { useEffect, useState } from 'react';
import {
  oauth,
  type OAuthCallbackResult,
} from '@vyzorix/api-client';
import { useAuthStore } from '@/stores/auth-store';
import { useMe } from './use-me';

export interface UseAuthCallbackOptions {

  url?: string;

  redirectOnSuccess?: string;

  fetchMe?: boolean;
}

export interface AuthCallbackState {
  result: OAuthCallbackResult | null;
  isLoading: boolean;
  error: string | null;
  hasSession: boolean;
}

export function useAuthCallback(options: UseAuthCallbackOptions = {}): AuthCallbackState {
  const { url, fetchMe = true } = options;
  const [state, setState] = useState<AuthCallbackState>({
    result: null,
    isLoading: true,
    error: null,
    hasSession: false,
  });

  const setFromMeResponse = useAuthStore((s) => s.setFromMeResponse);
  const meQuery = useMe();

  const meRefetch = meQuery.refetch;

  useEffect(() => {
    const targetUrl = url ?? (typeof window !== 'undefined' ? window.location.href : '');

    let cancelled = false;

    async function run() {
      if (!targetUrl) {
        setState({ result: null, isLoading: false, error: 'No callback URL', hasSession: false });
        return;
      }
      const parsed = oauth.parseCallback(targetUrl);
      if (cancelled) return;

      if (!fetchMe) {
        setState({
          result: parsed,
          isLoading: false,
          error: parsed.success ? null : parsed.errorMessage ?? 'OAuth authentication failed',
          hasSession: parsed.success,
        });
        return;
      }

      let me = null;
      try {
        me = await meRefetch();
      } catch {
        me = null;
      }
      if (cancelled) return;
      if (me) {
        setFromMeResponse(me);
      }

      // A valid session wins over a stale provider error. A duplicate callback can
      // consume the single-use OAuth state after the first request already created
      // the session; showing "expired" there is a flash, not a real failure.
      if (me) {
        setState({ result: parsed, isLoading: false, error: null, hasSession: true });
        return;
      }

      setState({
        result: parsed,
        isLoading: false,
        error: parsed.success
          ? 'The sign-in did not create a session. Try again.'
          : parsed.errorMessage ?? 'OAuth authentication failed',
        hasSession: false,
      });
    }

    void run();
    return () => {
      cancelled = true;
    };
  }, [url, fetchMe, meRefetch, setFromMeResponse]);

  return state;
}

export function useInitiateGoogleLogin() {
  return (redirectAfterCallback?: string) =>
    oauth.initiateGoogleLogin({ redirectAfterCallback });
}

export function useInitiateGitHubLogin() {
  return (redirectAfterCallback?: string) =>
    oauth.initiateGitHubLogin({ redirectAfterCallback });
}
