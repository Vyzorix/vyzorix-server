import { createFileRoute } from '@tanstack/react-router';
import { EmptyState } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { DeviceSurfaceAction } from '@/ui/components/shared/permission-action';

function TerminalRoute() {
  return (
    <Page title="Terminal" subTitle="A shell on a device">
      <DeviceSurfaceAction
        surface="terminal"
        level="write"
        fallback={<EmptyState message="Your role does not include terminal access." icon="terminal" />}
      >
        <EmptyState message="Terminal is being built." icon="terminal" />
      </DeviceSurfaceAction>
    </Page>
  );
}

export const Route = createFileRoute('/app/terminal/')({
  component: TerminalRoute,
});
