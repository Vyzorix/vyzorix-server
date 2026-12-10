import { useState } from 'react';
import { css } from '@emotion/css';
import {
  Badge,
  Button,
  ConfirmModal,
  Icon,
  InfoBox,
  LoadingPlaceholder,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { BrandMark, type BrandName } from '@/ui/components/shared/brand-mark';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import {
  connectProviderUrl,
  useDisconnectProvider,
  useMeAuthentication,
  type MeAuthProvider,
} from '@/hooks/authentication';

export function ConnectedAccountsSection() {
  const styles = useStyles2(getStyles);
  const query = useMeAuthentication();
  const disconnect = useDisconnectProvider();
  const [pending, setPending] = useState<MeAuthProvider | null>(null);

  if (query.isLoading) {
    return (
      <section className={styles.card}>
        <SectionHeader />
        <LoadingPlaceholder text="Loading sign-in methods…" />
      </section>
    );
  }

  if (query.isError) {
    return (
      <section className={styles.card}>
        <SectionHeader />
        <ApiErrorSurface
          title="Could not load your sign-in methods"
          error={query.error}
          onRetry={() => void query.refetch()}
        />
      </section>
    );
  }

  const providers = query.data?.providers ?? [];
  const hasPassword = query.data?.has_password ?? false;
  const connectedCount = providers.filter((provider) => provider.connected).length;
  const canDisconnect = hasPassword || connectedCount > 1;

  const confirmDisconnect = () => {
    if (!pending) return;

    const target = pending;
    setPending(null);
    disconnect.mutate(target.id, {
      onSuccess: () => notifySuccess(`${target.label} disconnected`, 'It can no longer be used to sign in.'),
      onError: (error) => notifyError(`Could not disconnect ${target.label}`, describeError(error)),
    });
  };

  return (
    <section className={styles.card}>
      <SectionHeader />

      <ul className={styles.list}>
        {providers.map((provider) => {
          const unavailable = !provider.configured;

          return (
            <li key={provider.id} className={styles.row}>
              <BrandMark brand={provider.id as BrandName} size="xl" label={provider.label} />

              <div className={styles.rowText}>
                <span className={styles.rowTitle}>
                  <span className={styles.name}>{provider.label}</span>
                  {provider.connected ? (
                    <Badge color="success" text="Connected" />
                  ) : (
                    <Badge text="Not connected" />
                  )}
                  {unavailable ? <Badge color="warning" text="Not configured" /> : null}
                </span>
                <span className={styles.rowDetail}>
                  {provider.connected
                    ? `You can sign in with ${provider.label}.`
                    : unavailable
                      ? `This deployment has not configured ${provider.label} sign-in.`
                      : `Connect ${provider.label} to sign in without a password.`}
                </span>
              </div>

              <div className={styles.rowActions}>
                {provider.connected ? (
                  <Button
                    variant="secondary"
                    size="sm"
                    disabled={!canDisconnect}
                    title={
                      canDisconnect
                        ? undefined
                        : 'Set a password or connect another provider first, so you are not locked out.'
                    }
                    onClick={() => setPending(provider)}
                  >
                    Disconnect
                  </Button>
                ) : (
                  <Button
                    variant="primary"
                    size="sm"
                    disabled={unavailable}
                    onClick={() => window.location.assign(connectProviderUrl(provider.id))}
                  >
                    Connect
                  </Button>
                )}
              </div>
            </li>
          );
        })}
      </ul>

      {!canDisconnect ? (
        <InfoBox title="Keep one way in" icon="lock">
          This account has one sign-in method. Set a password or connect another provider before
          disconnecting it.
        </InfoBox>
      ) : null}

      <ConfirmModal
        isOpen={pending !== null}
        title={`Disconnect ${pending?.label ?? 'this provider'}?`}
        body={
          pending
            ? `You will no longer be able to sign in with ${pending.label}. You can reconnect it at any time.`
            : ''
        }
        confirmText="Confirm disconnect"
        destructive
        isConfirming={disconnect.isPending}
        onConfirm={confirmDisconnect}
        onDismiss={() => setPending(null)}
      />
    </section>
  );
}

function SectionHeader() {
  const styles = useStyles2(getStyles);

  return (
    <header className={styles.header}>
      <span className={styles.icon}>
        <Icon name="log-in" size="md" />
      </span>
      <div className={styles.headerText}>
        <h3 className={styles.title}>Sign-in providers</h3>
        <span className={styles.description}>
          Connect GitHub or Google as another way into this account. A provider is only linked
          when its verified email matches this account’s email.
        </span>
      </div>
    </header>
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
  header: css({ display: 'flex', gap: theme.spacing(1.5), alignItems: 'flex-start' }),
  headerText: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.5) }),
  icon: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    width: 36,
    height: 36,
    flexShrink: 0,
    borderRadius: theme.shape.radius.pill,
    background: theme.colors.primary.transparent,
    color: theme.colors.primary.main,
  }),
  title: css({
    margin: 0,
    fontSize: theme.typography.h6.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  description: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  list: css({ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column' }),
  row: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    padding: `${theme.spacing(1.25)} 0`,
    borderTop: `1px solid ${theme.colors.border.weak}`,
  }),
  rowText: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 0, flex: 1 }),
  rowTitle: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  name: css({
    color: theme.colors.text.primary,
    fontSize: theme.typography.base.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  rowDetail: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  rowActions: css({ display: 'flex', gap: theme.spacing(1), flexShrink: 0 }),
});
