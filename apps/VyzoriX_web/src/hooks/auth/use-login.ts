import { useMutation } from '@tanstack/react-query';
import { postAuthLogin, getAuthMe } from '@/generated-rq/auth/auth-session';
import type { LoginRequest, LoginResult } from '@vyzorix/api-client';
import { useAuthStore, type MfaChallenge } from '@/stores/auth-store';
import { useVyzorAnalyticsOptional } from '@/hooks/analytics/use-vyzor-analytics';

export function useLogin() {
  const setFromMeResponse = useAuthStore((s) => s.setFromMeResponse);
  const setMfaChallenge = useAuthStore((s) => s.setMfaChallenge);
  const { track, events } = useVyzorAnalyticsOptional();

  return useMutation<LoginResult, Error, { data: LoginRequest }>({
    mutationFn: async ({ data }) => {
      const result = await postAuthLogin(data);

      if (result.requires_mfa) {
        const challenge: MfaChallenge = {
          userId: result.user_id ?? '',
          email: result.email ?? '',
          name: result.name ?? '',
          mfaEnabled: result.mfa_enabled ?? false,
          token: (result as LoginResult & { mfa_challenge_token?: string }).mfa_challenge_token ?? '',
          expiresAt:
            (result as LoginResult & { mfa_challenge_expires_at?: number }).mfa_challenge_expires_at ?? 0,
        };
        setMfaChallenge(challenge);
        return result;
      }

      const me = await getAuthMe();
      if (me) setFromMeResponse(me);
      return result;
    },
    onSuccess: (result) => {
      // A password accepted pending MFA is not a completed login; the second
      // factor is what decides it.
      if (result.requires_mfa) return;
      track(events.loginSucceeded, { mfa: false });
    },
    onError: (error) => {
      // The message is truncated and never includes the submitted email: the
      // analytics sink must not become a store of credentials or identifiers.
      track(events.loginFailed, { reason: error.message.slice(0, 120) });
    },
  });
}
