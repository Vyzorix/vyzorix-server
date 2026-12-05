import { createFileRoute } from '@tanstack/react-router';
import { LandingPage } from '@/ui/pages/landing/landing-page';

// Swap SITE_URL for the production domain when it is live. Keeping it in one
// constant makes the canonical, Open Graph and JSON-LD URLs change together.
const SITE_URL = 'https://vyzorix.com';
const TITLE = 'Vyzorix — turn an old Android phone into your own server';
const DESCRIPTION =
  'Vyzorix turns one to five Android phones you already own into a personal Linux server estate: enrol a device, run signed commands, stream telemetry and alerts, share access with permissions, and deploy apps through an ARM64 build pipeline. Self-hosted, not production infrastructure.';

export const Route = createFileRoute('/')({
  head: () => ({
    meta: [
      { title: TITLE },
      { name: 'description', content: DESCRIPTION },
      { property: 'og:type', content: 'website' },
      { property: 'og:site_name', content: 'Vyzorix' },
      { property: 'og:title', content: TITLE },
      { property: 'og:description', content: DESCRIPTION },
      { property: 'og:url', content: `${SITE_URL}/` },
      { property: 'og:image', content: `${SITE_URL}/brand/og-image.png` },
      { name: 'twitter:card', content: 'summary_large_image' },
      { name: 'twitter:title', content: TITLE },
      { name: 'twitter:description', content: DESCRIPTION },
      { name: 'twitter:image', content: `${SITE_URL}/brand/og-image.png` },
      {
        'script:ld+json': {
          '@context': 'https://schema.org',
          '@type': 'SoftwareApplication',
          name: 'Vyzorix',
          applicationCategory: 'BusinessApplication',
          operatingSystem: 'Android, Linux, Web',
          description: DESCRIPTION,
          url: `${SITE_URL}/`,
          license: 'https://www.gnu.org/licenses/gpl-3.0.html',
          offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' },
          publisher: { '@type': 'Organization', name: 'Vyzorix', url: 'https://github.com/vyzorix' },
        },
      },
    ],
    links: [{ rel: 'canonical', href: `${SITE_URL}/` }],
  }),
  component: LandingPage,
});
