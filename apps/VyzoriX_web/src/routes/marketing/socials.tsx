import { Outlet, createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/marketing/socials')({
  head: () => ({
    meta: [
      { title: 'Vyzorix Socials · Vyzorix' },
      {
        name: 'description',
        content: 'Connect the social Pages you own and publish from the Vyzorix console.',
      },
    ],
  }),
  component: () => <Outlet />,
});
