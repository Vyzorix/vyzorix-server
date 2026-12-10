import { createFileRoute } from '@tanstack/react-router';
import { OrgOverviewPage } from '@/ui/pages/home/org-overview-page';

export const Route = createFileRoute('/app/overview')({
  head: () => ({
    meta: [{ title: 'Overview · Vyzorix' }],
  }),
  component: OrgOverviewPage,
});
