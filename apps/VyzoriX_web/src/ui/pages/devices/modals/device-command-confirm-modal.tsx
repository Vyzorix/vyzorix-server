import { useState } from 'react';
import { ConfirmModal } from '@vyzorix/ui';
import type { CommandParams, PresetCommandType } from '@/hooks/commands/use-commands';
import { useConfirmCommand, useSendCommand } from '@/hooks/commands/use-commands';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';

export interface DeviceCommandConfirmModalProps {
  imei: string;
  command: PresetCommandType;
  params?: CommandParams;
  isOpen: boolean;
  onClose: () => void;
}

export function DeviceCommandConfirmModal({ imei, command, params, isOpen, onClose }: DeviceCommandConfirmModalProps) {
  const confirm = useConfirmCommand();
  const send = useSendCommand();
  const [error, setError] = useState<string | null>(null);
  const busy = confirm.isPending || send.isPending;

  const submit = async () => {
    setError(null);
    try {
      const confirmation = await confirm.mutateAsync({ imei, data: { command } });
      await send.mutateAsync({
        imei,
        commandType: command,
        params,
        confirmationToken: confirmation.confirmation_token,
      });
      notifySuccess('Command sent', command.replace(/_/g, ' '));
      onClose();
    } catch (err) {
      const message = describeError(err);
      setError(message);
      notifyError('Could not send the command', message);
    }
  };

  return (
    <ConfirmModal
      isOpen={isOpen}
      title="Send this command?"
      body={
        <div>
          <p style={{ margin: 0 }}>
            <strong>{command}</strong> will run on device <strong>{imei}</strong>.
          </p>
          <p style={{ margin: '8px 0 0' }}>
            The device must be online. If the command needs extra confirmation, it is requested automatically.
          </p>
          {error ? <p role="alert" style={{ margin: '8px 0 0', color: 'var(--vyzorix-color-error, #e5484d)' }}>{error}</p> : null}
        </div>
      }
      confirmText="Send command"
      isConfirming={busy}
      onConfirm={() => void submit()}
      onDismiss={onClose}
    />
  );
}
