import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import { Button, useStyles2 } from '@vyzorix/ui';
import { ArtSurface } from '@/ui/components/shared/surface-state';
import { DocHint } from '@/ui/components/shared/doc-hint';
import { StepsList, type StepItem } from '@/ui/components/shared/steps-list';
import { DOCS_ANDROID } from '@/lib/docs';

const STEPS: StepItem[] = [
  {
    title: 'Get the agent build',
    detail: 'Download the signed APK from Updates. It is the same build for every phone.',
    icon: 'download',
    to: '/app/updates',
  },
  {
    title: 'Install it and unblock the restricted setting',
    detail: 'Android warns about sideloaded apps and blocks the accessibility service until you allow restricted settings for Vyzorix.',
    icon: 'shield-alert',
    to: '/app/get-started/agent',
  },
  {
    title: 'Enter the pairing code',
    detail: 'Start the agent, then type the code it posts into Device notifications. The phone joins your estate.',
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
        detail="Devices, terminal, apps and updates appear once a phone joins. Three steps, and Android's sideload warnings are expected along the way."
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
        newUser="New here? The agent runs a Debian container on an unrooted phone. The guide covers the APK, the permissions Android asks for, and how the pairing code works."
        returning={[
          'Welcome back. Install the agent, then approve the phone from the device inbox.',
          'Pick up where you left off: install the APK, unblock accessibility, enter the code.',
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
