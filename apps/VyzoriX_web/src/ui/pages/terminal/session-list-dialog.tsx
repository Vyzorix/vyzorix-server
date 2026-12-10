import { useCallback, useEffect, useState } from 'react';
import { css } from '@emotion/css';
import { Button, LoadingPlaceholder, Modal, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { describeError } from '@/lib/error';
import { closePtySession, listPtySessions, type PtySessionInfo } from '@/hooks/terminal/use-terminal-sessions';
import { StatusSurface } from '@/ui/components/shared/surface-state';

export interface SessionListDialogProps {
  isOpen: boolean;
  deviceId: string;
  attached: Set<string>;
  onAttach: (session: PtySessionInfo) => void;
  onClosed: (sessionId: string) => void;
  onDismiss: () => void;
}

function timeOf(ms: number): string {
  if (!ms) return 'no absolute expiry';
  return new Date(ms).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
}

export function SessionListDialog({ isOpen, deviceId, attached, onAttach, onClosed, onDismiss }: SessionListDialogProps) {
  const styles = useStyles2(getStyles);
  const [sessions, setSessions] = useState<PtySessionInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [closing, setClosing] = useState<string | null>(null);

  const refresh = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      setSessions(await listPtySessions(deviceId));
    } catch (e) {
      setError(e);
      setSessions([]);
    } finally {
      setLoading(false);
    }
  }, [deviceId]);

  useEffect(() => {
    if (isOpen) void refresh();
  }, [isOpen, refresh]);

  const close = async (session: PtySessionInfo) => {
    setClosing(session.sessionId);
    try {
      await closePtySession(deviceId, session.sessionId);
      onClosed(session.sessionId);
      await refresh();
    } catch (e) {
      setError(e);
    } finally {
      setClosing(null);
    }
  };

  return (
    <Modal title="Sessions on this device" isOpen={isOpen} onDismiss={onDismiss} width={560}>
      <div className={styles.body}>
        <p className={styles.lead}>
          A shell survives the browser tab. Attach to continue one, or close it to free a slot — the
          server allows four sessions per device.
        </p>

        {loading ? <LoadingPlaceholder text="Reading the sessions…" /> : null}
        {error ? (
          <StatusSurface
            icon="alert-triangle"
            tone="error"
            title="Could not read the sessions"
            detail={describeError(error)}
            actions={
              <Button variant="secondary" size="sm" icon="refresh-cw" onClick={() => void refresh()}>
                Try again
              </Button>
            }
          />
        ) : null}

        {!loading && !error && sessions.length === 0 ? (
          <StatusSurface icon="terminal" tone="progress" title="No live sessions" detail="Open a new session to start a shell." />
        ) : null}

        {sessions.map((session) => (
          <div key={session.sessionId} className={styles.row}>
            <div className={styles.ident}>
              <span className={styles.id}>{session.sessionId.slice(0, 8)}</span>
              <span className={styles.meta}>
                opened {timeOf(session.openedAt)} · expires {timeOf(session.expiresAt)}
                {session.recording ? ' · recording' : ''}
              </span>
            </div>
            <Button
              size="sm"
              variant="secondary"
              disabled={attached.has(session.sessionId)}
              onClick={() => onAttach(session)}
            >
              {attached.has(session.sessionId) ? 'Attached' : 'Attach'}
            </Button>
            <Button
              size="sm"
              variant="destructive"
              disabled={closing === session.sessionId}
              aria-label={`Close session ${session.sessionId.slice(0, 8)}`}
              onClick={() => void close(session)}
            >
              Close session
            </Button>
          </div>
        ))}

        <div className={styles.actions}>
          <Button variant="secondary" fill="text" onClick={onDismiss}>
            Done
          </Button>
        </div>
      </div>
    </Modal>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  body: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
  lead: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  row: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    padding: theme.spacing(1),
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
  }),
  ident: css({ display: 'flex', flexDirection: 'column', gap: 2, flex: 1, minWidth: 0 }),
  id: css({ fontFamily: "'JetBrains Mono', monospace", color: theme.colors.text.primary }),
  meta: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  actions: css({ display: 'flex', justifyContent: 'flex-end' }),
});
