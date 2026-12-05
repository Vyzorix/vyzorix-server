import { createFileRoute } from '@tanstack/react-router';
import { MfaRequiredPage } from '@/ui/pages/organizations/mfa-required-page';

export const Route = createFileRoute('/app/organizations/mfa-required')({
  component: MfaRequiredPage,
});
