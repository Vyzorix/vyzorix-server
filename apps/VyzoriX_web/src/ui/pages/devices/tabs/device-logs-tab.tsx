import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { css } from '@emotion/css';
import {
  Button,
  Combobox,
  ConfirmModal,
  Input,
  LoadingPlaceholder,
  Switch,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useClearDeviceLogs, useDeviceLogs, useFetchDeviceLogs } from '@/hooks/logs/use-logs';
import { downloadText, toCsv } from '@/lib/download';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';
import { DeviceSurfaceAction } from '@/ui/components/shared/permission-action';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { ArtSurface } from '@/ui/components/shared/surface-state';
import { DeviceCard } from '../device-detail/overview/device-card';
import {
  countByLevel,
  filterLines,
  parseLogcat,
  type LogLevel,
  type LogLine,
} from './logcat';

function usePersistedState<T>(key: string, initial: T): [T, (value: T) => void] {
  const [value, setValue] = useState<T>(() => {
    try {
      const raw = window.localStorage.getItem(key);
      if (raw !== null) return JSON.parse(raw) as T;
    } catch {}
    return initial;
  });

  const set = useCallback(
    (next: T) => {
      setValue(next);
      try {
        window.localStorage.setItem(key, JSON.stringify(next));
      } catch {}
    },
    [key],
  );

  return [value, set];
}

export interface DeviceLogsTabProps {
  imei: string;
}

type Source = 'logcat' | 'container';
type View = 'live' | 'stored';

const LIVE_POLL_MS = 5000;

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

const LEVEL_FILTERS: Array<{ value: LogLevel; label: string }> = [
  { value: 'V', label: 'V' },
  { value: 'D', label: 'D' },
  { value: 'I', label: 'I' },
  { value: 'W', label: 'W' },
  { value: 'E', label: 'E' },
  { value: 'F', label: 'F' },
];

