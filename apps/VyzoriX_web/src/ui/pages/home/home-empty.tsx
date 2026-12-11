import { css } from '@emotion/css';
import { Button, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { TopicArt, type ArtTopic } from '@/lib/art';

export interface HomeEmptyProps {
  topic: ArtTopic;
  title: string;
  detail?: string;
  action?: React.ReactNode;
}

export function HomeEmpty({ topic, title, detail, action }: HomeEmptyProps) {
  const styles = useStyles2(getStyles);

  return (
    <div className={styles.empty}>
      <TopicArt topic={topic} size={132} animate className={styles.art} />
      <span className={styles.title}>{title}</span>
      {detail ? <span className={styles.detail}>{detail}</span> : null}
      {action}
    </div>
  );
}

export function HomeError({ title, onRetry }: { title: string; onRetry: () => void }) {
  const styles = useStyles2(getStyles);

  return (
    <div className={styles.empty}>
      <TopicArt topic="error-offline" size={132} className={styles.art} />
      <span className={styles.title}>{title}</span>
      <Button variant="secondary" size="sm" onClick={onRetry}>
        Try again
      </Button>
    </div>
  );
}

export function HomeLoading({ text }: { text: string }) {
  const styles = useStyles2(getStyles);

  return <p className={styles.loading}>{text}</p>;
}

const getStyles = (theme: VyzorixTheme) => ({
  empty: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    justifyContent: 'center',
    gap: theme.spacing(1),
    flexGrow: 1,
    padding: `${theme.spacing(2)} ${theme.spacing(2)}`,
    textAlign: 'center',
  }),
  art: css({
    width: 132,
    height: 132,
    marginBottom: theme.spacing(0.5),
    borderRadius: theme.shape.radius.lg,
    userSelect: 'none',
  }),
  title: css({
    fontSize: theme.typography.base.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  detail: css({
    maxWidth: 320,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  loading: css({
    margin: 0,
    padding: `${theme.spacing(3)} 0`,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
});
