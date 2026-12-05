import { css } from '@emotion/css';
import { Button, Field, InfoBox, Input, Modal, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useEffect, useState } from 'react';
import { useConnectProvider } from '@/hooks/notifications/use-provider-connections';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';

// PagerDuty links a whole account through OAuth and has its own page
// (PagerDutyChannelPage); this modal is the key-based Opsgenie connector.
const OPSGENIE_COPY = {
  label: 'Opsgenie API key',
  help: 'Create an API integration key in Opsgenie → Settings → Integrations. It is verified before it is stored.',
  placeholder: 'GenieKey',
};

export interface ProviderConnectModalProps {
  open: boolean;
  onClose: () => void;
  onConnected?: () => void;
}

export function ProviderConnectModal({ open, onClose, onConnected }: ProviderConnectModalProps) {
  const styles = useStyles2(getStyles);
  const connect = useConnectProvider();
  const [secret, setSecret] = useState('');
  const [label, setLabel] = useState('');
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setSecret('');
    setLabel('');
    setError(null);
  }, [open]);

  const submit = async () => {
    setError(null);
    if (!secret.trim()) {
      setError('A provider key is required.');
      return;
    }
    try {
      await connect.mutateAsync({
        provider: 'opsgenie',
        data: { secret: secret.trim(), label: label.trim() },
      });
      notifySuccess('Paging provider connected', OPSGENIE_COPY.label);
      onConnected?.();
      onClose();
    } catch (err) {
      const message = describeError(err);
      setError(message);
      notifyError('Could not connect the provider', message);
    }
  };

  return (
    <Modal title="Connect Opsgenie" isOpen={open} onDismiss={onClose} width={520}>
      <div className={styles.stack}>
        <InfoBox title="Why connect?">
          Members connect their own provider account. An admin can then choose this channel and pick the
          connected members who should receive an alert.
        </InfoBox>
        <Field label={OPSGENIE_COPY.label} required description={OPSGENIE_COPY.help}>
          <Input
            type="password"
            value={secret}
            placeholder={OPSGENIE_COPY.placeholder}
            onChange={(event) => setSecret(event.target.value)}
            autoComplete="new-password"
          />
        </Field>
        <Field label="Label" description="Optional. Shown to admins when selecting recipients.">
          <Input value={label} onChange={(event) => setLabel(event.target.value)} />
        </Field>
        {error ? <p className={styles.error}>{error}</p> : null}
        <div className={styles.actions}>
          <Button variant="secondary" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" size="sm" loading={connect.isPending} onClick={() => void submit()}>
            Connect
          </Button>
        </div>
      </div>
    </Modal>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  actions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1) }),
  error: css({ margin: 0, color: 'var(--vyzorix-color-error, #e5484d)', fontSize: theme.typography.sm.fontSize }),
});
