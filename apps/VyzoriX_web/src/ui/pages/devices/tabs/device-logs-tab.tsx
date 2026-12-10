import { useState } from 'react';
import { css } from '@emotion/css';
import { Button, Combobox, ConfirmModal, LoadingPlaceholder, Tag, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useClearDeviceLogs, useDeviceLogs, useFetchDeviceLogs } from '@/hooks/logs/use-logs';
import { downloadText, toCsv } from '@/lib/download';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';
import { DeviceSurfaceAction } from '@/ui/components/shared/permission-action';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { ArtSurface } from '@/ui/components/shared/surface-state';
import { DeviceCard } from '../device-detail/overview/device-card';

export interface DeviceLogsTabProps {
  imei: string;
}

const LEVEL_OPTIONS = [
  { value: 'all', label: 'All levels' },
  { value: 'debug', label: 'Debug' },
  { value: 'info', label: 'Info' },
  { value: 'warn', label: 'Warning' },
  { value: 'error', label: 'Error' },
];

const FORMAT_OPTIONS = [
  { value: 'json', label: 'JSON' },
  { value: 'csv', label: 'CSV' },
];

export function DeviceLogsTab({ imei }: DeviceLogsTabProps) {
  const styles = useStyles2(getStyles);
  const [level, setLevel] = useState('all');
  const [format, setFormat] = useState('json');
  const [clearOpen, setClearOpen] = useState(false);
  const clear = useClearDeviceLogs();
  const fetchLogs = useFetchDeviceLogs(imei);
  const [liveSource, setLiveSource] = useState<'container' | 'logcat' | null>(null);
  const [liveOutput, setLiveOutput] = useState<string | null>(null);
  const logs = useDeviceLogs(imei, {
    limit: 100,
    level: level === 'all' ? undefined : level,
  });
  const entries = logs.data?.logs ?? [];

  const runFetch = async (source: 'container' | 'logcat') => {
    setLiveSource(source);
    setLiveOutput(null);
    try {
      const result = await fetchLogs.mutateAsync({ source, lines: 200 });
      setLiveOutput(result.output ?? result.message ?? '(no output)');
    } catch (err) {
      setLiveOutput(`Could not fetch ${source} logs: ${describeError(err)}`);
    }
  };

  const exportLogs = () => {
    if (entries.length === 0) return;
    const stamp = new Date().toISOString().slice(0, 10);
    if (format === 'csv') {
      const rows: (string | number | undefined)[][] = [['timestamp', 'event_type', 'data']];
      for (const entry of entries) {
        rows.push([entry.timestamp.toISOString(), entry.eventType, JSON.stringify(entry.data ?? {})]);
      }
      downloadText(`device-logs-${imei}-${stamp}.csv`, toCsv(rows), 'text/csv');
      return;
    }
    downloadText(
      `device-logs-${imei}-${stamp}.json`,
      JSON.stringify(entries, null, 2),
      'application/json',
    );
  };

  return (
    <DeviceCard
      title="Device logs"
      actions={
        <div className={styles.toolbar}>
          <Combobox
            options={LEVEL_OPTIONS}
            value={level}
            onChange={(value) => setLevel(value ?? 'all')}
            aria-label="Log level"
          />
          <Combobox
            options={FORMAT_OPTIONS}
            value={format}
            onChange={(value) => setFormat(value ?? 'json')}
            aria-label="Export format"
          />
          <Button
            variant="secondary"
            size="sm"
            loading={fetchLogs.isPending && liveSource === 'container'}
            onClick={() => void runFetch('container')}
          >
            Container
          </Button>
          <Button
            variant="secondary"
            size="sm"
            loading={fetchLogs.isPending && liveSource === 'logcat'}
            onClick={() => void runFetch('logcat')}
          >
            Logcat
          </Button>
          <Button variant="secondary" size="sm" disabled={entries.length === 0} onClick={exportLogs}>
            Export
          </Button>
          <DeviceSurfaceAction surface="logs" level="delete">
            <Button variant="destructive" size="sm" onClick={() => setClearOpen(true)}>
              Clear logs
            </Button>
          </DeviceSurfaceAction>
        </div>
      }
    >
      {liveOutput !== null ? (
        <div className={styles.live}>
          <div className={styles.liveHead}>
            <Tag name={liveSource ?? 'logs'} />
            <span className={styles.muted}>
              {liveSource === 'container' ? 'Container stdout/stderr' : 'Device logcat'}
            </span>
          </div>
          <pre className={styles.liveOutput}>{liveOutput}</pre>
        </div>
      ) : null}
      {logs.isLoading ? <LoadingPlaceholder text="Loading logs…" /> : null}
      {logs.isError ? (
        <ApiErrorSurface
          title="Could not load device logs"
          error={logs.error}
          onRetry={() => void logs.refetch()}
        />
      ) : null}
      {!logs.isLoading && !logs.isError && entries.length === 0 && liveOutput === null ? (
        <ArtSurface
          topic="terminal-recording"
          title={level === 'all' ? 'No event entries yet' : 'No event entries match this filter'}
          detail={
            level === 'all'
              ? 'Stored device events appear here. Use Container or Logcat above for live output.'
              : 'Try a different log level.'
          }
        />
      ) : null}
      {entries.length > 0 ? (
        <ol className={styles.list}>
          {entries.map((entry) => (
            <li key={entry.id} className={styles.item}>
              <div className={styles.itemHead}>
                <Tag name={entry.eventType} />
                <span className={styles.time}>{entry.timestamp.toLocaleString()}</span>
              </div>
              <code className={styles.data}>{formatData(entry.data)}</code>
            </li>
          ))}
        </ol>
      ) : null}
      <ConfirmModal
        isOpen={clearOpen}
        title="Clear device logs?"
        destructive
        body={<p style={{ margin: 0 }}>Every stored log entry for this device will be removed.</p>}
        confirmText="Clear logs"
        isConfirming={clear.isPending}
        onConfirm={() => {
          void (async () => {
            try {
              await clear.mutateAsync({ imei });
              notifySuccess('Device logs cleared', imei);
              setClearOpen(false);
              void logs.refetch();
            } catch (err) {
              notifyError('Could not clear device logs', describeError(err));
            }
          })();
        }}
        onDismiss={() => setClearOpen(false)}
      />
    </DeviceCard>
  );
}

