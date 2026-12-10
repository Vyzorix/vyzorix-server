import { useNavigate } from '@tanstack/react-router';
import { Button } from '@vyzorix/ui';
import { useAuthStore } from '@/stores';
import { StatusSurface } from '@/ui/components/shared/surface-state';

export interface MfaRequiredSurfaceProps {

  scope?: 'organisation' | 'instance';
}

export function MfaRequiredSurface({ scope = 'organisation' }: MfaRequiredSurfaceProps) {
  const navigate = useNavigate();
  const organizationId = useAuthStore((s) => s.organizationId);
  const blockedOrg = useAuthStore((s) => s.mfaPolicyBlockedOrg);
  const organizationName = useAuthStore((s) => {
    const id = organizationId ?? blockedOrg;
    return s.user?.organizations?.find((org) => org.id === id)?.name;
  });

  const instance = scope === 'instance';
  const subject = organizationName ? `${organizationName} requires` : 'This organisation requires';

  return (
    <StatusSurface
      illustration="mfa"
      tone="warning"
      title="Two-factor authentication required"
      detail={
        <div>
          <p style={{ margin: 0 }}>
            {instance
              ? 'Deployment administration requires two-factor authentication. Your account is signed in, but instance settings stay closed until you enrol.'
              : `${subject} two-factor authentication before it opens. Your account is signed in, but the organisation is closed until you enrol.`}
          </p>
          <p style={{ margin: '8px 0 0' }}>
            {instance
              ? 'Set up an authenticator app, verify one code, then return. Nothing else in the deployment has changed.'
              : 'Set up an authenticator app, verify one code, then return. Nothing else in the organisation has changed.'}
          </p>
        </div>
      }
      actions={
        <>
          <Button
            variant="primary"
            size="sm"
            onClick={() => void navigate({ to: '/app/profile/security/mfa/setup' as never })}
          >
            Set up two-factor authentication
          </Button>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => void navigate({ to: '/app/profile', search: { tab: 'security' } as never })}
          >
            Account security
          </Button>
          {instance ? null : (
            <Button variant="secondary" fill="text" size="sm" onClick={() => void navigate({ to: '/app' as never })}>
              Back to home
            </Button>
          )}
        </>
      }
    />
  );
}
