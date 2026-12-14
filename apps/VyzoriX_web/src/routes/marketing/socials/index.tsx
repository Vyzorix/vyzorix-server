import { createFileRoute } from '@tanstack/react-router';
import { SocialsIndexPage } from '@/ui/pages/socials/social-site';

export const Route = createFileRoute('/marketing/socials/')({
  head: () => ({
    meta: [
      { title: 'Vyzorix Socials · Vyzorix' },
      { name: 'description', content: 'Publish to the Pages you own from the Vyzorix console.' },
    ],
  }),
  component: SocialsIndexPage,
});
