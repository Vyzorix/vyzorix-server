import { createFileRoute } from '@tanstack/react-router';
import { LegalIndexPage } from '@/ui/pages/legal/legal-site';

export const Route = createFileRoute('/legal/')({
  head: () => ({
    meta: [
      { title: 'Legal and Security · Vyzorix' },
      {
        name: 'description',
        content: 'The terms, privacy and security documents published for this Vyzorix deployment.',
      },
    ],
  }),
  component: LegalIndexPage,
});
