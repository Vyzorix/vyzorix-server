import { keyframes } from '@emotion/css';

export const T = {
  fontHeading: "'Poppins', 'Inter', system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif",
  fontSans: "'Inter', system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif",
  fontMono: "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, 'Liberation Mono', monospace",
  color: {
    white: '#ffffff',
    black: '#000000',
    canvas: '#f4f4f6',
    gray50: '#f9f9fa',
    gray100: '#f4f4f6',
    gray200: '#e6e6ea',
    gray300: '#d8d8df',
    gray400: '#bcbcc8',
    gray500: '#aeaebc',
    gray600: '#67677e',
    gray700: '#505062',
    gray800: '#454554',
    gray900: '#2e2e38',
    gray950: '#17171c',
    primary: '#8b1e3f',
    primaryHover: '#6f1732',
    primarySoft: '#fbf1f4',
    primarySoftBorder: '#ecd0da',
    accent: '#ff671d',
    accentSoft: '#ffe8dd',
    blue100: '#eaf0ff',
    blue300: '#8ec0ff',
    blue600: '#1b55f5',
    purple100: '#f9e8ff',
    purple300: '#eeaafd',
    green100: '#d1f0e1',
    green300: '#73e2a7',
    amber200: '#ffe899',
    body: '#454554',
    muted: '#67677e',
    border: '#d8d8df',
    borderSoft: '#e6e6ea',
    link: '#8b1e3f',
    linkHover: '#6f1732',
    onDark: '#f4f4f6',
    onDarkMuted: '#bcbcc8',
  },
  radius: { sm: 6, md: 8, lg: 12, xl: 16, xxl: 24, xxxl: 32 },
  maxWidth: 1280,
  heroMax: 1152,
  topbarHeight: 33,
  navHeight: 48,
} as const;

export const pastelRainbow =
  'linear-gradient(#fff0, #f4f4f6 80%), linear-gradient(120deg, #f7bfa3 10%, #e6b3e6 40%, #a3d8f7 75%, #7be7e7)';
export const pastelRainbowUp =
  'linear-gradient(#f4f4f6 20%, #fff0), linear-gradient(120deg, #f7bfa3 10%, #e6b3e6 40%, #a3d8f7 75%, #7be7e7)';

export const fadeUp = keyframes`
  from { opacity: 0; transform: translateY(18px); }
  to { opacity: 1; transform: none; }
`;

export const marqueeX = keyframes`
  from { transform: translateX(0); }
  to { transform: translateX(calc(-100% - var(--vyz-gap, 2rem))); }
`;

export const marqueeHalf = keyframes`
  from { transform: translateX(0); }
  to { transform: translateX(-50%); }
`;

export const spin = keyframes`
  to { transform: rotate(360deg); }
`;

export const softPulse = keyframes`
  50% { opacity: 0.5; }
`;

export const menuFade = keyframes`
  from { opacity: 0; transform: translateY(-4px); }
  to { opacity: 1; transform: none; }
`;

export const reduceMotion = '@media (prefers-reduced-motion: reduce)';
