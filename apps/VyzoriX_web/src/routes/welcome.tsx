import { createFileRoute } from '@tanstack/react-router';
import { WelcomePage } from '@/ui/pages/welcome/welcome-page';

export const Route = createFileRoute('/welcome')({
  head: () => ({
    meta: [
      { title: 'Welcome · Vyzorix' },
      { name: 'robots', content: 'noindex, nofollow' },
    ],
  }),
  component: WelcomePage,
});
