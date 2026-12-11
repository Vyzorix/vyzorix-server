import { css, cx } from '@emotion/css';
import { Icon, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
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
  const Visual = asset.icon;

  if (!Visual) {
    return (
      <span
        className={cx(styles.placeholder, className)}
        style={{ width: size, height: size }}
        role={decorative ? undefined : 'img'}
        aria-label={decorative ? undefined : asset.alt}
        aria-hidden={decorative ? true : undefined}
        data-art-topic={topic}
        data-art-status="pending"
      >
        <Icon name="image" size="xxxl" />
      </span>
    );
  }

  return (
    <span
      className={cx(styles.art, className)}
      data-art-topic={topic}
      data-art-status="ready"
      aria-hidden={decorative ? true : undefined}
    >
      <Visual size={size} animate={animate} aria-label={decorative ? undefined : asset.alt} />
    </span>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  art: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    lineHeight: 0,
    color: theme.colors.text.primary,
    '& svg': {
      display: 'block',
      maxWidth: '100%',
      height: 'auto',
    },

    '& [stroke="#96A199"]': { stroke: theme.colors.primary.main },
    '& [fill="#96A199"]': { fill: theme.colors.primary.main },
  }),
  placeholder: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.secondary,
    border: `1px dashed ${theme.colors.border.medium}`,
    color: theme.colors.text.disabled,
  }),
});
