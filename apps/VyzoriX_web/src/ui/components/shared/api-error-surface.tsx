import { Button } from '@vyzorix/ui';
import { parseApiError } from '@/lib/error';
import { StatusSurface } from '@/ui/components/shared/surface-state';
import { MfaRequiredSurface } from '@/ui/components/shared/mfa-required-surface';
import { OfflineCharacter } from '@/ui/components/shared/offline-character';

export function isMfaRequiredError(error: unknown): boolean {
  return (error as { code?: string } | null)?.code === 'AUTH_MFA_REQUIRED';
}

export interface ApiErrorSurfaceProps {
  title: string;
  error: unknown;
  onRetry?: () => void;

  onLogin?: () => void;

  mfaScope?: 'organisation' | 'instance';
}

const SESSION_EXPIRED_CODES = new Set([
  'AUTH_SESSION_EXPIRED',
  'AUTH_SESSION_IDLE_EXPIRED',
  'AUTH_SESSION_REVOKED',
  'AUTH_TOKEN_EXPIRED',
  'AUTH_TOKEN_INVALID',
]);

export function isSessionExpiredError(error: unknown): boolean {
  return SESSION_EXPIRED_CODES.has(String(parseApiError(error).code ?? ''));
}

interface ErrorCopy {
  title?: string;
  detail: string;
  illustration: 'access' | 'activity' | 'resources';
  /** True when the failure was the connection, not the server. */
  offline?: boolean;
}

function copyFor(error: unknown): ErrorCopy {
  const parsed = parseApiError(error);
  const code = String(parsed.code ?? '');
  const message = parsed.message ?? '';

  if (code === 'CIRCUIT_OPEN' || /^Circuit OPEN/i.test(message)) {
    return {
      title: 'Could not reach the server',
      detail:
        'The connection dropped while we checked. Check your network and try again — nothing was changed.',
      illustration: 'activity',
      offline: true,
    };
  }

  if (code === 'STEP_UP_REQUIRED') {
    return {
      title: 'Confirm it’s you',
      detail: 'This action needs a fresh confirmation. Use the confirmation dialog to continue.',
      illustration: 'access',
    };
  }
  if (code === 'STEP_UP_API_KEY_FORBIDDEN') {
    return {
      title: 'API key not permitted',
      detail: 'This key cannot perform that action. It needs an exemption, and its owner must have MFA enabled.',
      illustration: 'access',
    };
  }
  if (code === 'AUTH_MFA_REQUIRED') {
    return { detail: message, illustration: 'access' };
  }

  if (code === 'AUTH_SESSION_IDLE_EXPIRED') {
    return {
      title: 'Signed out after inactivity',
      detail: 'Your session ended after a period of inactivity. Sign in again to continue.',
      illustration: 'access',
    };
  }

  if (code === 'AUTH_SESSION_EXPIRED' || code === 'AUTH_SESSION_REVOKED' || code === 'AUTH_TOKEN_EXPIRED' || code === 'AUTH_TOKEN_INVALID') {
    return {
      title: 'Your session has ended',
      detail: 'Sign in again to continue. Nothing was changed.',
      illustration: 'access',
    };
  }

  if (code === 'AUTHZ_INSUFFICIENT_PERMISSIONS' || code === 'AUTHZ_SCOPE_FORBIDDEN' || code === 'AUTHZ_ORG_MEMBERSHIP_REQUIRED' || code === 'AUTHZ_ORG_OWNERSHIP_REQUIRED' || code === 'AUTHZ_DEVICE_ACCESS_DENIED') {
    return {
      title: 'Not permitted',
      detail:
        message && message !== 'insufficient permissions' && message !== 'Access denied'
          ? message
          : 'You do not have permission to do that. Ask an organisation administrator if you need access.',
      illustration: 'access',
    };
  }

  if (code === 'RATE_LIMIT_EXCEEDED' || parsed.statusCode === 429) {
    return {
      title: 'Too many requests',
      detail: 'Wait a moment, then try again.',
      illustration: 'activity',
    };
  }

  if (parsed.statusCode === 0) {
    return {
      title: 'Could not reach the server',
      detail: 'Check your connection and try again.',
      illustration: 'activity',
      offline: true,
    };
  }

  if (message.startsWith('this capability is disabled by organisation policy')) {
    return {
      title: 'Turned off by policy',
      detail: 'This action is turned off by your organisation’s policy. Ask an administrator if it should be enabled.',
      illustration: 'access',
    };
  }

  if (parsed.statusCode >= 500) {
    return { detail: 'The server could not complete the request. Try again in a moment. Nothing was changed.', illustration: 'activity' };
  }

  if (parsed.statusCode === 403) {
    return {
      title: 'Not permitted',
      detail: message || 'You do not have permission to do that.',
      illustration: 'access',
    };
  }

  return { detail: message || 'The request could not be completed.', illustration: 'resources' };
}

export function ApiErrorSurface({ title, error, onRetry, onLogin, mfaScope }: ApiErrorSurfaceProps) {
  if (isMfaRequiredError(error)) {
    return <MfaRequiredSurface scope={mfaScope} />;
  }

  const copy = copyFor(error);
  const sessionExpired = isSessionExpiredError(error);

  const retryAction = onRetry ?? (copy.offline ? () => window.location.reload() : undefined);

  const action =
    sessionExpired && onLogin ? (
      <Button variant="secondary" size="sm" icon="log-in" type="button" onClick={onLogin}>
        Log in to get another session
      </Button>
    ) : retryAction ? (
      <Button variant="secondary" size="sm" icon="refresh-cw" type="button" onClick={retryAction}>
        Try again
      </Button>
    ) : undefined;

  return (
    <StatusSurface
      illustrationNode={copy.offline ? <OfflineCharacter /> : undefined}
      illustration={copy.illustration}
      tone="error"
      title={copy.title ?? title}
      detail={copy.detail}
      actions={action}
    />
  );
}
