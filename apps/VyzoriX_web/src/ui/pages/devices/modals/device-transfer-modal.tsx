import { useMemo, useState } from 'react';
import { Button, Combobox, Field, Modal, type ComboboxOption } from '@vyzorix/ui';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import { useOrganizations } from '@/hooks/organization';
import { useTransferDevice } from '@/hooks/device';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';

export interface DeviceTransferModalProps {
  imei: string;
  isOpen: boolean;
  onClose: () => void;
  onTransferred: () => void;
}

export function DeviceTransferModal({
  imei,
  isOpen,
  onClose,
  onTransferred,
}: DeviceTransferModalProps) {
  const currentOrgId = useCurrentOrganizationId();
  const organizations = useOrganizations();
  const transfer = useTransferDevice();
  const [target, setTarget] = useState('');
  const [error, setError] = useState<string | null>(null);

  const options = useMemo<ComboboxOption[]>(
    () =>
      (organizations.data?.organizations ?? [])
        .filter((org) => org.id && org.id !== currentOrgId)
        .map((org) => ({ value: org.id as string, label: org.name ?? (org.id as string) })),
    [organizations.data, currentOrgId],
  );

  const submit = async () => {
    if (!currentOrgId || !target) return;
    setError(null);
    try {
      await transfer.mutateAsync({
        id: currentOrgId,
        imei,
        data: { target_organization_id: target },
      });
      notifySuccess('Device transferred', imei);
      onTransferred();
      onClose();
    } catch (err) {
      const message = describeError(err);
      setError(message);
      notifyError('Could not transfer the device', message);
    }
  };

  return (
    <Modal title="Transfer device" isOpen={isOpen} onDismiss={onClose}>
      <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
        <p style={{ margin: 0 }}>
          Move <strong>{imei}</strong> to another organisation. Its history stays with it.
        </p>
        <Field label="Target organisation">
          <Combobox
            options={options}
            value={target}
            onChange={(value) => setTarget(value ?? '')}
            aria-label="Target organisation"
          />
        </Field>
        {options.length === 0 ? (
          <p style={{ margin: 0, color: 'var(--vyzorix-color-text-secondary, #6b7280)' }}>
            You are not a member of another organisation.
          </p>
        ) : null}
        {error ? <p role="alert" style={{ margin: 0, color: 'var(--vyzorix-color-error, #e5484d)' }}>{error}</p> : null}
        <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
          <Button variant="secondary" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="primary"
            loading={transfer.isPending}
            disabled={!target}
            onClick={() => void submit()}
          >
            Transfer
          </Button>
        </div>
      </div>
    </Modal>
  );
}
