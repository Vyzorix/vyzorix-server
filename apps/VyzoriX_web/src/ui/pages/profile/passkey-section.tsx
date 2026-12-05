import { useState } from 'react';
import { css } from '@emotion/css';
import {
  Button,
  ConfirmModal,
  EmptyState,
  Icon,
  LoadingPlaceholder,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import {
  isWebAuthnSupported,
  registerWebAuthnPasskey,
  useDeleteWebAuthnCredential,
  useWebAuthnCredentials,
  type WebAuthnCredential,
} from '@/hooks/security/use-webauthn';
import { describeUserAgent } from '@/lib/session/describe-user-agent';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { formatDateTime } from './profile-page';

export function PasskeySection() {
  const styles = useStyles2(getStyles);
  const credentials = useWebAuthnCredentials();
  const remove = useDeleteWebAuthnCredential();
  const [registering, setRegistering] = useState(false);
  const [pendingRemove, setPendingRemove] = useState<WebAuthnCredential | null>(null);

  // WebAuthn is a browser capability, not a server one: hide the section where
  // the platform authenticator does not exist.
  if (!isWebAuthnSupported()) return null;

  const rows = credentials.data?.credentials ?? [];

  const add = async () => {
    setRegistering(true);
    try {
      await registerWebAuthnPasskey(describeUserAgent(navigator.userAgent));
      await credentials.refetch();
      notifySuccess('Passkey added', 'Use your device unlock to confirm sensitive actions.');
    } catch (err) {
      notifyError('Could not add a passkey', describeError(err));
    } finally {
      setRegistering(false);
    }
  };

  const confirmRemove = () => {
    if (!pendingRemove) return;
    remove.mutate(
      { id: pendingRemove.id },
      {
        onSuccess: () => {
          notifySuccess('Passkey removed');
          setPendingRemove(null);
        },
        onError: (error) => {
          notifyError('Could not remove the passkey', describeError(error));
          setPendingRemove(null);
        },
      },
    );
  };

  return (
    <section className={styles.card}>
      <header className={styles.header}>
        <div className={styles.identity}>
          <span className={styles.icon}>
            <Icon name="key" size="md" />
          </span>
          <div className={styles.identityText}>
            <h3 className={styles.title}>Passkeys</h3>
            <span className={styles.description}>
              Use your fingerprint, face or screen lock to confirm sensitive actions.
            </span>
          </div>
        </div>
        <Button variant="secondary" size="sm" loading={registering} onClick={() => void add()}>
          Add a passkey
        </Button>
      </header>

      {credentials.isLoading ? <LoadingPlaceholder text="Reading your passkeys…" /> : null}

      {!credentials.isLoading && rows.length === 0 ? (
        <EmptyState
          icon="key"
          message="No passkey yet. Add one to confirm sensitive actions without typing a code."
        />
      ) : null}

      {rows.length > 0 ? (
        <ul className={styles.list}>
          {rows.map((credential) => (
            <li key={credential.id} className={styles.item}>
              <div className={styles.itemText}>
                <span className={styles.itemLabel}>{credential.label || 'This device'}</span>
                <span className={styles.itemMeta}>
                  Added {formatDateTime(credential.created_at)}
                  {credential.last_used_at
                    ? ` · Last used ${formatDateTime(credential.last_used_at)}`
                    : ' · Not used yet'}
                </span>
              </div>
              <Button
                variant="secondary"
                size="sm"
                loading={remove.isPending && pendingRemove?.id === credential.id}
                onClick={() => setPendingRemove(credential)}
              >
                Remove
              </Button>
            </li>
          ))}
        </ul>
      ) : null}

      <p className={styles.hint}>
        A passkey is only a convenience signal for extra confirmation. Your password and
        two-factor code still protect sign-in.
      </p>

      <ConfirmModal
        isOpen={pendingRemove !== null}
        title="Remove this passkey?"
        body={
          pendingRemove
            ? `“${pendingRemove.label || 'This device'}” will no longer be able to confirm sensitive actions.`
            : ''
        }
        confirmText="Remove"
        destructive
        isConfirming={remove.isPending}
        onConfirm={confirmRemove}
        onDismiss={() => setPendingRemove(null)}
      />
    </section>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  card: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    padding: theme.spacing(2.5),
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.lg,
  }),
  header: css({
    display: 'flex',
    alignItems: 'flex-start',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
    flexWrap: 'wrap',
  }),
  identity: css({ display: 'flex', gap: theme.spacing(1.5), alignItems: 'flex-start' }),
  icon: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    width: 36,
    height: 36,
    borderRadius: theme.shape.radius.pill,
    background: theme.colors.primary.transparent,
    color: theme.colors.primary.main,
  }),
  identityText: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.5) }),
  title: css({
    margin: 0,
    fontSize: theme.typography.h6.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  description: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  list: css({ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column' }),
  item: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
    padding: `${theme.spacing(1)} 0`,
    borderTop: `1px solid ${theme.colors.border.weak}`,
  }),
  itemText: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 0 }),
  itemLabel: css({ color: theme.colors.text.primary, fontSize: theme.typography.base.fontSize }),
  itemMeta: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  hint: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
