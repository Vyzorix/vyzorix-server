import { createFileRoute } from '@tanstack/react-router';
import { FacebookMarketingPage } from '@/ui/pages/marketing/facebook-page';

export const Route = createFileRoute('/app/marketing/meta/facebook')({
  component: FacebookMarketingPage,
});
