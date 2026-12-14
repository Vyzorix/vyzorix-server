import { createFileRoute } from '@tanstack/react-router';
import { SocialsFacebookPage } from '@/ui/pages/socials/social-site';

export const Route = createFileRoute('/marketing/socials/meta/facebook')({
  head: () => ({
    meta: [
      { title: 'Facebook Pages · Vyzorix Socials' },
      {
        name: 'description',
        content: 'Connect a Facebook Page, publish posts and photos, and reply from the Vyzorix console.',
      },
    ],
  }),
  component: SocialsFacebookPage,
});