function formatData(data: Record<string, unknown> | undefined): string {
  if (!data) return '—';
  try {
    const text = JSON.stringify(data);
    return text.length > 240 ? `${text.slice(0, 240)}…` : text;
  } catch {
    return String(data);
  }
}

const getStyles = (theme: VyzorixTheme) => ({
  toolbar: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  list: css({ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column', gap: 8 }),
  item: css({ display: 'flex', flexDirection: 'column', gap: 4 }),
  itemHead: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  time: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  data: css({
    display: 'block',
    padding: theme.spacing(1),
    borderRadius: theme.shape.radius.sm,
    background: theme.colors.background.secondary,
    color: theme.colors.text.primary,
    fontSize: theme.typography.sm.fontSize,
    whiteSpace: 'pre-wrap',
    wordBreak: 'break-word',
  }),
  live: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 4,
    marginBottom: theme.spacing(1.5),
  }),
  liveHead: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  liveOutput: css({
    margin: 0,
    maxHeight: 360,
    overflow: 'auto',
    padding: theme.spacing(1),
    borderRadius: theme.shape.radius.sm,
    background: theme.colors.background.secondary,
    color: theme.colors.text.primary,
    fontFamily: theme.typography.fontFamilyMonospace,
    fontSize: theme.typography.sm.fontSize,
    whiteSpace: 'pre-wrap',
    wordBreak: 'break-word',
  }),
});
