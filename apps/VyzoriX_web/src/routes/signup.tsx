import { createFileRoute } from '@tanstack/react-router';
import { SignUpPage } from '@/ui/pages/auth/signup-page';

export const Route = createFileRoute('/signup')({
  head: () => ({
    meta: [
      { title: 'Create your account · Vyzorix' },
      { name: 'description', content: 'Create a Vyzorix account for your device estate.' },
      { name: 'robots', content: 'noindex, nofollow' },
    ],
  }),
  component: SignUpPage,
});
