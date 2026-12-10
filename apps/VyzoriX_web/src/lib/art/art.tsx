import { css, cx } from '@emotion/css';
import { Icon, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { ART, type ArtTopic } from './registry';

export interface TopicArtProps {
  topic: ArtTopic;

  size?: number;

  decorative?: boolean;
  className?: string;
}

export function TopicArt({ topic, size = 200, decorative = true, className }: TopicArtProps) {
  const styles = useStyles2(getStyles);
  const asset = ART[topic];

  if (!asset.src) {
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
    <img
      src={asset.src}
      alt={decorative ? '' : asset.alt}
      aria-hidden={decorative ? true : undefined}
      width={size}
      height={size}
      className={cx(styles.art, className)}
      data-art-topic={topic}
      data-art-status="ready"
      draggable={false}
    />
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  art: css({
    display: 'block',
    objectFit: 'contain',
    maxWidth: '100%',
    height: 'auto',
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
