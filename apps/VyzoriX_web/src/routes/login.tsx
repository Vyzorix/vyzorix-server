import { createFileRoute } from '@tanstack/react-router';
import { LoginPage } from '@/ui/pages/login/login-page';

export const Route = createFileRoute('/login')({
  head: () => ({
    meta: [
      { title: 'Sign in · Vyzorix' },
      { name: 'description', content: 'Sign in to the Vyzorix device estate console.' },
      { name: 'robots', content: 'noindex, nofollow' },
    ],
  }),
  component: LoginPage,
});
