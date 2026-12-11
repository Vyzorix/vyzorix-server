import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { Button, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { TopicArt } from '@/lib/art';

export function FirstRun() {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();

  return (
    <section className={styles.hero} aria-label="Start with one phone">
      <TopicArt topic="provisioning" size={200} animate className={styles.art} />
      <div className={styles.copy}>
        <p className={styles.eyebrow}>First device</p>
        <h2 className={styles.title}>Start with one phone.</h2>
        <p className={styles.body}>
          Install the Vyzorix agent on an Android phone and open it once. The phone asks to join
          your estate, you approve it from the device inbox, and the console takes over from there.
        </p>
        <div className={styles.actions}>
          <Button variant="primary" icon="smartphone" onClick={() => void navigate({ to: '/app/devices' } as never)}>
            Open devices
          </Button>
          <Button
            variant="secondary"
            fill="text"
            iconPlacement="right"
            icon="arrow-right"
            onClick={() => void navigate({ to: '/app/updates' } as never)}
          >
            Download the agent
          </Button>
        </div>
      </div>
    </section>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  hero: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(3),
    padding: theme.spacing(3),
    borderRadius: theme.shape.radius.lg,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    [theme.breakpoints.down('md')]: {
      flexDirection: 'column',
      alignItems: 'flex-start',
      gap: theme.spacing(2),
    },
  }),
  art: css({
    width: 200,
    height: 200,
    flexShrink: 0,
    borderRadius: theme.shape.radius.lg,
    userSelect: 'none',
    [theme.breakpoints.down('md')]: { width: 150, height: 150 },
  }),
  copy: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1), minWidth: 0 }),
  eyebrow: css({
    margin: 0,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    letterSpacing: '0.08em',
    textTransform: 'uppercase',
    color: theme.colors.primary.text,
  }),
  title: css({
    margin: 0,
    fontSize: theme.typography.xxl.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    letterSpacing: '-0.02em',
    lineHeight: 1.15,
    color: theme.colors.text.primary,
  }),
  body: css({
    margin: 0,
    maxWidth: 620,
    fontSize: theme.typography.base.fontSize,
    lineHeight: 1.5,
    color: theme.colors.text.secondary,
  }),
  actions: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    marginTop: theme.spacing(1),
    flexWrap: 'wrap',
  }),
});
