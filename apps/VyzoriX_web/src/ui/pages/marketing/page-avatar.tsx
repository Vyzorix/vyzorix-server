import { css, cx } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';

function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean).slice(0, 2);
  const value = parts.map((part) => part[0]?.toUpperCase() ?? '').join('');

  return value || 'P';
}

export function PageAvatar({
  src,
  name,
  size = 40,
  className,
}: {
  src?: string;
  name?: string;
  size?: number;
  className?: string;
}) {
  const styles = useStyles2(getStyles);

  if (src) {
    return (
      <img
        src={src}
        alt={name ? `${name} profile picture` : ''}
        width={size}
        height={size}
        loading="lazy"
        className={cx(styles.image, className)}
        style={{ width: size, height: size }}
      />
    );
  }

  return (
    <span
      className={cx(styles.fallback, className)}
      style={{ width: size, height: size, fontSize: Math.max(11, Math.round(size * 0.36)) }}
      aria-hidden
    >
      {initials(name ?? 'Page')}
    </span>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  image: css({
    borderRadius: '50%',
    objectFit: 'cover',
    flexShrink: 0,
    background: theme.colors.background.secondary,
    border: `1px solid ${theme.colors.border.weak}`,
  }),
  fallback: css({
    display: 'inline-grid',
    placeItems: 'center',
    borderRadius: '50%',
    flexShrink: 0,
    background: `linear-gradient(135deg, ${theme.colors.primary.main}, ${theme.colors.primary.mainEmphasis})`,
    color: theme.colors.primary.contrastText,
    fontWeight: theme.typography.fontWeightMedium,
    letterSpacing: '0.02em',
  }),
});
