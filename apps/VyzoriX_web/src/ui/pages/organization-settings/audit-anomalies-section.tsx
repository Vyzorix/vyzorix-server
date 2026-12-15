import { useState } from 'react';
import { css } from '@emotion/css';
import { Button, LoadingPlaceholder, Modal, Tag, Text, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import {
  useAcknowledgeAnomaly,
  useAnomalyFindings,
  useAnomalyPolicy,
  useAnomalyScan,
  type AnomalyFinding,
} from '@/hooks/organization/use-anomalies';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';

const LABELS: Record<string, string> = {
  export_spike: 'Bulk export burst',
  access_spike: 'Unusual data access',
  repeated_unmask: 'Repeated unmask attempts',
  impossible_travel: 'Impossible travel',
};

function formatWhen(value: number | undefined): string {
  if (!value) return '—';

  return new Date(value).toLocaleString();
}

export function AuditAnomaliesSection() {
  const styles = useStyles2(getStyles);
  const scan = useAnomalyScan();
  const policy = useAnomalyPolicy();
  const ack = useAcknowledgeAnomaly();
  const [includeAcknowledged, setIncludeAcknowledged] = useState(false);
  // The scan returns what is firing now. A finding that was marked expected and
  // has since stopped firing is only in the store, so "show expected" reads the
  // persisted list instead of the scan result.
  const persisted = useAnomalyFindings(includeAcknowledged);
  const rows = includeAcknowledged ? persisted.findings : scan.findings;
  const isBusy = includeAcknowledged ? persisted.isLoading : scan.isScanning;
  const [target, setTarget] = useState<AnomalyFinding | null>(null);
  const [note, setNote] = useState('');

  const runScan = (showExpected = includeAcknowledged) =>
    void scan.scan({ windowHours: policy.windowHours, includeAcknowledged: showExpected });

  const toggleExpected = (next: boolean) => {
    setIncludeAcknowledged(next);
    if (scan.hasScanned) runScan(next);
  };

  const acknowledge = async () => {
    if (!target?.id) return;
    try {
      await ack.acknowledge(target.id, note);
      setTarget(null);
      setNote('');
      notifySuccess('Marked as expected', 'The finding stays in the store and stops notifying.');
      runScan();
    } catch (error) {
      notifyError('Could not mark the finding', describeError(error));
    }
  };

  const reopen = async (finding: AnomalyFinding) => {
    if (!finding.id) return;
    try {
      await ack.reopen(finding.id);
      notifySuccess('Finding re-opened', 'It is reported and listed again.');
      runScan();
    } catch (error) {
      notifyError('Could not re-open the finding', describeError(error));
    }
  };

  return (
    <section className={styles.panel}>
      <h3 className={styles.panelTitle}>Anomalies</h3>
      <Text variant="sm" color="secondary">
        Scans for export bursts, unusual member-data access, repeated unmask attempts and rapid
        sign-ins from different networks. The scan is advisory; it never blocks anything. A finding
        marked as expected is hidden and stops notifying until it is re-opened.
      </Text>
      <div className={styles.actions}>
        <label className={styles.threshold}>
          <span>Window (hours)</span>
          <input
            type="number"
            min={1}
            max={720}
            value={policy.windowHours}
            disabled={policy.isSaving}
            aria-label="Anomaly scan window in hours"
            onChange={(event) =>
              void policy.save('anomaly_window_hours', Number(event.target.value) || 24)
            }
          />
        </label>
        <label className={styles.threshold}>
          <span>Exports</span>
          <input
            type="number"
            min={1}
            value={policy.exportThreshold}
            disabled={policy.isSaving}
            aria-label="Export burst threshold"
            onChange={(event) =>
              void policy.save('anomaly_export_threshold', Number(event.target.value) || 1)
            }
          />
        </label>
        <label className={styles.threshold}>
          <span>Data views</span>
          <input
            type="number"
            min={1}
            value={policy.accessThreshold}
            disabled={policy.isSaving}
            aria-label="Member-data access threshold"
            onChange={(event) =>
              void policy.save('anomaly_access_threshold', Number(event.target.value) || 1)
            }
          />
        </label>
        <label className={styles.threshold}>
          <span>Unmasks</span>
          <input
            type="number"
            min={1}
            value={policy.unmaskThreshold}
            disabled={policy.isSaving}
            aria-label="Repeated unmask threshold"
            onChange={(event) =>
              void policy.save('anomaly_unmask_threshold', Number(event.target.value) || 1)
            }
          />
        </label>
        <label className={styles.threshold}>
          <span>Network gap (min)</span>
          <input
            type="number"
            min={1}
            value={policy.loginGapMinutes}
            disabled={policy.isSaving}
            aria-label="Network-switch gap minutes"
            onChange={(event) =>
              void policy.save('anomaly_login_gap_minutes', Number(event.target.value) || 1)
            }
          />
        </label>
        <label className={styles.checkbox}>
          <input
            type="checkbox"
            checked={includeAcknowledged}
            onChange={(event) => toggleExpected(event.target.checked)}
          />
          <span>Show expected</span>
        </label>
        <Button variant="secondary" onClick={() => runScan()} loading={scan.isScanning}>
          Scan now
        </Button>
        {scan.error ? (
          <Text variant="sm" color="error">
            {describeError(scan.error)}
          </Text>
        ) : null}
        {ack.error ? (
          <Text variant="sm" color="error">
            {describeError(ack.error)}
          </Text>
        ) : null}
      </div>

      {isBusy ? (
        <LoadingPlaceholder text={includeAcknowledged ? 'Reading findings…' : 'Scanning…'} />
      ) : includeAcknowledged ? (
        rows.length === 0 ? (
          <Text variant="sm" color="secondary">
            No findings are stored yet.
          </Text>
        ) : (
          <div className={styles.rows}>
            {rows.map((finding, index) => {
              const expected = Boolean(finding.acknowledged_at);

              return (
                <FindingRow
                  key={finding.id ?? `${finding.type}-${finding.actor_user_id}-${index}`}
                  finding={finding}
                  expected={expected}
                  busy={ack.isSaving}
                  onAcknowledge={() => {
                    setTarget(finding);
                    setNote('');
                  }}
                  onReopen={() => void reopen(finding)}
                />
              );
            })}
          </div>
        )
      ) : !scan.hasScanned ? (
        <Text variant="sm" color="secondary">
          No scan has run yet.
        </Text>
      ) : rows.length === 0 ? (
        <Text variant="sm" color="secondary">
          Nothing stood out in the window.
        </Text>
      ) : (
        <div className={styles.rows}>
          {rows.map((finding, index) => {
            const expected = Boolean(finding.acknowledged_at);

            return (
              <FindingRow
                key={finding.id ?? `${finding.type}-${finding.actor_user_id}-${index}`}
                finding={finding}
                expected={expected}
                busy={ack.isSaving}
                onAcknowledge={() => {
                  setTarget(finding);
                  setNote('');
                }}
                onReopen={() => void reopen(finding)}
              />
            );
          })}
        </div>
      )}

      <Modal
        title="Mark this finding as expected"
        isOpen={target !== null}
        onDismiss={() => setTarget(null)}
        width={520}
      >
        <div className={styles.stack}>
          <Text variant="sm" color="secondary">
            The finding stays in the store and stops notifying. Use it for a known-good burst such
            as a migration; re-open it when the activity is no longer expected.
          </Text>
          <input
            className={styles.note}
            value={note}
            placeholder="Why it is expected (optional)"
            aria-label="Acknowledgement note"
            onChange={(event) => setNote(event.target.value)}
          />
          <div className={styles.actions}>
            <Button variant="secondary" onClick={() => setTarget(null)}>
              Cancel
            </Button>
            <Button variant="primary" loading={ack.isSaving} onClick={() => void acknowledge()}>
              Mark as expected
            </Button>
          </div>
        </div>
      </Modal>
    </section>
  );
}

function FindingRow({
  finding,
  expected,
  busy,
  onAcknowledge,
  onReopen,
}: {
  finding: AnomalyFinding;
  expected: boolean;
  busy: boolean;
  onAcknowledge: () => void;
  onReopen: () => void;
}) {
  const styles = useStyles2(getStyles);

  return (
    <div className={styles.row}>
      <div className={styles.info}>
        <Text weight="medium">{LABELS[finding.type ?? ''] ?? finding.type}</Text>
        <Text variant="sm" color="secondary">
          {finding.detail}
          {finding.actor_user_id ? ` · actor ${finding.actor_user_id}` : ''}
          {finding.resource_id ? ` · device ${finding.resource_id}` : ''}
        </Text>
        <Text variant="sm" color="secondary">
          {formatWhen(finding.first_at)} → {formatWhen(finding.last_at)}
        </Text>
        {expected ? (
          <Text variant="sm" color="secondary">
            Expected by {finding.acknowledged_by || '—'} · {formatWhen(finding.acknowledged_at)}
            {finding.acknowledged_note ? ` · ${finding.acknowledged_note}` : ''}
          </Text>
        ) : null}
      </div>
      <Tag
        name={expected ? 'expected' : (finding.severity ?? 'warning')}
        colorIndex={expected ? 3 : finding.severity === 'critical' ? 5 : 1}
      />
      {expected ? (
        <Button variant="secondary" size="sm" disabled={busy} onClick={onReopen}>
          Re-open
        </Button>
      ) : (
        <Button
          variant="secondary"
          size="sm"
          disabled={busy || !finding.id}
          onClick={onAcknowledge}
        >
          Mark as expected
        </Button>
      )}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  panel: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1.5),
    padding: theme.spacing(2.5),
    background: theme.colors.background.primary,
    borderRadius: theme.shape.radius.lg,
  }),
  panelTitle: css({ margin: 0, fontSize: theme.typography.h6.fontSize, fontWeight: theme.typography.fontWeightMedium }),
  actions: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1.5), flexWrap: 'wrap' }),
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
  rows: css({ display: 'flex', flexDirection: 'column' }),
  row: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    padding: theme.spacing(1.5, 0),
    borderTop: `1px solid ${theme.colors.border.weak}`,
    flexWrap: 'wrap',
  }),
  info: css({ display: 'flex', flexDirection: 'column', gap: 2, flex: 1, minWidth: 240 }),
  threshold: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(0.75),
    fontSize: theme.typography.sm.fontSize,
    '& input': { width: 72 },
  }),
  checkbox: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(0.75),
    fontSize: theme.typography.sm.fontSize,
  }),
  note: css({
    width: '100%',
    padding: theme.spacing(1),
    borderRadius: theme.shape.radius.md,
    border: `1px solid ${theme.colors.border.medium}`,
    background: theme.colors.background.primary,
    color: theme.colors.text.primary,
    fontSize: theme.typography.sm.fontSize,
  }),
});
