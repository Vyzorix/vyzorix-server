import { createFileRoute } from '@tanstack/react-router';
import { VerifyEmailPage } from '@/ui/pages/auth/verify-email-page';

export const Route = createFileRoute('/verify-email/')({
  component: VerifyEmailPage,
});
