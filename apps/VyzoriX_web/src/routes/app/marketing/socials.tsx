import { createFileRoute } from '@tanstack/react-router';
import { SocialsPage } from '@/ui/pages/marketing/socials-page';

export const Route = createFileRoute('/app/marketing/socials')({
  head: () => ({
    meta: [
      { title: 'Socials · Vyzorix' },
      { name: 'description', content: 'Publish to the Meta Pages you own from the Vyzorix console.' },
    ],
  }),
  component: SocialsPage,
});
