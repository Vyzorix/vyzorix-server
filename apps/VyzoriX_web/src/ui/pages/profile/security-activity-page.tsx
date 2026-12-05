import { useNavigate } from '@tanstack/react-router';
import { Button } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { SecurityActivitySection } from './security-activity-section';

export function SecurityActivityPage() {
  const navigate = useNavigate();

  return (
    <Page
      title="Security activity"
      subTitle="Logins, new devices, MFA changes, step-ups and session revocations"
      actions={
        <Button
          variant="secondary"
          size="sm"
          onClick={() =>
            void navigate({ to: '/app/profile', search: { tab: 'security' } as never })
          }
        >
          Back to security
        </Button>
      }
    >
      <SecurityActivitySection limit={50} showHeading={false} />
    </Page>
  );
}
