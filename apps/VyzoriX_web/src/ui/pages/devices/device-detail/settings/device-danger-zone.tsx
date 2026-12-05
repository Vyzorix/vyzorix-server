import { useState } from 'react';
import { css } from '@emotion/css';
import { Button, InfoBox, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { DeviceSurfaceAction, PermissionAction } from '@/ui/components/shared/permission-action';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { DeviceCard } from '../overview/device-card';
import { DeviceDeregisterModal } from '../../modals/device-deregister-modal';
import { DeviceDisconnectModal } from '../../modals/device-disconnect-modal';
import { DeviceTransferModal } from '../../modals/device-transfer-modal';

export interface DeviceDangerZoneProps {
  imei: string;
  onDeregistered: () => void;
  connected: boolean;
}

export function DeviceDangerZone({ imei, onDeregistered, connected }: DeviceDangerZoneProps) {
  const styles = useStyles2(getStyles);
  const capabilities = useCapabilities();
  const canDelete = capabilities.canSurface('settings', 'delete');
  const [disconnectOpen, setDisconnectOpen] = useState(false);
  const [transferOpen, setTransferOpen] = useState(false);
  const [deregisterOpen, setDeregisterOpen] = useState(false);

  return (
    <DeviceCard title="Danger zone">
      {!capabilities.isLoading && !canDelete ? (
        <InfoBox title="Restricted">
          Deregistering a device needs the delete permission, which your role does not
          include. Disconnect and transfer follow the same rule.
        </InfoBox>
      ) : null}
      <div className={styles.row}>
        <div>
          <span className={styles.label}>{connected ? 'Disconnect' : 'Disconnected'}</span>
          <span className={styles.description}>
            {connected
              ? 'Close the live connection. The device can reconnect.'
              : 'The device is not connected right now.'}
          </span>
        </div>
        <PermissionAction action="devices.write" scope="devices:*">
          <Button
            variant="secondary"
            size="sm"
            disabled={!connected}
            onClick={() => setDisconnectOpen(true)}
          >
            {connected ? 'Disconnect' : 'Disconnected'}
          </Button>
        </PermissionAction>
      </div>
      <div className={styles.row}>
        <div>
          <span className={styles.label}>Transfer</span>
          <span className={styles.description}>Move the device to another organisation.</span>
        </div>
        <PermissionAction action="devices.assignment.write" scope="devices:*">
          <Button variant="secondary" size="sm" onClick={() => setTransferOpen(true)}>
            Transfer
          </Button>
        </PermissionAction>
      </div>
      <div className={styles.row}>
        <div>
          <span className={styles.label}>Deregister</span>
          <span className={styles.description}>Remove the device from this organisation.</span>
        </div>
        <DeviceSurfaceAction surface="settings" level="delete">
          <Button variant="destructive" size="sm" onClick={() => setDeregisterOpen(true)}>
            Deregister
          </Button>
        </DeviceSurfaceAction>
      </div>

      <DeviceDisconnectModal
        imei={imei}
        isOpen={disconnectOpen}
        onClose={() => setDisconnectOpen(false)}
      />
      <DeviceTransferModal
        imei={imei}
        isOpen={transferOpen}
        onClose={() => setTransferOpen(false)}
        onTransferred={() => undefined}
      />
      <DeviceDeregisterModal
        imei={imei}
        isOpen={deregisterOpen}
        onClose={() => setDeregisterOpen(false)}
        onDeregistered={onDeregistered}
      />
    </DeviceCard>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  row: css({
    display: 'flex',
    justifyContent: 'space-between',
    alignItems: 'center',
    gap: theme.spacing(1),
    paddingTop: theme.spacing(1),
    borderTop: `1px solid ${theme.colors.border.weak}`,
    '&:first-of-type': { borderTop: 'none', paddingTop: 0 },
  }),
  label: css({ display: 'block', color: theme.colors.text.primary, fontSize: theme.typography.sm.fontSize }),
  description: css({ display: 'block', color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
