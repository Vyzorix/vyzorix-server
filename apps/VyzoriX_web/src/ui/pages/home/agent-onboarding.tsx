import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import { Button, useStyles2 } from '@vyzorix/ui';
import { ArtSurface } from '@/ui/components/shared/surface-state';
import { DocHint } from '@/ui/components/shared/doc-hint';
import { StepsList, type StepItem } from '@/ui/components/shared/steps-list';
import { DOCS_ANDROID } from '@/lib/docs';

const STEPS: StepItem[] = [
  {
    title: 'Get the mini agent build',
    detail: 'Download the ~12 MB mini from Updates. It installs the full agent itself, so the first download stays small.',
    icon: 'download',
    to: '/app/updates',
  },
  {
    title: 'Install it, then tap Start',
    detail: 'Android warns about sideloaded apps; tap Install anyway. The agent posts a Start notification itself — accessibility is not needed to start.',
    icon: 'shield-alert',
    to: '/app/get-started/agent',
  },
  {
    title: 'Enable accessibility when the switch appears (optional)',
    detail: 'It hides the launcher icon and re-posts Start. Android may grey it out until you allow restricted settings for Vyzorix.',
    icon: 'shield-alert',
    to: '/app/get-started/agent',
  },
  {
    title: 'Enter the pairing code',
    detail: 'Type the code the agent posts into Device notifications. The phone joins your estate.',
    icon: 'key',
    to: '/app/notifications/devices',
  },
];

export function AgentOnboarding() {
  const styles = useStyles2(getStyles);

  return (
    <div className={styles.wrap}>
      <ArtSurface
        topic="provisioning"
        title="Your organisation is ready — enrol the first phone"
        detail="Devices, terminal, apps and updates appear once a phone joins. The first install is a small bootstrap; the full agent arrives as an update, and accessibility can wait."
        actions={
          <Link to="/app/get-started/agent" className={styles.link}>
            <Button variant="primary" icon="smartphone">
              Open the install guide
            </Button>
          </Link>
        }
      />

      <StepsList steps={STEPS} label="How to enrol the first phone" />

      <DocHint
        href={DOCS_ANDROID}
        label="Read the Android guide"
        newUser="New here? The agent runs a Debian container on an unrooted phone. The guide covers the mini agent, the permissions Android asks for, and how the pairing code works."
        returning={[
          'Welcome back. Install the mini agent, start it, then approve the phone from the device inbox.',
          'Pick up where you left off: install the mini agent, start it, enter the code.',
        ]}
        familiar="The Android guide covers the agent runtime and its permissions."
      />
    </div>
  );
}

const getStyles = () => ({
  wrap: css({ display: 'flex', flexDirection: 'column', gap: 12 }),
  link: css({ display: 'inline-flex', textDecoration: 'none' }),
});
