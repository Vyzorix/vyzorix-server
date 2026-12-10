import { useState } from 'react';
import { css } from '@emotion/css';
import { Button, LoadingPlaceholder, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { recordingUrl, useRecordings, type Recording } from '@/hooks/terminal/use-recordings';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { RecordingPlayer } from './recording-player';

function formatBytes(bytes: number): string {
  if (!bytes) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB'];
  const index = Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024)));
  return `${(bytes / 1024 ** index).toFixed(index === 0 ? 0 : 1)} ${units[index]}`;
}

function formatDuration(ms: number): string {
  if (!ms) return '—';
  const total = Math.round(ms / 1000);
  const minutes = Math.floor(total / 60);
  const seconds = total % 60;
  return `${minutes}:${String(seconds).padStart(2, '0')}`;
}

function formatStarted(at: number): string {
  return at ? new Date(at).toLocaleString() : '—';
}

export interface RecordingsTabProps {
  deviceId: string;
}

export function RecordingsTab({ deviceId }: RecordingsTabProps) {
  const styles = useStyles2(getStyles);
  const query = useRecordings(deviceId);
  const recordings: Recording[] = query.data?.recordings ?? [];
  const [playing, setPlaying] = useState<Recording | null>(null);

  if (query.isError) {
    return <ApiErrorSurface title="Could not read the recordings" error={query.error} onRetry={() => void query.refetch()} />;
  }

  if (query.isLoading && recordings.length === 0) {
    return <LoadingPlaceholder text="Reading the recordings…" />;
  }

  if (recordings.length === 0) {
    return (
      <EmptySurface
        illustration="activity"
        title="No recordings yet"
        detail="A recording is captured only when a session starts with recording turned on. When one exists it appears here, ready to replay or download."
      />
    );
  }

  return (
    <div className={styles.wrap}>
      <table className={styles.table}>
        <thead>
          <tr>
            <th>Recording</th>
            <th>Operator</th>
            <th>Started</th>
            <th>Duration</th>
            <th>Size</th>
            <th>State</th>
            <th aria-label="Actions" />
          </tr>
        </thead>
        <tbody>
          {recordings.map((recording) => {
            const sessionId = recording.sessionId ?? '';
            const state = recording.state === 'recording' ? 'recording' : 'complete';
            return (
              <tr key={sessionId}>
                <td className={styles.mono}>{sessionId.slice(0, 8)}</td>
                <td>{recording.operator || '—'}</td>
                <td className={styles.muted}>{formatStarted(recording.startedAt ?? 0)}</td>
                <td className={styles.muted}>{formatDuration(recording.durationMs ?? 0)}</td>
                <td className={styles.muted}>{formatBytes(recording.sizeBytes ?? 0)}</td>
                <td>
                  <span className={styles.state}>
                    <span className={state === 'recording' ? styles.dotLive : styles.dotDone} />
                    {state}
                  </span>
                </td>
                <td className={styles.actions}>
                  <Button size="sm" variant="secondary" icon="play" onClick={() => setPlaying(recording)}>
                    Play
                  </Button>
                  <a
                    className={styles.download}
                    href={recordingUrl(deviceId, sessionId)}
                    download={`${sessionId}.cast`}
                  >
                    <Button size="sm" variant="secondary" icon="download">
                      Download
                    </Button>
                  </a>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>

      {playing?.sessionId ? (
        <RecordingPlayer
          deviceId={deviceId}
          sessionId={playing.sessionId}
          isOpen
          onDismiss={() => setPlaying(null)}
        />
      ) : null}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  wrap: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1), minWidth: 0 }),
  table: css({
    width: '100%',
    borderCollapse: 'collapse',
    fontSize: theme.typography.sm.fontSize,
    'th, td': { padding: `${theme.spacing(1)} ${theme.spacing(1.25)}`, textAlign: 'left', verticalAlign: 'middle' },
    th: {
      color: theme.colors.text.secondary,
      fontWeight: theme.typography.fontWeightMedium,
      borderBottom: `1px solid ${theme.colors.border.medium}`,
    },
    td: { borderBottom: `1px solid ${theme.colors.border.weak}` },
  }),
  mono: css({ fontFamily: theme.typography.fontFamilyMonospace, color: theme.colors.text.primary }),
  muted: css({ color: theme.colors.text.secondary }),
  state: css({ display: 'inline-flex', alignItems: 'center', gap: theme.spacing(0.5) }),
  dotLive: css({ width: 8, height: 8, borderRadius: '50%', background: theme.colors.warning.text }),
  dotDone: css({ width: 8, height: 8, borderRadius: '50%', background: theme.colors.success.text }),
  actions: css({ display: 'flex', gap: theme.spacing(1), justifyContent: 'flex-end' }),
  download: css({ textDecoration: 'none' }),
});
