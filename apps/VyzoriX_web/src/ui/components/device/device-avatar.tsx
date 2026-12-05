import { css } from '@emotion/css';
import { useStyles2 } from '@vyzorix/ui';

export interface DeviceAvatarProps {
  id: string;
  size?: number;
}

function hueFor(id: string): number {
  let hash = 0;
  for (let i = 0; i < id.length; i += 1) {
    hash = (hash * 31 + id.charCodeAt(i)) | 0;
  }
  return Math.abs(hash) % 360;
}

export function DeviceAvatar({ id, size = 40 }: DeviceAvatarProps) {
  const styles = useStyles2(getStyles);
  const hue = hueFor(id);
  return (
    <span
      className={styles.avatar}
      style={{ width: size, height: size, background: `hsl(${hue} 62% 42%)` }}
      aria-hidden
    >
      <svg
        width={size * 0.48}
        height={size * 0.48}
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <rect x="5" y="2" width="14" height="20" rx="2" />
        <path d="M12 18h.01" />
      </svg>
    </span>
  );
}

const getStyles = () => ({
  avatar: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    flex: '0 0 auto',
    borderRadius: 12,
    color: '#fff',
  }),
});
