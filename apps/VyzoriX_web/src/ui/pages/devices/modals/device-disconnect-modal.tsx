import { useState } from 'react';
import { ConfirmModal } from '@vyzorix/ui';
import { useDisconnectDevice } from '@/hooks/device';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';

export interface DeviceDisconnectModalProps {
  imei: string;
  isOpen: boolean;
  onClose: () => void;
}

export function DeviceDisconnectModal({ imei, isOpen, onClose }: DeviceDisconnectModalProps) {
  const disconnect = useDisconnectDevice();
  const [error, setError] = useState<string | null>(null);

  const submit = async () => {
    setError(null);
    try {
      await disconnect.mutateAsync({ imei });
      notifySuccess('Device disconnected', imei);
      onClose();
    } catch (err) {
      const message = describeError(err);
      setError(message);
      notifyError('Could not disconnect the device', message);
    }
  };

  return (
    <ConfirmModal
      isOpen={isOpen}
      title="Disconnect this device?"
      destructive
      body={
        <div>
          <p style={{ margin: 0 }}>
            The live connection is closed. The device can reconnect on its own; no data is deleted.
          </p>
          {error ? <p role="alert" style={{ margin: '8px 0 0', color: 'var(--vyzorix-color-error, #e5484d)' }}>{error}</p> : null}
        </div>
      }
      confirmText="Disconnect"
      isConfirming={disconnect.isPending}
      onConfirm={() => void submit()}
      onDismiss={onClose}
    />
  );
}
