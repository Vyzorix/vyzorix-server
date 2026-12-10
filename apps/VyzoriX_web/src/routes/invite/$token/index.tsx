import { createFileRoute } from '@tanstack/react-router';
import { InvitePage } from '@/ui/pages/invite/invite-page';

export const Route = createFileRoute('/invite/$token/')({
  component: InvitationRoute,
});

function InvitationRoute() {
  const { token } = Route.useParams();

  return <InvitePage token={token} />;
}
