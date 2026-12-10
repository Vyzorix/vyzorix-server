import { Outlet, createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/invite/$token')({
  head: () => ({
    meta: [
      { title: 'Invitation · Vyzorix' },
      { name: 'robots', content: 'noindex, nofollow' },
    ],
  }),
  component: () => <Outlet />,
});
