import { useCallback, useEffect, useRef, useState } from 'react';
import { css } from '@emotion/css';
import { Button, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useCurrentSession } from '@/hooks/session';
import { useAuthStore } from '@/stores';
import { notifyError } from '@/stores/toast-store';

const WARN_BEFORE_MS = 60_000;
const ACTIVITY_REFETCH_MS = 60_000;

export function SessionIdleGuard() {
  const styles = useStyles2(getStyles);
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  const query = useCurrentSession({
    query: {
      enabled: isAuthenticated,
      staleTime: 30_000,
      retry: false,
    },
  });
  const [warning, setWarning] = useState(false);
  const deadlineRef = useRef<number | null>(null);
  const { refetch } = query;

  const expire = useCallback(() => {
    setWarning(false);
    deadlineRef.current = null;
    useAuthStore.getState().clear();
    notifyError('Signed out', 'Your session expired after a period of inactivity.');
  }, []);

  useEffect(() => {
    if (!isAuthenticated) {
      setWarning(false);
      deadlineRef.current = null;
      return;
    }

    const data = query.data;
    if (!data || !data.idle_timeout_minutes || !data.idle_expires_at) {
      setWarning(false);
      deadlineRef.current = null;
      return;
    }

    const deadline = data.idle_expires_at;
    deadlineRef.current = deadline;
    const now = Date.now();

    if (deadline <= now) {
      expire();
      return;
    }

    const warnTimer = setTimeout(() => setWarning(true), Math.max(0, deadline - WARN_BEFORE_MS - now));
    const expireTimer = setTimeout(() => {

      if (deadlineRef.current === deadline) expire();
    }, deadline - now);

    return () => {
      clearTimeout(warnTimer);
      clearTimeout(expireTimer);
    };
  }, [isAuthenticated, query.data, expire]);

  useEffect(() => {
    const code = (query.error as { code?: string } | null)?.code;
    if (code === 'AUTH_SESSION_IDLE_EXPIRED') expire();
  }, [query.error, expire]);

  useEffect(() => {
    if (!isAuthenticated) return;

    let last = 0;
    const onActivity = () => {
      const now = Date.now();
      if (now - last < ACTIVITY_REFETCH_MS) return;
      last = now;
      void refetch();
    };

    window.addEventListener('pointerdown', onActivity);
    window.addEventListener('keydown', onActivity);
    window.addEventListener('wheel', onActivity, { passive: true });

    return () => {
      window.removeEventListener('pointerdown', onActivity);
      window.removeEventListener('keydown', onActivity);
      window.removeEventListener('wheel', onActivity);
    };
  }, [isAuthenticated, refetch]);

  if (!isAuthenticated || !warning) return null;

  return (
    <div className={styles.banner} role="alert">
      <div>
        <strong>Still there?</strong> You will be signed out in about a minute because this
        session has been idle.
      </div>
      <div className={styles.actions}>
        <Button
          variant="secondary"
          size="sm"
          onClick={() => {
            setWarning(false);
            void refetch();
          }}
        >
          Stay signed in
        </Button>
        <Button variant="secondary" size="sm" fill="text" onClick={expire}>
          Sign out now
        </Button>
      </div>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  banner: css({
    position: 'fixed',
    right: theme.spacing(2),
    bottom: theme.spacing(2),
    zIndex: 1000,
    maxWidth: 420,
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1.5),
    padding: theme.spacing(2),
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.lg,
    boxShadow: theme.shadows.z3,
    color: theme.colors.text.primary,
    fontSize: theme.typography.sm.fontSize,
  }),
  actions: css({ display: 'flex', gap: theme.spacing(1), justifyContent: 'flex-end' }),
});
