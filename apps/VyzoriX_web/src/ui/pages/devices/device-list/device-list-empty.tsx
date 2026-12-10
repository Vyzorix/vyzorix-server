import { css } from '@emotion/css';
import { Button, useStyles2 } from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared';
import { ArtSurface } from '@/ui/components/shared/surface-state';
import { DocHint } from '@/ui/components/shared/doc-hint';
import { StepsList, type StepItem } from '@/ui/components/shared/steps-list';
import { DOCS_ANDROID } from '@/lib/docs';

export interface DeviceListEmptyProps {
  filtered: boolean;
  onClearFilters: () => void;
}

const ENROL_STEPS: StepItem[] = [
  {
    title: 'Install the agent',
    detail: 'Download the Vyzorix agent APK and sideload it on the Android phone you want to enrol.',
    icon: 'download',
    to: '/app/updates',
  },
  {
    title: 'Open it once',
    detail: 'The foreground service starts and the phone asks to join your estate.',
    icon: 'smartphone',
  },
  {
    title: 'Approve the phone',
    detail: 'The request lands in the device inbox on the home page. Approving it adds the phone here.',
    icon: 'check-circle',
    to: '/app',
  },
];

export function DeviceListEmpty({ filtered, onClearFilters }: DeviceListEmptyProps) {
  const styles = useStyles2(getStyles);
  const capabilities = useCapabilities();

  if (filtered) {
    return (
      <ArtSurface
        topic="browse"
        title="No devices match these filters"
        detail="Adjust the search or filters to see more of the estate."
        actions={
          <Button variant="secondary" onClick={onClearFilters}>
            Clear filters
          </Button>
        }
      />
    );
  }

  const canEnrol = capabilities.can('devices.write', 'inbox:*');

  return (
    <div className={styles.wrap}>
      <ArtSurface
        topic="provisioning"
        title="No devices yet"
        detail={
          canEnrol
            ? 'Three steps and the phone is in the estate. Devices appear here once they are enrolled and approved.'
            : 'Devices appear here after they are enrolled. An administrator approves each new phone.'
        }
        size={180}
      />

      {canEnrol ? <StepsList steps={ENROL_STEPS} label="How to enrol a device" /> : null}

      <DocHint
        href={DOCS_ANDROID}
        label="Read the Android guide"
        newUser="New here? The agent runs a Linux container on an unrooted phone. Install the APK, open it once, then approve the phone from the device inbox."
        returning={[
          'Welcome back. Install the agent, then approve the phone from the inbox on the home page.',
          'Pick up where you left off: install the APK, open it once, approve the request.',
        ]}
        familiar="The Android guide covers the agent, its container and the permissions it needs."
      />
    </div>
  );
}

const getStyles = () => ({
  wrap: css({ display: 'flex', flexDirection: 'column', gap: 12 }),
});