export function DeviceLogsTab({ imei }: DeviceLogsTabProps) {
  const styles = useStyles2(getStyles);
  const [view, setView] = usePersistedState<View>('vyzorix.logs.view', 'live');
  const [source, setSource] = usePersistedState<Source>('vyzorix.logs.source', 'logcat');
  const [minLevel, setMinLevel] = usePersistedState<LogLevel>('vyzorix.logs.minLevel', 'V');
  const [tag, setTag] = usePersistedState('vyzorix.logs.tag', '');
  const [search, setSearch] = usePersistedState('vyzorix.logs.search', '');
  const [follow, setFollow] = usePersistedState('vyzorix.logs.follow', true);
  const [wrap, setWrap] = usePersistedState('vyzorix.logs.wrap', false);
  const [live, setLive] = usePersistedState('vyzorix.logs.live', true);

  const [lines, setLines] = useState<LogLine[]>([]);
  const [fetchedAt, setFetchedAt] = useState<Date | null>(null);

  const [level, setLevel] = useState('all');
  const [format, setFormat] = useState('json');
  const [clearOpen, setClearOpen] = useState(false);

  const bodyRef = useRef<HTMLDivElement>(null);
  const clear = useClearDeviceLogs();
  const fetchLogs = useFetchDeviceLogs(imei);
  const logs = useDeviceLogs(imei, {
    limit: 100,
    level: level === 'all' ? undefined : level,
  });
  const entries = logs.data?.logs ?? [];

  const counts = useMemo(() => countByLevel(lines), [lines]);
  const visible = useMemo(
    () => filterLines(lines, { minLevel, tag, search }),
    [lines, minLevel, tag, search],
  );
  const tags = useMemo(() => {
    const map = new Map<string, number>();
    for (const line of lines) {
      if (line.tag === '') continue;
      map.set(line.tag, (map.get(line.tag) ?? 0) + 1);
    }
    return [...map.entries()].sort((a, b) => b[1] - a[1]);
  }, [lines]);
  const tagOptions = useMemo(
    () => [
      { value: '', label: 'Any tag' },
      ...tags.map(([name, count]) => ({ value: name, label: `${name} (${count})` })),
    ],
    [tags],
  );

  useEffect(() => {
    if (!follow) return;
    const body = bodyRef.current;
    if (body) body.scrollTop = body.scrollHeight;
  }, [visible, follow]);

  const fetchingRef = useRef(false);
  useEffect(() => {
    if (view !== 'live') return;

    let cancelled = false;
    const tick = async () => {
      if (fetchingRef.current) return;
      fetchingRef.current = true;
      try {
        const result = await fetchLogs.mutateAsync({ source, lines: 400 });
        if (cancelled) return;
        setLines(parseLogcat(result.output ?? result.message ?? ''));
        setFetchedAt(new Date());
      } catch {} finally {
        fetchingRef.current = false;
      }
    };

    void tick();
    if (!live) {
      return () => {
        cancelled = true;
      };
    }

    const timer = window.setInterval(() => void tick(), LIVE_POLL_MS);

    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [view, source, live]);

  const runFetch = async (next: Source = source) => {
    setSource(next);
    setView('live');
    try {
      const result = await fetchLogs.mutateAsync({ source: next, lines: 400 });
      const output = result.output ?? result.message ?? '';
      setLines(parseLogcat(output));
      setFetchedAt(new Date());
      if (output.trim() === '') notifySuccess('No output', `The device returned no ${next} lines.`);
    } catch (err) {
      notifyError(`Could not fetch ${next} logs`, describeError(err));
    }
  };

  const copyVisible = () => {
    if (visible.length === 0) return;
    void navigator.clipboard.writeText(visible.map((line) => line.raw).join('\n'));
    notifySuccess('Copied', `${visible.length} line${visible.length === 1 ? '' : 's'}`);
  };

  const downloadVisible = () => {
    if (visible.length === 0) return;
    const stamp = new Date().toISOString().slice(0, 19).replace(/[:T]/g, '-');
    downloadText(
      `device-${source}-${imei}-${stamp}.log`,
      visible.map((line) => line.raw).join('\n'),
      'text/plain',
    );
  };

  const exportStored = () => {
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

  const levelClass = (value: LogLevel) => {
    switch (value) {
      case 'V':
        return styles.levelV;
      case 'D':
        return styles.levelD;
      case 'I':
        return styles.levelI;
      case 'W':
        return styles.levelW;
      case 'E':
        return styles.levelE;
      case 'F':
        return styles.levelF;
      default:
        return styles.levelQ;
    }
  };

  const toolbar = (
    <div className={styles.toolbar}>
      <div className={styles.segmented} role="group" aria-label="Log view">
        <Button
          variant={view === 'live' ? 'primary' : 'secondary'}
          size="sm"
          onClick={() => setView('live')}
        >
          Live output
        </Button>
        <Button
          variant={view === 'stored' ? 'primary' : 'secondary'}
          size="sm"
          onClick={() => setView('stored')}
        >
          Stored events
        </Button>
      </div>
      {view === 'live' ? (
        <>
          <div className={styles.segmented} role="group" aria-label="Log source">
            <Button
              variant={source === 'logcat' ? 'primary' : 'secondary'}
              size="sm"
              onClick={() => void runFetch('logcat')}
              loading={fetchLogs.isPending && source === 'logcat'}
            >
              Logcat
            </Button>
            <Button
              variant={source === 'container' ? 'primary' : 'secondary'}
              size="sm"
              onClick={() => void runFetch('container')}
              loading={fetchLogs.isPending && source === 'container'}
            >
              Container
            </Button>
          </div>
          <Button variant="secondary" size="sm" onClick={() => void runFetch()} loading={fetchLogs.isPending}>
            Refresh
          </Button>
          <Button variant="secondary" size="sm" disabled={visible.length === 0} onClick={copyVisible}>
            Copy
          </Button>
          <Button variant="secondary" size="sm" disabled={visible.length === 0} onClick={downloadVisible}>
            Download
          </Button>
        </>
      ) : (
        <>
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
          <Button variant="secondary" size="sm" disabled={entries.length === 0} onClick={exportStored}>
            Export
          </Button>
          <DeviceSurfaceAction surface="logs" level="delete">
            <Button variant="destructive" size="sm" onClick={() => setClearOpen(true)}>
              Clear logs
            </Button>
          </DeviceSurfaceAction>
        </>
      )}
    </div>
  );

  return (
    <DeviceCard title="Device logs" actions={toolbar}>
      {view === 'live' ? (
        <>
          <div className={styles.filters}>
            <div className={styles.levels} role="group" aria-label="Minimum level">
              <button
                type="button"
                className={styles.levelChip}
                data-active={minLevel === 'V'}
                onClick={() => setMinLevel('V')}
              >
                All
                <span className={styles.count}>{lines.length}</span>
              </button>
              {LEVEL_FILTERS.map((item) => (
                <button
                  key={item.value}
                  type="button"
                  className={styles.levelChip}
                  data-active={minLevel === item.value}
                  onClick={() => setMinLevel(item.value)}
                  title={`Show ${item.label} and above`}
                >
                  <span className={levelClass(item.value)}>{item.label}</span>
                  <span className={styles.count}>{counts[item.value]}</span>
                </button>
              ))}
            </div>
            <div className={styles.filterRight}>
              <Combobox
                options={tagOptions}
                value={tag}
                onChange={(value) => setTag(value ?? '')}
                aria-label="Filter by tag"
              />
              <Input
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                placeholder="Search tag or message"
                aria-label="Search logcat"
                className={styles.search}
              />
              <Switch
                label="Live"
                checked={live}
                onChange={(event) => setLive(event.target.checked)}
              />
              <Switch
                label="Follow"
                checked={follow}
                onChange={(event) => setFollow(event.target.checked)}
              />
              <Switch
                label="Wrap"
                checked={wrap}
                onChange={(event) => setWrap(event.target.checked)}
              />
            </div>
          </div>

          <div className={styles.status}>
            <span>
              {source === 'logcat' ? 'Device logcat' : 'Container stdout/stderr'} ·{' '}
              {lines.length === 0 ? 'not fetched yet' : `${visible.length} of ${lines.length} lines`}
            </span>
            {fetchedAt ? (
              <span className={styles.muted}>
                {live ? `live · every ${LIVE_POLL_MS / 1000}s` : 'paused'} · fetched{' '}
                {fetchedAt.toLocaleTimeString()}
              </span>
            ) : null}
          </div>

          {fetchLogs.isPending && lines.length === 0 ? (
            <LoadingPlaceholder text={`Fetching ${source} output…`} />
          ) : null}

          {!fetchLogs.isPending && lines.length === 0 ? (
            <ArtSurface
              topic="terminal-recording"
              title="No output fetched"
              detail={
                source === 'logcat'
                  ? 'Read the device log buffer. Logcat needs the device to be online and answering.'
                  : 'Read the container supervisor and service output.'
              }
              actions={
                <Button variant="primary" size="sm" onClick={() => void runFetch()}>
                  Fetch {source}
                </Button>
              }
            />
          ) : null}

          {lines.length > 0 ? (
            <div
              ref={bodyRef}
              className={styles.logBody}
              data-wrap={wrap}
              role="log"
              aria-label={`${source} output`}
            >
              <div className={styles.logHead} aria-hidden="true">
                <span>Time</span>
                <span>L</span>
                <span>Tag</span>
                <span>Message</span>
              </div>
              {visible.length === 0 ? (
                <div className={styles.noMatch}>No lines match the current filters.</div>
              ) : (
                visible.map((line) => (
                  <div
                    key={line.id}
                    className={styles.row}
                    title={line.pid ? `pid ${line.pid} · tid ${line.tid}` : line.raw}
                  >
                    <span className={styles.time}>{line.time || '—'}</span>
                    <span className={`${styles.levelCell} ${levelClass(line.level)}`}>
                      {line.level === '?' ? '·' : line.level}
                    </span>
                    <span className={styles.tag} title={line.tag}>
                      {line.tag || '—'}
                    </span>
                    <span className={styles.message}>{line.message}</span>
                  </div>
                ))
              )}
            </div>
          ) : null}
        </>
      ) : (
        <>
          {logs.isLoading ? <LoadingPlaceholder text="Loading logs…" /> : null}
          {logs.isError ? (
            <ApiErrorSurface
              title="Could not load device logs"
              error={logs.error}
              onRetry={() => void logs.refetch()}
            />
          ) : null}
          {!logs.isLoading && !logs.isError && entries.length === 0 ? (
            <ArtSurface
              topic="terminal-recording"
              title={level === 'all' ? 'No event entries yet' : 'No event entries match this filter'}
              detail={
                level === 'all'
                  ? 'Stored device events appear here. Use Live output for logcat and container output.'
                  : 'Try a different log level.'
              }
            />
          ) : null}
          {entries.length > 0 ? (
            <ol className={styles.list}>
              {entries.map((entry) => (
                <li key={entry.id} className={styles.item}>
                  <div className={styles.itemHead}>
                    <span className={styles.eventType}>{entry.eventType}</span>
                    <span className={styles.time}>{entry.timestamp.toLocaleString()}</span>
                  </div>
                  <code className={styles.data}>{formatData(entry.data)}</code>
                </li>
              ))}
            </ol>
          ) : null}
        </>
      )}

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
  segmented: css({ display: 'inline-flex', gap: 2 }),
  filters: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
    flexWrap: 'wrap',
    marginBottom: theme.spacing(1),
  }),
  levels: css({ display: 'inline-flex', alignItems: 'center', gap: 2 }),
  levelChip: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: 6,
    padding: `${theme.spacing(0.5)} ${theme.spacing(1)}`,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.sm,
    background: 'transparent',
    color: theme.colors.text.secondary,
    cursor: 'pointer',
    font: 'inherit',
    fontSize: theme.typography.sm.fontSize,
    '&[data-active="true"]': {
      background: theme.colors.background.secondary,
      color: theme.colors.text.primary,
      borderColor: theme.colors.border.medium,
    },
    '&:focus-visible': {
      outline: 'none',
      boxShadow: `inset 0 0 0 1px ${theme.colors.primary.border}`,
    },
  }),
  count: css({
    color: theme.colors.text.disabled,
    fontVariantNumeric: 'tabular-nums',
    fontSize: theme.typography.size.xs,
  }),
  filterRight: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    flexWrap: 'wrap',
  }),
  search: css({ minWidth: 200 }),
  status: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
    marginBottom: theme.spacing(0.5),
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
  muted: css({ color: theme.colors.text.disabled }),
  logBody: css({
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.sm,
    background: theme.colors.background.secondary,
    fontFamily: theme.typography.fontFamilyMonospace,
    fontSize: theme.typography.sm.fontSize,
    overflow: 'auto',
    maxHeight: 520,
  }),
  logHead: css({
    position: 'sticky',
    top: 0,
    zIndex: 1,
    display: 'grid',
    gridTemplateColumns: '132px 16px 160px minmax(0, 1fr)',
    gap: theme.spacing(1),
    padding: `${theme.spacing(0.5)} ${theme.spacing(1)}`,
    background: theme.colors.background.primary,
    borderBottom: `1px solid ${theme.colors.border.weak}`,
    color: theme.colors.text.disabled,
    fontSize: theme.typography.size.xs,
    textTransform: 'uppercase',
    letterSpacing: '0.04em',
  }),
  row: css({
    display: 'grid',
    gridTemplateColumns: '132px 16px 160px minmax(0, 1fr)',
    gap: theme.spacing(1),
    padding: `2px ${theme.spacing(1)}`,
    borderBottom: `1px solid ${theme.colors.border.weak}`,
    whiteSpace: 'nowrap',
    '&:hover': { background: theme.colors.action.hover },
    '&:last-child': { borderBottom: 'none' },
  }),
  time: css({
    color: theme.colors.text.disabled,
    fontVariantNumeric: 'tabular-nums',
    whiteSpace: 'nowrap',
  }),
  levelCell: css({ fontWeight: theme.typography.fontWeightMedium, textAlign: 'center' }),
  levelV: css({ color: theme.colors.text.disabled }),
  levelD: css({ color: theme.colors.text.secondary }),
  levelI: css({ color: theme.colors.info.text }),
  levelW: css({ color: theme.colors.warning.text }),
  levelE: css({ color: theme.colors.error.text }),
  levelF: css({ color: theme.colors.error.text, fontWeight: theme.typography.fontWeightBold }),
  levelQ: css({ color: theme.colors.text.disabled }),
  tag: css({
    color: theme.colors.text.secondary,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
  }),
  message: css({
    color: theme.colors.text.primary,
    whiteSpace: 'pre',
    overflow: 'hidden',
    textOverflow: 'ellipsis',
  }),
  noMatch: css({
    padding: theme.spacing(2),
    textAlign: 'center',
    color: theme.colors.text.secondary,
  }),
  list: css({ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column', gap: 8 }),
  item: css({ display: 'flex', flexDirection: 'column', gap: 4 }),
  itemHead: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  eventType: css({
    color: theme.colors.text.primary,
    fontWeight: theme.typography.fontWeightMedium,
    fontSize: theme.typography.sm.fontSize,
  }),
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
});
