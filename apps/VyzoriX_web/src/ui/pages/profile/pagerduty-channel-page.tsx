import { css } from '@emotion/css';
import { Button, Combobox, useStyles2, type ComboboxOption, type VyzorixTheme } from '@vyzorix/ui';
import { useEffect } from 'react';
import {
  useDisconnectProvider,
  usePagerDutyServices,
  useProviderConnections,
  useSelectPagerDutyService,
} from '@/hooks/notifications/use-provider-connections';
import type { PagerDutyService } from '@/hooks/notifications/use-provider-connections';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';

// PagerDuty accounts are linked with OAuth, not a routing key: the consent
// screen picks the account and the member then chooses the service incidents
// are created on.
export const PAGERDUTY_AUTHORIZE_URL = '/api/v1/notifications/providers/pagerduty/oauth/authorize';

export function PagerDutyChannelPage() {
  const styles = useStyles2(getStyles);
  const query = useProviderConnections();
  const disconnect = useDisconnectProvider();
  const selectService = useSelectPagerDutyService();

  const connection = (query.data?.connections ?? []).find((item) => item.provider === 'pagerduty');
  const connected = Boolean(connection);
  const servicesQuery = usePagerDutyServices(connected);
  const services = ((servicesQuery.data?.services ?? []) as PagerDutyService[]).filter(
    (service) => service.id && service.name,
  );
  const options: ComboboxOption[] = services.map((service) => ({
    value: service.id as string,
    label: service.name as string,
  }));

  // The OAuth callback returns here with ?pagerduty=connected (or =error).
  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const result = params.get('pagerduty');
    if (!result) return;
    if (result === 'connected') {
      notifySuccess('PagerDuty account linked', 'Choose the service that should receive alerts.');
      void query.refetch();
    } else {
      notifyError('Could not link PagerDuty', 'PagerDuty did not authorize the account.');
    }
    params.delete('pagerduty');
    const qs = params.toString();
    window.history.replaceState({}, '', `${window.location.pathname}${qs ? `?${qs}` : ''}`);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const onConnect = () => {
    window.location.assign(PAGERDUTY_AUTHORIZE_URL);
  };

  const onChooseService = (serviceId: string | null) => {
    if (!serviceId) return;
    selectService.mutate(
      { provider: 'pagerduty', data: { service_id: serviceId } },
      {
        onSuccess: () => {
          notifySuccess('PagerDuty service saved');
          void query.refetch();
        },
        onError: (error) => notifyError('Could not save the service', describeError(error)),
      },
    );
  };

  const onDisconnect = () => {
    disconnect.mutate(
      { provider: 'pagerduty' },
      {
        onSuccess: () => {
          notifySuccess('PagerDuty disconnected');
          void query.refetch();
        },
        onError: (error) => notifyError('Could not disconnect PagerDuty', describeError(error)),
      },
    );
  };

  if (query.isLoading) {
    return <div className={styles.loading}>Loading…</div>;
  }

  return (
    <div className={styles.page}>
      <section className={styles.group}>
        <h3 className={styles.groupTitle}>PagerDuty</h3>
        <div className={styles.groupBody}>
          {connected && connection ? (
            <>
              <div className={styles.row}>
                <div className={styles.rowText}>
                  <span className={styles.rowLabel}>Account</span>
                  <span className={styles.rowDescription}>
                    {connection.account_name || connection.label || connection.user_email}
                  </span>
                </div>
                <span className={styles.status} data-connected="true">
                  Connected
                </span>
              </div>

              <div className={styles.field}>
                <span className={styles.rowLabel}>Incidents go to</span>
                <Combobox
                  options={options}
                  value={connection.service_id ?? null}
                  onChange={onChooseService}
                  searchable
                  disabled={servicesQuery.isLoading}
                  placeholder={
                    servicesQuery.isLoading ? 'Loading services…' : 'Select a service'
                  }
                  aria-label="Service"
                />
                <span className={styles.hint}>
                  {connection.needs_service
                    ? 'Choose the service that should receive alerts before an admin can pick you as a recipient.'
                    : 'Vyzorix creates one incident per alert on this service and resolves it when the alert clears.'}
                </span>
              </div>

              <div className={styles.actions}>
                <Button variant="secondary" size="sm" onClick={onConnect}>
                  Reconnect account
                </Button>
                <Button
                  variant="secondary"
                  size="sm"
                  loading={disconnect.isPending}
                  onClick={onDisconnect}
                >
                  Disconnect
                </Button>
              </div>
            </>
          ) : (
            <div className={styles.row}>
              <div className={styles.rowText}>
                <span className={styles.rowLabel}>Connect PagerDuty</span>
                <span className={styles.rowDescription}>
                  Authorize your PagerDuty account, then choose the service that should receive alerts.
                  No routing key is stored.
                </span>
              </div>
              <Button variant="accent" size="sm" onClick={onConnect}>
                Connect PagerDuty
              </Button>
            </div>
          )}
        </div>
      </section>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  page: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(3) }),
  loading: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  group: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    padding: theme.spacing(2.5),
    background: theme.colors.background.primary,
    borderRadius: theme.shape.radius.lg,
  }),
  groupTitle: css({
    margin: 0,
    fontSize: theme.typography.h6.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  groupBody: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  row: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
    flexWrap: 'wrap',
  }),
  rowText: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 200 }),
  rowLabel: css({ color: theme.colors.text.primary, fontSize: theme.typography.base.fontSize }),
  rowDescription: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  field: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.5), maxWidth: 360 }),
  hint: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  actions: css({ display: 'flex', gap: theme.spacing(1) }),
  status: css({
    color: theme.colors.success.text,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
});
