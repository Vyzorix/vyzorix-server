import { createFileRoute } from '@tanstack/react-router';
import { VerifyEmailWaitingPage } from '@/ui/pages/auth/verify-email-waiting-page';

export const Route = createFileRoute('/verify-email/waiting')({
  head: () => ({
    meta: [
      { title: 'Check your inbox · Vyzorix' },
      { name: 'description', content: 'Open the verification link sent to your email.' },
      { name: 'robots', content: 'noindex, nofollow' },
    ],
  }),
  component: VerifyEmailWaitingPage,
});
