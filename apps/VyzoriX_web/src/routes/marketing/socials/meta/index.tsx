import { createFileRoute } from '@tanstack/react-router';
import { SocialsMetaPage } from '@/ui/pages/socials/social-site';

export const Route = createFileRoute('/marketing/socials/meta/')({
  head: () => ({
    meta: [
      { title: 'Meta integration · Vyzorix Socials' },
      {
        name: 'description',
        content: 'The Meta Facebook Pages APIs Vyzorix supports, and the scopes it asks for.',
      },
    ],
  }),
  component: SocialsMetaPage,
});
