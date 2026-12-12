export function describeError(error: unknown): string {
  const status = getStatus(error);
  const detail = getMessage(error);
  const code = getCode(error);

  if (code === 'STEP_UP_REQUIRED') {
    return 'Confirm it’s you to continue.';
  }
  if (code === 'STEP_UP_UNAVAILABLE') {
    return 'Extra confirmation is unavailable. Add a passkey or enable email delivery in Profile → Security.';
  }
  if (code === 'STEP_UP_API_KEY_FORBIDDEN') {
    return 'This API key cannot perform that action. It needs an exemption, and its owner must have MFA enabled.';
  }
  if (code === 'AUTH_MFA_REQUIRED') {
    return 'Two-factor authentication is required for this organisation. Set it up in Profile → Security.';
  }
  if (code === 'AUTH_SESSION_IDLE_EXPIRED') {
    return 'Your session ended after a period of inactivity. Sign in again.';
  }
  if (code === 'AUTH_SESSION_EXPIRED' || code === 'AUTH_SESSION_REVOKED' || code === 'AUTH_TOKEN_EXPIRED' || code === 'AUTH_TOKEN_INVALID') {
    return 'Your session has ended. Sign in again.';
  }
  const lowerDetail = detail.toLowerCase();
  if (code === 'AUTH_SIGNING_KEY_MISSING' || lowerDetail.includes('missing required signature')) {
    return 'This console session cannot sign requests. Reload the page; if it keeps happening, sign in again.';
  }
  if (status === 429) {
    return 'Too many requests. Wait a moment and try again.';
  }
  if (status === 403) {
    if (detail.startsWith('this capability is disabled by organisation policy')) {
      return 'This action is turned off by your organisation’s policy.';
    }
    return detail && detail !== 'insufficient permissions' && detail !== 'Access denied'
      ? detail
      : 'You do not have permission to do that.';
  }
  if (status === 401) {
    return 'Your session has ended. Sign in again.';
  }
  if (status === 0) {
    return 'Could not reach the server. Check your connection and try again.';
  }
  if (status !== undefined && status >= 500) {
    return 'The server could not complete the request. Try again in a moment.';
  }
  if (status !== undefined) {
    return detail ? `${detail} (${status})` : `The request failed (${status}).`;
  }
  if (detail) {
    return detail;
  }
  return 'The request failed before it reached the system.';
}

function getCode(error: unknown): string | undefined {
  if (error == null || typeof error !== 'object') return undefined;
  const record = error as { code?: unknown };
  return typeof record.code === 'string' ? record.code : undefined;
}

function getStatus(error: unknown): number | undefined {
  if (error == null || typeof error !== 'object') return undefined;
  const record = error as { statusCode?: unknown; status?: unknown };
  if (typeof record.statusCode === 'number') return record.statusCode;
  if (typeof record.status === 'number') return record.status;
  return undefined;
}

function getMessage(error: unknown): string {
  if (error instanceof Error) return error.message;
  if (typeof error === 'string') return error;
  return '';
}
