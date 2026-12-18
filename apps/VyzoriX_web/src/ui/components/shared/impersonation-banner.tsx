import { css } from '@emotion/css';
import { Button, Icon, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useEndImpersonation, useImpersonation } from '@/hooks/security/use-impersonation';

export const IMPERSONATION_BANNER_HEIGHT = 44;

function expiryLabel(expiresAt: number | undefined): string {
  if (!expiresAt) return 'when the session expires';
  return `at ${new Date(expiresAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}`;
}

/**
 * A break-glass session must never be silent: the person at the keyboard, and
 * anyone looking at the screen, can see that the console is acting as another
 * member, why, and when it stops.
 */
export function ImpersonationBanner() {
  const styles = useStyles2(getStyles);
  const { active, subjectEmail, reason, expiresAt } = useImpersonation();
  const { end, isEnding } = useEndImpersonation();

  if (!active) return null;

  return (
    <div className={styles.banner} role="status" aria-live="polite">
      <Icon name="alert-triangle" size="lg" />
      <span className={styles.text}>
        <strong>Break-glass session.</strong> You are acting as{' '}
        {subjectEmail ?? 'another member'}
        {reason ? ` — “${reason}”` : ''}. Every action is audited. This session ends{' '}
        {expiryLabel(expiresAt)}.
      </span>
      <Button
        variant="secondary"
        size="sm"
        onClick={() => void end()}
        loading={isEnding}
        disabled={isEnding}
      >
        End impersonation
      </Button>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  banner: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    height: IMPERSONATION_BANNER_HEIGHT,
    flexShrink: 0,
    padding: theme.spacing(0, 1.5),
    background: theme.colors.warning.background,
    borderBottom: `1px solid ${theme.colors.warning.border}`,
    color: theme.colors.warning.text,
    zIndex: 4,
  }),
  text: css({
    flex: 1,
    minWidth: 0,
    fontSize: theme.typography.sm.fontSize,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
  }),
});
