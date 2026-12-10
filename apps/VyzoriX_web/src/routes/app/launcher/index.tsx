import { createFileRoute, redirect } from '@tanstack/react-router';

export const Route = createFileRoute('/app/launcher/')({
  beforeLoad: () => {
    throw redirect({ to: '/app/devices' });
  },
});
