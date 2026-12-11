import { css, cx } from '@emotion/css';
import { Icon, useStyles2, type IconName, type VyzorixTheme } from '@vyzorix/ui';

interface Glyph {

  p: string[];

  a: string[];
}

const GLYPHS: Partial<Record<IconName, Glyph>> = {
  home: {
    p: ['M4 10.5 12 4l8 6.5V20a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1z'],
    a: ['M9 21v-5h6v5'],
  },
  smartphone: {
    p: ['M8 2.5h8a2 2 0 0 1 2 2v15a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2v-15a2 2 0 0 1 2-2z'],
    a: ['M11 18h2'],
  },
  box: {
    p: ['M12 3l8 4.5v9L12 21l-8-4.5v-9z', 'M12 12v9'],
    a: ['M4 7.5 12 12l8-4.5'],
  },
  telemetry: {
    p: ['M4 20v-6', 'M9.5 20v-10', 'M15 20v-4', 'M20.5 20v-13', 'M3 20h18'],
    a: ['M20.5 5.2a1.6 1.6 0 1 0 0 3.2 1.6 1.6 0 0 0 0-3.2'],
  },
  download: {
    p: ['M12 4v10', 'M8 11l4 4 4-4'],
    a: ['M5 20h14'],
  },
  bell: {
    p: ['M6 9a6 6 0 0 1 12 0c0 5 2 6 2 6H4s2-1 2-6'],
    a: ['M10 20a2 2 0 0 0 4 0'],
  },
  logs: {
    p: ['M7 3h7l4 4v13a1 1 0 0 1-1 1H7a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1z', 'M9 9h6M9 13h6'],
    a: ['M9 17h4'],
  },
  terminal: {
    p: ['M3 5h18v14H3z', 'M7 10l2.5 2.5L7 15'],
    a: ['M12.5 15H16'],
  },
  monitor: {
    p: ['M3 5h18v11H3z', 'M12 16v4'],
    a: ['M8.5 20h7'],
  },
  settings: {
    p: ['M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6 7 7M17 17l1.4 1.4M18.4 5.6 17 7M7 17l-1.4 1.4'],
    a: ['M12 8.5a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7z'],
  },
  permissions: {
    p: ['M12 3l7 3v6c0 4.4-3 7.4-7 9-4-1.6-7-4.6-7-9V6z'],
    a: ['M9 12l2 2 4-4'],
  },
  users: {
    p: ['M8 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6z', 'M3 20a5 5 0 0 1 10 0'],
    a: ['M16 5.2a3 3 0 0 1 0 5.6', 'M15 15.2a5 5 0 0 1 6 4.8'],
  },
  'log-in': {
    p: ['M14 3h5v18h-5'],
    a: ['M4 12h10', 'M10 8l4 4-4 4'],
  },
  key: {
    p: ['M8 6a3 3 0 1 0 0 6 3 3 0 0 0 0-6z', 'M10.5 10.5 20 20'],
    a: ['M16 16l-2 2', 'M18 18l-2 2'],
  },
  user: {
    p: ['M5 21a7 7 0 0 1 14 0'],
    a: ['M12 4a4 4 0 1 0 0 8 4 4 0 0 0 0-8z'],
  },
};

export interface NavIconProps {
  name: IconName;
  size?: number;
  className?: string;
}

export function NavIcon({ name, size = 18, className }: NavIconProps) {
  const styles = useStyles2(getStyles);
  const glyph = GLYPHS[name];

  if (!glyph) {
    return <Icon name={name} size="lg" className={className} />;
  }

  return (
    <span className={cx(styles.wrap, className)} aria-hidden="true">
      <svg
        width={size}
        height={size}
        viewBox="0 0 24 24"
        fill="none"
        strokeWidth={1.6}
        strokeLinecap="round"
        strokeLinejoin="round"
        className={styles.svg}
      >
        {glyph.p.map((d, i) => (
          <path key={`p${i}`} d={d} stroke="currentColor" />
        ))}
        {glyph.a.map((d, i) => (
          <path key={`a${i}`} d={d} stroke="currentColor" data-accent="stroke" />
        ))}
      </svg>
    </span>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  wrap: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    lineHeight: 0,
    flexShrink: 0,
  }),
  svg: css({
    display: 'block',
    '& [data-accent="stroke"]': { stroke: theme.colors.primary.text },
  }),
});
