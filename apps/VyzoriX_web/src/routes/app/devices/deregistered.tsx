import { createFileRoute } from '@tanstack/react-router';
import { DeregisteredDevicesPage } from '@/ui/pages/devices/deregistered-devices-page';

export const Route = createFileRoute('/app/devices/deregistered')({
  component: DeregisteredDevicesPage,
});
