import { createFileRoute } from '@tanstack/react-router';
import { LandingPage } from '@/ui/pages/landing/landing-page';

const SITE_URL = 'https://api-vyzorix.de5.net';
const TITLE = 'Vyzorix — turn an old Android phone into your own server';
const DESCRIPTION =
  'Vyzorix turns one to one hundred Android phones you already own into a private Linux server estate — up to 500 devices per organisation for a farm: enrol a device, run signed commands, stream telemetry and alerts, share access with permissions, and deploy apps through an ARM64 build pipeline. Private by default, not production infrastructure.';

export const Route = createFileRoute('/')({
  head: () => ({
    meta: [
      { title: TITLE },
      { name: 'description', content: DESCRIPTION },
      { name: 'google-site-verification', content: 'uCLCHWYyP2yk7ARlb7cq4oMT4gvUBjJK5hfBBs8c58M' },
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
          offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' },
          publisher: {
            '@type': 'Organization',
            name: 'Vyzorix',
            url: SITE_URL,
            logo: `${SITE_URL}/brand/icon-512.png`,
          },
        },
      },
    ],
    links: [{ rel: 'canonical', href: `${SITE_URL}/` }],
  }),
  component: LandingPage,
});
