import { createFileRoute } from '@tanstack/react-router';
import { MfaDisablePage } from '@/ui/pages/profile/mfa/mfa-disable-page';

export const Route = createFileRoute('/app/profile/security/mfa/disable')({
  component: MfaDisablePage,
});
