import { createFileRoute } from '@tanstack/react-router';
import { Page } from '@/ui/components/layout';
import { PagerDutyChannelPage } from '@/ui/pages/profile/pagerduty-channel-page';

function PagerDutyChannelRoute() {
  return (
    <Page title="PagerDuty notifications" subTitle="Link an account and pick the service incidents go to">
      <PagerDutyChannelPage />
    </Page>
  );
}

export const Route = createFileRoute('/app/profile/notifications/pagerduty')({
  component: PagerDutyChannelRoute,
});
