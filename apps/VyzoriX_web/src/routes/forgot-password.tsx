import { createFileRoute } from '@tanstack/react-router';
import { ForgotPasswordPage } from '@/ui/pages/auth/forgot-password-page';

export const Route = createFileRoute('/forgot-password')({
  head: () => ({
    meta: [
      { title: 'Reset your password · Vyzorix' },
      { name: 'description', content: 'Request a secure password reset link for Vyzorix.' },
      { name: 'robots', content: 'noindex, nofollow' },
    ],
  }),
  component: ForgotPasswordPage,
});
