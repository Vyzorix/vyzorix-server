import { css } from '@emotion/css';
import {
  Button,
  Card,
  LoadingPlaceholder,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useMemo } from 'react';
import { useAlertRules, useAlertSummary, useOrgAlertHistory } from '@/hooks/alerts';
import { useContactPoints } from '@/hooks/notifications/use-contact-points';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { PermissionAction } from '@/ui/components/shared/permission-action';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { AlertHistoryTimeline } from '../components/alert-history-timeline';
import { AlertStateBadge } from '../components/alert-state-badge';
import { AlertSeverityBadge } from '../components/alert-severity-badge';
import { AlertSummaryCards, type AlertSummary } from '../components/alert-summary-cards';
import { formatAlertValue } from '../format';

export interface AlertsOverviewProps {
  onCreate: () => void;
  onOpenRule: (ruleId: string) => void;
  onOpenContactPoints: () => void;
}

interface FiringRow {
  ruleId: string;
  ruleName: string;
  severity?: string;
  labels: Record<string, string>;
  value?: number;
  evaluatedAt?: number;
}

export function AlertsOverview({ onCreate, onOpenRule, onOpenContactPoints }: AlertsOverviewProps) {
  const styles = useStyles2(getStyles);
  const rules = useAlertRules();
  const summaryQuery = useAlertSummary();
  const history = useOrgAlertHistory({ limit: 6 });
  const contactPoints = useContactPoints();

  const derivedSummary = useMemo<AlertSummary>(() => {
    const all = rules.data?.rules ?? [];
    let firing = 0;
    let pending = 0;
    let noData = 0;
    let error = 0;
    for (const rule of all) {
      for (const instance of rule.instances ?? []) {
        switch (instance.state) {
          case 'firing':
            firing += 1;
            break;
          case 'pending':
            pending += 1;
            break;
          case 'no_data':
            noData += 1;
            break;
          case 'error':
            error += 1;
            break;
          default:
            break;
        }
      }
    }
    return {
      firing,
      pending,
      noData,
      error,
      enabled: all.filter((rule) => rule.enabled).length,
      disabled: all.filter((rule) => !rule.enabled).length,
    };
  }, [rules.data?.rules]);

  const summary: AlertSummary = summaryQuery.data
    ? {
        firing: summaryQuery.data.firing ?? 0,
        pending: summaryQuery.data.pending ?? 0,
        noData: summaryQuery.data.no_data ?? 0,
        error: summaryQuery.data.error ?? 0,
        enabled: summaryQuery.data.rules_enabled ?? 0,
        disabled: summaryQuery.data.rules_disabled ?? 0,
      }
    : derivedSummary;

  const firing = useMemo<FiringRow[]>(() => {
    const rows: FiringRow[] = [];
    for (const rule of rules.data?.rules ?? []) {
      for (const instance of rule.instances ?? []) {
        if (instance.state !== 'firing') continue;
        rows.push({
          ruleId: rule.id ?? '',
          ruleName: rule.name || rule.id || 'Rule',
          severity: rule.severity,
          labels: instance.labels ?? {},
          value: instance.value,
          evaluatedAt: instance.evaluated_at,
        });
      }
    }
    return rows;
  }, [rules.data?.rules]);

  if (rules.isLoading) return <LoadingPlaceholder text="Loading alerts…" />;

  if (rules.isError) {
    return (
      <ApiErrorSurface
        title="Could not load alerts"
        error={rules.error}
        onRetry={() => void rules.refetch()}
      />
    );
  }

  const allRules = rules.data?.rules ?? [];
  const contactPointCount = contactPoints.data?.contact_points?.length;
  const latestDelivery = (contactPoints.data?.contact_points ?? []).reduce<
    { status: string; at: number; error: string } | undefined
  >((latest, point) => {
    if (!point.last_delivery_at) return latest;
    if (!latest || point.last_delivery_at > latest.at) {
      return {
        status: point.last_delivery_status ?? '',
        at: point.last_delivery_at,
        error: point.last_delivery_error ?? '',
      };
    }
    return latest;
  }, undefined);

  return (
    <div className={styles.stack}>
      <AlertSummaryCards summary={summary} />

      {allRules.length === 0 ? (
        <EmptySurface
          illustration="activity"
          title="No alert rules yet."
          detail="Create a rule to watch offline devices, offline percentage or command failure rate."
          actions={
            <PermissionAction action="alerts.write">
              <Button variant="primary" size="sm" onClick={onCreate}>
                Create the first rule
              </Button>
            </PermissionAction>
          }
        />
      ) : (
        <div className={styles.grid}>
          <Card heading="Firing now">
            {firing.length === 0 ? (
              <span className={styles.muted}>Nothing is firing right now.</span>
            ) : (
              <ul className={styles.list}>
                {firing.map((row) => (
                  <li key={`${row.ruleId}-${Object.values(row.labels).join('|')}`}>
                    <button
                      type="button"
                      className={styles.row}
                      onClick={() => row.ruleId && onOpenRule(row.ruleId)}
                    >
                      <span className={styles.ruleName}>{row.ruleName}</span>
                      <AlertSeverityBadge severity={row.severity} />
                      <span className={styles.labels}>
                        {Object.entries(row.labels).length > 0
                          ? Object.entries(row.labels)
                              .map(([key, value]) => `${key}=${value}`)
                              .join(' · ')
                          : 'estate'}
                      </span>
                      <span className={styles.value}>{formatAlertValue(row.value)}</span>
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </Card>

          <Card heading="Recent transitions">
            {history.isLoading ? (
              <LoadingPlaceholder text="Loading transitions…" />
            ) : (
              <AlertHistoryTimeline events={history.data?.events ?? []} />
            )}
          </Card>

          <Card heading="Contact points">
            <div className={styles.contact}>
              <span className={styles.contactCount}>
                {contactPointCount === undefined ? '—' : contactPointCount}
              </span>
              <span className={styles.muted}>configured destinations</span>
              <span className={styles.muted}>
                {latestDelivery
                  ? `Last test: ${latestDelivery.status || 'unknown'} · ${formatDateTime(latestDelivery.at)}${latestDelivery.error ? ` · ${latestDelivery.error}` : ''}`
                  : 'No tests yet'}
              </span>
              <Button variant="secondary" size="sm" onClick={onOpenContactPoints}>
                Manage contact points
              </Button>
            </div>
          </Card>

          <Card heading="Rules">
            <div className={styles.ruleSummary}>
              <AlertStateBadge state="firing" />
              <span>{summary.firing} firing instances</span>
              <Button variant="secondary" size="sm" onClick={() => onOpenRule(allRules[0]?.id ?? '')}>
                Open rules
              </Button>
            </div>
          </Card>
        </div>
      )}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(320px, 1fr))',
    gap: theme.spacing(2),
    alignItems: 'start',
  }),
  list: css({ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column' }),
  row: css({
    display: 'grid',
    gridTemplateColumns: '1fr auto auto',
    alignItems: 'center',
    gap: theme.spacing(1),
    width: '100%',
    padding: `${theme.spacing(1)} 0`,
    border: 'none',
    borderTop: `1px solid ${theme.colors.border.weak}`,
    background: 'transparent',
    color: theme.colors.text.primary,
    fontFamily: 'inherit',
    textAlign: 'left',
    cursor: 'pointer',
    '&:first-of-type': { borderTop: 'none' },
    '&:hover': { color: theme.colors.text.link },
  }),
  ruleName: css({ fontWeight: theme.typography.fontWeightMedium }),
  labels: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  value: css({ color: theme.colors.text.primary, fontSize: theme.typography.sm.fontSize }),
  contact: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  contactCount: css({
    fontSize: theme.typography.xl.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  ruleSummary: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
