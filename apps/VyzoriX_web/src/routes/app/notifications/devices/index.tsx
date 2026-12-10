import { createFileRoute, Link } from '@tanstack/react-router';
import { Icon } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { DeviceNotificationsPage } from '@/ui/pages/notifications/device-notifications-page';

function DeviceNotificationsRoute() {
  return (
    <Page
      title="Device notifications"
      subTitle="Devices asking to join, coming online or going offline, and failed commands"
      actions={
        <Link to="/app/notifications" className="vyz-back-link">
          <Icon name="arrow-left" size="lg" />
          Notification history
        </Link>
      }
    >
      <DeviceNotificationsPage />
    </Page>
  );
}

export const Route = createFileRoute('/app/notifications/devices/')({
  component: DeviceNotificationsRoute,
});
