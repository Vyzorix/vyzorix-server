import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { TerminalPage } from '@/ui/pages/terminal/terminal-page';

interface GuideSearch {
  device?: string;
  imei?: string;
}

function GuideRoute() {
  const search = Route.useSearch();
  const navigate = useNavigate();
  const device = search.device ?? search.imei ?? null;

  return (
    <TerminalPage
      tab="guide"
      device={device}
      onTabChange={(tab) =>
        void navigate({ to: '/app/terminal', search: { tab } as never, replace: true })
      }
      onDeviceChange={(next) =>
        void navigate({
          to: '/app/terminal/guides',
          search: { device: next ?? undefined } as never,
          replace: true,
        })
      }
    />
  );
}

export const Route = createFileRoute('/app/terminal/guides')({
  validateSearch: (search: Record<string, unknown>): GuideSearch => ({
    device: typeof search.device === 'string' ? search.device : undefined,
    imei: typeof search.imei === 'string' ? search.imei : undefined,
  }),
  component: GuideRoute,
});
