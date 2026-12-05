import { css } from '@emotion/css';
import { Button, Combobox, LoadingPlaceholder, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useMemo, useState } from 'react';
import { exportAlertHistory, useAlertRules, useOrgAlertHistory } from '@/hooks/alerts';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { AlertHistoryTimeline } from '../components/alert-history-timeline';
import { ALERT_STATE_OPTIONS } from '../format';

const PAGE_SIZE = 50;

function toMillis(value: string): number | undefined {
  if (!value) return undefined;
  const millis = new Date(value).getTime();
  return Number.isFinite(millis) ? millis : undefined;
}

export function AlertHistory() {
  const styles = useStyles2(getStyles);
  const [ruleId, setRuleId] = useState('all');
  const [fromState, setFromState] = useState('all');
  const [toState, setToState] = useState('all');
  const [start, setStart] = useState('');
  const [end, setEnd] = useState('');
  const [offset, setOffset] = useState(0);
  const [exporting, setExporting] = useState(false);
  const rules = useAlertRules();
  const history = useOrgAlertHistory({
    ruleId: ruleId === 'all' ? undefined : ruleId,
    fromState: fromState === 'all' ? undefined : fromState,
    toState: toState === 'all' ? undefined : toState,
    start: toMillis(start),
    end: toMillis(end),
    limit: PAGE_SIZE,
    offset,
  });

  const options = useMemo(
    () => [
      { value: 'all', label: 'All rules' },
      ...(rules.data?.rules ?? []).map((rule) => ({
        value: rule.id ?? '',
        label: rule.name || rule.id || 'Rule',
      })),
    ],
    [rules.data?.rules],
  );

  const reset = <T,>(setter: (value: T) => void, value: T) => {
    setter(value);
    setOffset(0);
  };

  if (history.isLoading) return <LoadingPlaceholder text="Loading alert history…" />;

  if (history.isError) {
    return (
      <ApiErrorSurface
        title="Could not load alert history"
        error={history.error}
        onRetry={() => void history.refetch()}
      />
    );
  }

  const events = history.data?.events ?? [];
  const total = history.data?.total ?? events.length;
  const hasMore = history.data?.has_more ?? false;

  const handleExport = async () => {
    setExporting(true);
    try {
      const csv = await exportAlertHistory({
        ruleId: ruleId === 'all' ? undefined : ruleId,
        format: 'csv',
        limit: 200,
      });
      const blob = new Blob([csv], { type: 'text/csv;charset=utf-8' });
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = 'alert-history.csv';
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      URL.revokeObjectURL(url);
      notifySuccess('History exported');
    } catch (err) {
      notifyError('Could not export history', describeError(err));
    } finally {
      setExporting(false);
    }
  };

  return (
    <div className={styles.stack}>
      <div className={styles.toolbar}>
        <Combobox
          options={options}
          value={ruleId}
          onChange={(next) => reset(setRuleId, next ?? 'all')}
          aria-label="Rule"
        />
        <Combobox
          options={ALERT_STATE_OPTIONS}
          value={fromState}
          onChange={(next) => reset(setFromState, next ?? 'all')}
          aria-label="From state"
        />
        <Combobox
          options={ALERT_STATE_OPTIONS}
          value={toState}
          onChange={(next) => reset(setToState, next ?? 'all')}
          aria-label="To state"
        />
        <input
          className={styles.date}
          type="datetime-local"
          value={start}
          aria-label="Start time"
          onChange={(event) => reset(setStart, event.target.value)}
        />
        <input
          className={styles.date}
          type="datetime-local"
          value={end}
          aria-label="End time"
          onChange={(event) => reset(setEnd, event.target.value)}
        />
        <Button variant="secondary" size="sm" loading={exporting} onClick={() => void handleExport()}>
          Export CSV
        </Button>
      </div>

      {events.length === 0 ? (
        <EmptySurface
          illustration="activity"
          title="No transitions yet."
          detail="Transitions appear here when a rule moves between inactive, pending, firing, no_data or error."
        />
      ) : (
        <div className={styles.panel}>
          <AlertHistoryTimeline events={events} />
        </div>
      )}

      <div className={styles.pager}>
        <span className={styles.count}>
          {total === 0 ? '0' : `${offset + 1}–${offset + events.length}`} of {total}
        </span>
        <Button
          variant="secondary"
          size="sm"
          disabled={offset === 0}
          onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}
        >
          Previous
        </Button>
        <Button
          variant="secondary"
          size="sm"
          disabled={!hasMore}
          onClick={() => setOffset(offset + PAGE_SIZE)}
        >
          Next
        </Button>
      </div>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  toolbar: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  date: css({
    padding: `${theme.spacing(0.75)} ${theme.spacing(1)}`,
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.medium}`,
    background: theme.colors.background.primary,
    color: theme.colors.text.primary,
    fontFamily: 'inherit',
    fontSize: theme.typography.sm.fontSize,
  }),
  count: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  panel: css({
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.primary,
    padding: theme.spacing(2),
  }),
  pager: css({ display: 'flex', alignItems: 'center', justifyContent: 'flex-end', gap: theme.spacing(1) }),
});
