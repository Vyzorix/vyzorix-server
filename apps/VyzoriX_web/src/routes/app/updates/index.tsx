import { createFileRoute } from '@tanstack/react-router';
import { UpdatesPage } from '@/ui/pages/updates/updates-page';

function UpdatesRoute() {
  return <UpdatesPage />;
}

export const Route = createFileRoute('/app/updates/')({
  component: UpdatesRoute,
});
