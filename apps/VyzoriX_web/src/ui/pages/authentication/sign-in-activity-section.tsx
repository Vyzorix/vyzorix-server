import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { Button, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { SecurityActivitySection } from '@/ui/pages/profile/security-activity-section';

export function SignInActivitySection() {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();

  return (
    <section className={styles.card}>
      <SecurityActivitySection limit={10} />
      <div className={styles.footer}>
        <Button
          variant="secondary"
          size="sm"
          onClick={() => void navigate({ to: '/app/profile/security/activity' })}
        >
          View all security activity
        </Button>
      </div>
    </section>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  card: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1.5),
    padding: theme.spacing(2.5),
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.lg,
  }),
  footer: css({ display: 'flex', justifyContent: 'flex-start' }),
});
