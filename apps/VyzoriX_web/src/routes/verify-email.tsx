import { Outlet, createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/verify-email')({
  head: () => ({
    meta: [
      { title: 'Verify your email · Vyzorix' },
      { name: 'description', content: 'Verify the email address for your Vyzorix account.' },
      { name: 'robots', content: 'noindex, nofollow' },
    ],
  }),
  component: () => <Outlet />,
});
