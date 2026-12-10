import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import { Button, Icon, IconButton, useStyles2, type VyzorixTheme } from '@vyzorix/ui';

export interface ReleaseBannerProps {
  latestVersion: string;
  staleDevices: number;
  onDismiss: () => void;
}

export function ReleaseBanner({ latestVersion, staleDevices, onDismiss }: ReleaseBannerProps) {
  const styles = useStyles2(getStyles);
  const devices = `${staleDevices} ${staleDevices === 1 ? 'device is' : 'devices are'}`;

  return (
    <section className={styles.banner} role="status" aria-label="Agent update available">
      <span className={styles.icon} aria-hidden>
        <Icon name="download" size="md" />
      </span>
      <div className={styles.copy}>
        <p className={styles.title}>
          {devices} on an older agent build
        </p>
        <p className={styles.detail}>
          The latest release is <strong>{latestVersion}</strong>. Push it to bring the estate up to
          date.
        </p>
      </div>
      <div className={styles.actions}>
        <Link to="/app/updates" className={styles.link}>
          <Button variant="primary" size="sm" iconPlacement="right" icon="arrow-right">
            Review the update
          </Button>
        </Link>
        <IconButton
          name="x"
          aria-label="Dismiss the update notice"
          fill="text"
          variant="secondary"
          size="sm"
          onClick={onDismiss}
        />
      </div>
    </section>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  banner: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    padding: theme.spacing(1.5, 2),
    borderRadius: theme.shape.radius.lg,
    border: `1px solid ${theme.colors.info.subtleBorder}`,
    background: theme.colors.info.subtleBackground,
    [theme.breakpoints.down('md')]: { flexWrap: 'wrap', alignItems: 'flex-start' },
  }),
  icon: css({ display: 'inline-flex', color: theme.colors.info.text, flexShrink: 0 }),
  copy: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 0, flexGrow: 1 }),
  title: css({ margin: 0, fontSize: theme.typography.base.fontSize, fontWeight: theme.typography.fontWeightMedium, color: theme.colors.text.primary }),
  detail: css({ margin: 0, fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  actions: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(0.5), flexShrink: 0 }),
  link: css({ display: 'inline-flex', textDecoration: 'none' }),
});
