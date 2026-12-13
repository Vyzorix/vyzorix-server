import { css, cx } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { Illustration } from './illustration';
import { ART, type ArtTopic } from './registry';

export interface TopicArtProps {
  topic: ArtTopic;

  size?: number;

  decorative?: boolean;

  animate?: boolean;
  className?: string;
}

export function TopicArt({ topic, size = 200, decorative = true, animate = false, className }: TopicArtProps) {
  const styles = useStyles2(getStyles);
  const asset = ART[topic];

  return (
    <span
      className={cx(styles.art, className)}
      data-art-topic={topic}
      data-art-status={asset.status}
      aria-hidden={decorative ? true : undefined}
    >
      <Illustration name={asset.name} size={size} decorative={decorative} animate={animate} label={asset.alt} />
    </span>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  art: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    lineHeight: 0,
    borderRadius: theme.shape.radius.default,
  }),
});
