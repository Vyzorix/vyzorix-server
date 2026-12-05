import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { Button, Field, Input, Modal } from '@vyzorix/ui';
import { useStepUp, type StepUpRequiredDetails } from '@/hooks/security/use-step-up';
import {
  isPasskeyCancelled,
  isWebAuthnSupported,
  stepUpWithPasskey,
} from '@/hooks/security/use-webauthn';
import { describeError } from '@/lib/error';

export interface StepUpModalProps {
  details: StepUpRequiredDetails;
  onVerified: () => void;
  onCancel: () => void;
}

type Mode = 'webauthn' | 'choose' | 'email' | 'code';

function actionLabel(action: string | undefined): string {
  switch (action) {
    case 'api-keys':
      return 'manage API keys';
    case 'sessions':
      return 'revoke sessions';
    case 'secret-rotate':
      return 'rotate a secret';
    case 'password-change':
      return 'change your password';
    case 'mfa-disable':
      return 'change two-factor authentication';
    case 'org-delete':
      return 'delete the organisation';
    case 'member-role-change':
      return 'change a member’s role';
    case 'destructive':
      return 'perform a destructive action';
    default:
      return 'continue';
  }
}

function initialMode(methods: string[]): Mode {
  const canWebAuthn = methods.includes('webauthn') && isWebAuthnSupported();
  const canEmail = methods.includes('email');
  const canCode = methods.includes('totp') || methods.includes('backup_code');
  if (canWebAuthn) return 'webauthn';
  if (canEmail && canCode) return 'choose';
  if (canEmail) return 'email';
  if (canCode) return 'code';
  // The server offered a passkey but this browser cannot use it. Show the
  // device-unlock surface (with an explanation) rather than a code field that
  // has no valid method behind it.
  return 'webauthn';
}

export function StepUpModal({ details, onVerified, onCancel }: StepUpModalProps) {
  const navigate = useNavigate();
  const { verify, isVerifying } = useStepUp();
  const methods = details.methods ?? [];
  const canEmail = methods.includes('email');
  const canCode = methods.includes('totp') || methods.includes('backup_code');
  const canEnroll = methods.includes('mfa_enroll');

  const [mode, setMode] = useState<Mode>(() => initialMode(methods));
  const [code, setCode] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [passkeyBusy, setPasskeyBusy] = useState(false);
  const autoAttempted = useRef<string | null>(null);

  useEffect(() => {
    setMode(initialMode(methods));
    setCode('');
    setError(null);
    // A new challenge is a new ceremony; allow one fresh automatic prompt.
    autoAttempted.current = null;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [details.challenge_id]);

  const attemptPasskey = useCallback(async () => {
    if (!details.challenge_id) return;
    if (!isWebAuthnSupported()) {
      setError('This browser cannot use a passkey. Use a code instead.');
      if (canEmail) setMode('email');
      else if (canCode) setMode('code');
      return;
    }
    setPasskeyBusy(true);
    setError(null);
    try {
      await stepUpWithPasskey(details.challenge_id);
      onVerified();
    } catch (err) {
      // Cancelling the platform prompt is a normal choice, not an error.
      if (!isPasskeyCancelled(err)) setError(describeError(err));
      if (canEmail) setMode('email');
      else if (canCode) setMode('code');
    } finally {
      setPasskeyBusy(false);
    }
  }, [details.challenge_id, onVerified, canEmail, canCode]);

  // Android browsers open the device lock straight away so a fingerprint tap
  // completes the step-up without a typed code.
  useEffect(() => {
    if (mode !== 'webauthn' || !details.challenge_id) return;
    if (autoAttempted.current === details.challenge_id) return;
    autoAttempted.current = details.challenge_id;
    void attemptPasskey();
  }, [mode, details.challenge_id, attemptPasskey]);

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!details.challenge_id || code.trim() === '') return;
    setError(null);
    try {
      await verify({ data: { challenge_id: details.challenge_id, code: code.trim() } });
      onVerified();
    } catch (err) {
      setError(describeError(err));
    }
  };

  const intro =
    mode === 'webauthn'
      ? `Use your fingerprint, face or screen lock to confirm it’s you and ${actionLabel(details.action)}.`
      : mode === 'choose'
        ? `Choose how to confirm it’s you to ${actionLabel(details.action)}.`
        : mode === 'email'
          ? `We sent a 6-digit code to your account email to ${actionLabel(details.action)}.`
          : `Enter your authenticator code or one of your backup codes to ${actionLabel(details.action)}.`;

  return (
    <Modal title="Confirm it’s you" isOpen onDismiss={onCancel}>
      <form onSubmit={submit} style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
        <p style={{ margin: 0 }}>{intro}</p>

        {mode === 'webauthn' ? (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            <Button
              type="button"
              variant="primary"
              loading={passkeyBusy}
              onClick={() => void attemptPasskey()}
            >
              Use device unlock
            </Button>
            <span style={{ color: 'var(--vyzorix-color-text-secondary, #6b7280)', fontSize: 13 }}>
              Tap the prompt, then use your fingerprint, face or screen lock.
            </span>
            {canEmail || canCode ? (
              <Button type="button" variant="secondary" fill="text" onClick={() => setMode('choose')}>
                Use another method
              </Button>
            ) : null}
          </div>
        ) : null}

        {mode === 'choose' ? (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            <Button type="button" variant="primary" onClick={() => setMode('email')}>
              Email me a code
            </Button>
            <Button type="button" variant="secondary" onClick={() => setMode('code')}>
              Use authenticator app
            </Button>
          </div>
        ) : null}

        {mode === 'email' || mode === 'code' ? (
          <>
            <Field
              label={mode === 'email' ? 'Email code' : 'Authenticator or backup code'}
              description={
                mode === 'email'
                  ? 'Enter the 6-digit code we emailed you. It expires in 10 minutes.'
                  : 'Enter the 6-digit code from your authenticator app, or a backup code.'
              }
            >
              <Input
                value={code}
                onChange={(event) => setCode(event.target.value)}
                autoFocus
                autoComplete="one-time-code"
                inputMode="numeric"
              />
            </Field>

            {canEmail && canCode ? (
              <Button
                type="button"
                variant="secondary"
                fill="text"
                onClick={() => setMode(mode === 'email' ? 'code' : 'email')}
              >
                {mode === 'email' ? 'Use authenticator app instead' : 'Use the emailed code instead'}
              </Button>
            ) : null}
          </>
        ) : null}

        {error ? (
          <p role="alert" style={{ margin: 0, color: 'var(--vyzorix-color-error, #e5484d)' }}>
            {error}
          </p>
        ) : null}

        {canEnroll ? (
          <Button
            type="button"
            variant="secondary"
            fill="text"
            onClick={() => {
              onCancel();
              void navigate({ to: '/app/profile/security/mfa/setup' as never });
            }}
          >
            Set up two-factor authentication instead
          </Button>
        ) : null}

        <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
          <Button type="button" variant="secondary" onClick={onCancel}>
            Cancel
          </Button>
          {mode === 'email' || mode === 'code' ? (
            <Button type="submit" variant="primary" loading={isVerifying} disabled={code.trim() === ''}>
              Confirm
            </Button>
          ) : null}
        </div>
      </form>
    </Modal>
  );
}
