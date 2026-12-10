import { Outlet, createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/legal')({
  head: () => ({
    meta: [
      { title: 'Legal and Security · Vyzorix' },
      {
        name: 'description',
        content: 'Terms, privacy, cookie and security documents for Vyzorix.',
      },
    ],
  }),
  component: () => <Outlet />,
});
