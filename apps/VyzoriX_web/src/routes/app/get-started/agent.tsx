import { createFileRoute } from '@tanstack/react-router';
import { Page } from '@/ui/components/layout';
import { AgentInstallPage } from '@/ui/pages/onboarding/agent-install-page';

export const Route = createFileRoute('/app/get-started/agent')({
  head: () => ({
    meta: [
      { title: 'Install the agent · Vyzorix' },
      {
        name: 'description',
        content: 'Step by step: install the Vyzorix agent on an Android phone and pair it.',
      },
    ],
  }),
  component: () => (
    <Page title="Install the agent" subTitle="From an APK on a phone to a device in your estate">
      <AgentInstallPage />
    </Page>
  ),
});
