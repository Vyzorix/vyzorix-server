import { createFileRoute } from '@tanstack/react-router';
import { ResetPasswordPage } from '@/ui/pages/auth/reset-password-page';

export const Route = createFileRoute('/reset-password')({
  head: () => ({
    meta: [
      { title: 'Choose a new password · Vyzorix' },
      { name: 'description', content: 'Set a new password for your Vyzorix account.' },
      { name: 'robots', content: 'noindex, nofollow' },
    ],
  }),
  component: ResetPasswordPage,
});
