import { createFileRoute } from '@tanstack/react-router';
import { GetStartedPage } from '@/ui/pages/auth/get-started-page';

export const Route = createFileRoute('/get-started')({
  head: () => ({
    meta: [
      { title: 'Get started · Vyzorix' },
      { name: 'description', content: 'Create a Vyzorix account or sign in to your device estate.' },
      { name: 'robots', content: 'noindex, nofollow' },
    ],
  }),
  component: GetStartedPage,
});
