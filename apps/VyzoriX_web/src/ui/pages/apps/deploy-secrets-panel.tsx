import { useState } from 'react';
import { css } from '@emotion/css';
import { Button, Card, InfoBox, Input, LoadingPlaceholder, Text, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import {
  useDeployAppSecrets,
  useRemoveDeploySecret,
  useSetDeploySecret,
} from '@/hooks/deploy/use-deploy-secrets';
import { useDeploySecretApproval } from '@/hooks/deploy/use-deploy-secret-approval';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { DeploySecretApprovalDialog } from './deploy-secret-approval-dialog';

export interface DeploySecretsPanelProps {
  imei: string;
  name: string;
  canWrite: boolean;
}

function formatWhen(value: Date | null | undefined): string {
  if (!value) return '—';

  return value.toLocaleString();
}

/**
 * The deploy secret channel: names and generations only, never a value. When the
 * organisation's policy requires it, every call carries a second administrator's
 * approval; the picker supplies one instead of the caller building a query.
 */
export function DeploySecretsPanel({ imei, name, canWrite }: DeploySecretsPanelProps) {
  const styles = useStyles2(getStyles);
  const approval = useDeploySecretApproval(imei, canWrite);
  const ready = approval.status !== 'needed' || approval.approvalId !== null;
  const secrets = useDeployAppSecrets(imei, name, approval.approvalId, ready && approval.status !== 'checking');
  const setSecret = useSetDeploySecret(imei, name, approval.approvalId);
  const removeSecret = useRemoveDeploySecret(imei, name, approval.approvalId);
  const [key, setKey] = useState('');
  const [value, setValue] = useState('');

  const onSet = async () => {
    try {
      await setSecret.setSecret({ key: key.trim(), value });
      setKey('');
      setValue('');
      approval.clear();
      notifySuccess('Secret stored', 'The device fetches it on its next config apply.');
    } catch (error) {
      notifyError('Could not store the secret', describeError(error));
    }
  };

  const onRemove = async (secretKey: string) => {
    try {
      await removeSecret.removeSecret(secretKey);
      approval.clear();
      notifySuccess('Secret removed', 'The app no longer receives this key.');
    } catch (error) {
      notifyError('Could not remove the secret', describeError(error));
    }
  };

  return (
    <Card heading="Deploy secrets">
      <div className={styles.stack}>
        <InfoBox title="Encrypted to the device">
          A secret travels on its own channel and is encrypted to the device key. The server stores
          ciphertext only; this page never shows a value.
        </InfoBox>

        {approval.status === 'checking' ? <LoadingPlaceholder text="Checking approval policy…" /> : null}
        {approval.status === 'needed' && approval.approvalId === null ? (
          <Text variant="sm" color="secondary">
            A second administrator must approve this action before secrets can be read or changed.
          </Text>
        ) : null}

        {secrets.isLoading ? <LoadingPlaceholder text="Reading secret names…" /> : null}
        {secrets.isError && ready ? (
          <InfoBox title="Could not read the secrets">
            {describeError(secrets.error)}
          </InfoBox>
        ) : null}

        {secrets.data && secrets.data.secrets.length === 0 ? (
          <Text variant="sm" color="secondary">
            This app has no secrets yet.
          </Text>
        ) : null}

        {secrets.data && secrets.data.secrets.length > 0 ? (
          <div className={styles.rows}>
            {secrets.data.secrets.map((secret) => (
              <div key={secret.key} className={styles.row}>
                <div className={styles.info}>
                  <Text weight="medium">{secret.key}</Text>
                  <Text variant="sm" color="secondary">
                    generation {secret.generation} · updated {formatWhen(secret.updatedAt)}
                  </Text>
                </div>
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={!canWrite || !ready || removeSecret.isPending}
                  onClick={() => void onRemove(secret.key)}
                >
                  Remove
                </Button>
              </div>
            ))}
          </div>
        ) : null}

        <div className={styles.actions}>
          <Input
            value={key}
            onChange={(event) => setKey(event.target.value)}
            placeholder="KEY"
            aria-label="Secret key"
            disabled={!canWrite || !ready}
          />
          <Input
            value={value}
            onChange={(event) => setValue(event.target.value)}
            placeholder="value"
            aria-label="Secret value"
            disabled={!canWrite || !ready}
          />
          <Button
            variant="primary"
            size="sm"
            loading={setSecret.isPending}
            disabled={!canWrite || !ready || setSecret.isPending || key.trim() === '' || value === ''}
            onClick={() => void onSet()}
          >
            Store secret
          </Button>
        </div>
      </div>

      <DeploySecretApprovalDialog
        approval={approval}
        isOpen={approval.status === 'needed' && approval.approvalId === null}
      />
    </Card>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
  actions: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1.5), flexWrap: 'wrap' }),
  rows: css({ display: 'flex', flexDirection: 'column' }),
  row: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    padding: theme.spacing(1.5, 0),
    borderTop: `1px solid ${theme.colors.border.weak}`,
    flexWrap: 'wrap',
  }),
  info: css({ display: 'flex', flexDirection: 'column', gap: 2, flex: 1, minWidth: 200 }),
});
