import { useState } from 'react';
import { ConfirmModal, Switch } from '@vyzorix/ui';
import { useDeregisterDevice } from '@/hooks/device';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';

export interface DeviceDeregisterModalProps {
  imei: string;
  isOpen: boolean;
  onClose: () => void;
  onDeregistered: () => void;
}

export function DeviceDeregisterModal({
  imei,
  isOpen,
  onClose,
  onDeregistered,
}: DeviceDeregisterModalProps) {
  const remove = useDeregisterDevice();
  const [hard, setHard] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async () => {
    setError(null);
    try {
      await remove.mutateAsync({ imei, params: { hard } });
      notifySuccess(hard ? 'Device deleted' : 'Device deregistered', imei);
      onDeregistered();
      onClose();
    } catch (err) {
      const message = describeError(err);
      setError(message);
      notifyError('Could not remove the device', message);
    }
  };

  return (
    <ConfirmModal
      isOpen={isOpen}
      title="Deregister this device?"
      destructive
      body={
        <div>
          <p style={{ margin: 0 }}>
            The device stops reporting and leaves this organisation. The record is retained for 30 days.
          </p>
          <label style={{ display: 'flex', alignItems: 'center', gap: 8, marginTop: 12 }}>
            <Switch checked={hard} onChange={(event) => setHard(event.target.checked)} />
            Delete permanently instead of retaining the record
          </label>
          {error ? <p role="alert" style={{ margin: '8px 0 0', color: 'var(--vyzorix-color-error, #e5484d)' }}>{error}</p> : null}
        </div>
      }
      confirmText={hard ? 'Delete permanently' : 'Deregister'}
      isConfirming={remove.isPending}
      onConfirm={() => void submit()}
      onDismiss={onClose}
    />
  );
}
