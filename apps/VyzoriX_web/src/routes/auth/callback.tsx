import { createFileRoute } from '@tanstack/react-router';
import { AuthCallbackPage } from '@/ui/pages/auth/auth-callback-page';

export const Route = createFileRoute('/auth/callback')({
  head: () => ({
    meta: [
      { title: 'Signing in · Vyzorix' },
      { name: 'robots', content: 'noindex, nofollow' },
    ],
  }),
  component: AuthCallbackPage,
});
