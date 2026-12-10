import { useCallback, useEffect, useRef, useState } from 'react';
import { css, cx } from '@emotion/css';
import { Button, LoadingPlaceholder, useStyles2, useTheme2, type VyzorixTheme } from '@vyzorix/ui';
import { createSessionId, type TerminalState } from '@/lib/terminal/use-terminal-socket';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { listPtySessions, closePtySession, type PtySessionInfo } from '@/hooks/terminal/use-terminal-sessions';
import { clearTerminalOutput } from '@/lib/terminal/output-cache';
import { SessionListDialog } from './session-list-dialog';
import { SessionOptionsDialog, type SessionOptions } from './session-options-dialog';
import { SESSION_STATE_LABEL, SessionPane, sessionStateTone } from './session-pane';

export const MAX_SESSIONS = 4;

export const MAX_TTL_MINUTES = 24 * 60;
const DEFAULT_TTL_MINUTES = 120;

interface SessionDescriptor {
  key: string;
  sessionId: string;
  number: number;
  record: boolean;
  ttlSeconds: number;
}

type DialogState = { mode: 'new' } | { mode: 'edit'; key: string } | null;

function nextKey(): string {
  return typeof crypto.randomUUID === 'function'
    ? crypto.randomUUID()
    : `session-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

function makeSession(number: number, options: SessionOptions): SessionDescriptor {
  return {
    key: nextKey(),
    sessionId: createSessionId(),
    number,
    record: options.record,
    ttlSeconds: options.ttlMinutes * 60,
  };
}

function descriptorFromInfo(info: PtySessionInfo, number: number): SessionDescriptor {
  const lifetime =
    info.expiresAt > info.openedAt
      ? Math.max(60, Math.round((info.expiresAt - info.openedAt) / 1000))
      : DEFAULT_TTL_MINUTES * 60;
  return {
    key: nextKey(),
    sessionId: info.sessionId,
    number,
    record: info.recording,
    ttlSeconds: lifetime,
  };
}

export interface SessionTabProps {
  deviceId: string;
  visible?: boolean;
}

export function SessionTab({ deviceId, visible = true }: SessionTabProps) {
  const theme = useTheme2();
  const styles = useStyles2(getStyles);
  const [sessions, setSessions] = useState<SessionDescriptor[]>([]);
  const [loadingSessions, setLoadingSessions] = useState(true);
  const wrapRef = useRef<HTMLDivElement | null>(null);
  const [frameHeight, setFrameHeight] = useState(0);
  const [activeKey, setActiveKey] = useState<string | null>(null);
  const [states, setStates] = useState<Record<string, TerminalState>>({});
  const [dialog, setDialog] = useState<DialogState>(null);
  const [listOpen, setListOpen] = useState(false);

  useEffect(() => {
    const measure = () => {
      const element = wrapRef.current;

      if (!element || element.getClientRects().length === 0) return;
      const top = element.getBoundingClientRect().top;
      setFrameHeight(Math.max(360, Math.round(window.innerHeight - top - 16)));
    };
    measure();
    window.addEventListener('resize', measure);
    document.addEventListener('scroll', measure, true);
    return () => {
      window.removeEventListener('resize', measure);
      document.removeEventListener('scroll', measure, true);
    };
  }, [visible]);

  useEffect(() => {
    let cancelled = false;
    void listPtySessions(deviceId)
      .then((list) => {
        if (cancelled) return;
        const attached = list
          .slice(0, MAX_SESSIONS)
          .map((info, index) => descriptorFromInfo(info, index + 1));
        setSessions(attached.length > 0 ? attached : [makeSession(1, { record: false, ttlMinutes: DEFAULT_TTL_MINUTES })]);
      })
      .catch(() => {
        if (!cancelled) setSessions([makeSession(1, { record: false, ttlMinutes: DEFAULT_TTL_MINUTES })]);
      })
      .finally(() => {
        if (!cancelled) setLoadingSessions(false);
      });

    return () => {
      cancelled = true;
    };
  }, [deviceId]);

  const active = activeKey && sessions.some((session) => session.key === activeKey)
    ? activeKey
    : sessions[0]?.key ?? null;

  const updateState = useCallback((key: string, state: TerminalState) => {
    setStates((current) => (current[key] === state ? current : { ...current, [key]: state }));
  }, []);

  const closeSession = (key: string) => {
    const session = sessions.find((item) => item.key === key);
    if (session) {

      void closePtySession(deviceId, session.sessionId).catch(() => {});
      clearTerminalOutput(session.sessionId);
    }
    setSessions((current) => current.filter((item) => item.key !== key));
  };

  const openNew = () => {
    if (sessions.length >= MAX_SESSIONS) return;
    setDialog({ mode: 'new' });
  };

  const attach = (info: PtySessionInfo) => {
    const existing = sessions.find((session) => session.sessionId === info.sessionId);
    if (existing) {
      setActiveKey(existing.key);
      setListOpen(false);
      return;
    }
    if (sessions.length >= MAX_SESSIONS) return;

    const created = descriptorFromInfo(info, sessions.length + 1);
    setSessions((current) => [...current, created]);
    setActiveKey(created.key);
    setListOpen(false);
  };

  const submit = (options: SessionOptions) => {
    if (!dialog) return;
    if (dialog.mode === 'new') {
      if (sessions.length >= MAX_SESSIONS) return;
      const created = makeSession(sessions.length + 1, options);
      setSessions((current) => [...current, created]);
      setActiveKey(created.key);
    } else {
      const old = sessions.find((session) => session.key === dialog.key);
      if (old) {

        void closePtySession(deviceId, old.sessionId).catch(() => {});
        clearTerminalOutput(old.sessionId);
      }
      setSessions((current) =>
        current.map((session) =>
          session.key === dialog.key
            ? {
                ...session,

                sessionId: createSessionId(),
                record: options.record,
                ttlSeconds: options.ttlMinutes * 60,
              }
            : session,
        ),
      );
    }
    setDialog(null);
  };

  const editing = dialog?.mode === 'edit' ? sessions.find((session) => session.key === dialog.key) : undefined;
  const initial: SessionOptions = editing
    ? { record: editing.record, ttlMinutes: Math.round(editing.ttlSeconds / 60) }
    : { record: false, ttlMinutes: DEFAULT_TTL_MINUTES };

  return (
    <div ref={wrapRef} className={styles.wrap} style={{ height: frameHeight || undefined }}>
      <div className={styles.sessionBar}>
        <div className={styles.tabs} role="tablist" aria-label="Sessions">
          {sessions.map((session) => {
            const state = states[session.key] ?? 'idle';
            const selected = session.key === active;
            return (
              <div
                key={session.key}
                role="tab"
                aria-selected={selected}
                className={cx(styles.tab, selected && styles.tabActive)}
              >
                <button
                  type="button"
                  className={styles.tabSelect}
                  title={session.sessionId}
                  onClick={() => setActiveKey(session.key)}
                >
                  <span className={styles.dot} style={{ background: sessionStateTone(theme, state) }} />
                  <span className={styles.tabDev}>#{session.number}</span>
                  <span className={styles.tabState}>{SESSION_STATE_LABEL[state]}</span>
                </button>
                <button
                  type="button"
                  className={styles.tabClose}
                  aria-label={`Close session ${session.number}`}
                  onClick={() => closeSession(session.key)}
                >
                  ✕
                </button>
              </div>
            );
          })}
        </div>
        <Button
          size="sm"
          variant="secondary"
          fill="text"
          icon="list"
          onClick={() => setListOpen(true)}
        >
          Sessions
        </Button>
        <span
          title={
            sessions.length >= MAX_SESSIONS
              ? `The server allows ${MAX_SESSIONS} sessions per device.`
              : undefined
          }
        >
          <Button
            size="sm"
            variant="secondary"
            fill="text"
            icon="plus"
            disabled={sessions.length >= MAX_SESSIONS}
            onClick={openNew}
          >
            New session
          </Button>
        </span>
      </div>

      {loadingSessions ? (
        <LoadingPlaceholder text="Restoring sessions…" />
      ) : sessions.length === 0 ? (
        <EmptySurface
          illustration="browse"
          title="No open sessions"
          detail="Open a shell on this device. The PTY is allocated on the device and the server allows four sessions at once."
          actions={
            <Button variant="primary" size="sm" icon="plus" onClick={openNew}>
              New session
            </Button>
          }
        />
      ) : (
        <div className={styles.panes}>
          {sessions.map((session) => (
            <SessionPane
              key={session.key}
              deviceId={deviceId}
              sessionId={session.sessionId}
              record={session.record}
              ttlSeconds={session.ttlSeconds}
              active={session.key === active}
              visible={visible}
              onStateChange={(state) => updateState(session.key, state)}
              onEditExpiry={() => setDialog({ mode: 'edit', key: session.key })}
              onOpenSessions={() => setListOpen(true)}
              onNewSession={openNew}
            />
          ))}
        </div>
      )}

      <SessionListDialog
        isOpen={listOpen}
        deviceId={deviceId}
        attached={new Set(sessions.map((session) => session.sessionId))}
        onAttach={attach}
        onClosed={(sessionId) => {
          clearTerminalOutput(sessionId);
          setSessions((current) => current.filter((session) => session.sessionId !== sessionId));
        }}
        onDismiss={() => setListOpen(false)}
      />

      <SessionOptionsDialog
        key={dialog?.mode === 'edit' ? dialog.key : 'new'}
        isOpen={dialog !== null}
        title={dialog?.mode === 'edit' ? 'Session expiry' : 'New session'}
        confirmText={dialog?.mode === 'edit' ? 'Apply & restart' : 'Open session'}
        initial={initial}
        maxMinutes={MAX_TTL_MINUTES}
        onCancel={() => setDialog(null)}
        onSubmit={submit}
      />
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  wrap: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1), flex: 1, minHeight: 0 }),
  sessionBar: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    padding: `${theme.spacing(1)} ${theme.spacing(1.5)}`,
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.elevated,
  }),
  tabs: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(0.75),
    flex: 1,
    minWidth: 0,
    overflowX: 'auto',
  }),
  tab: css({
    display: 'inline-flex',
    alignItems: 'center',
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.primary,
    whiteSpace: 'nowrap',
    '&:hover': { borderColor: theme.colors.border.strong },
  }),
  tabActive: css({
    background: theme.colors.background.secondary,
    borderColor: theme.colors.border.strong,
  }),
  tabSelect: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: theme.spacing(0.75),
    padding: `${theme.spacing(0.5)} ${theme.spacing(1)}`,
    border: 'none',
    background: 'transparent',
    color: theme.colors.text.primary,
    fontFamily: 'inherit',
    cursor: 'pointer',
  }),
  tabDev: css({ fontFamily: "'JetBrains Mono', monospace", fontWeight: theme.typography.fontWeightMedium }),
  tabState: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  tabClose: css({
    border: 'none',
    background: 'transparent',
    color: theme.colors.text.disabled,
    cursor: 'pointer',
    padding: 2,
    marginRight: 4,
    borderRadius: theme.shape.radius.sm,
    '&:hover': { background: theme.colors.action.hover, color: theme.colors.error.text },
  }),
  dot: css({ width: 8, height: 8, borderRadius: '50%', display: 'inline-block', flex: '0 0 auto' }),
  panes: css({ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0 }),
});
