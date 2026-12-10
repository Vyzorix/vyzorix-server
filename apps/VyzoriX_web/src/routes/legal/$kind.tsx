import { createFileRoute } from '@tanstack/react-router';
import { LegalDocumentPage } from '@/ui/pages/legal/legal-site';

function titleFor(kind: string): string {
  const label = kind.replace(/-/g, ' ');

  return label.charAt(0).toUpperCase() + label.slice(1);
}

export const Route = createFileRoute('/legal/$kind')({
  head: ({ params }) => ({
    meta: [
      { title: `${titleFor(params.kind)} · Vyzorix` },
      { name: 'description', content: 'A legal document published for this Vyzorix deployment.' },
    ],
  }),
  component: LegalDocumentRoute,
});

function LegalDocumentRoute() {
  const { kind } = Route.useParams();

  return <LegalDocumentPage kind={kind} />;
}
