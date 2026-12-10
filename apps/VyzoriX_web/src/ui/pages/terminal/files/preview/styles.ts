import { css } from '@emotion/css';
import type { VyzorixTheme } from '@vyzorix/ui';
import { MONO_FONT } from '../styles';

export const ROW_HEIGHT = 20;
export const HEX_ROW_HEIGHT = 18;

export const getPreviewStyles = (theme: VyzorixTheme) => ({
  viewport: css({
    height: 'min(68vh, 620px)',
    overflow: 'auto',
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.secondary,
    fontFamily: MONO_FONT,
    fontSize: theme.typography.sm.fontSize,
  }),
  content: css({
    position: 'relative',
    minWidth: '100%',
    width: 'max-content',
  }),
  window: css({ willChange: 'transform' }),
  line: css({
    display: 'flex',
    height: ROW_HEIGHT,
    lineHeight: `${ROW_HEIGHT}px`,
    whiteSpace: 'pre',
  }),
  gutter: css({
    flex: '0 0 60px',
    paddingRight: theme.spacing(1.5),
    textAlign: 'right',
    color: theme.colors.text.disabled,
    userSelect: 'none',
  }),
  code: css({ whiteSpace: 'pre', paddingRight: theme.spacing(2) }),
  hexRow: css({
    display: 'flex',
    height: HEX_ROW_HEIGHT,
    lineHeight: `${HEX_ROW_HEIGHT}px`,
    whiteSpace: 'pre',
    padding: `0 ${theme.spacing(2)}`,
  }),
  hexOffset: css({ flex: '0 0 92px', color: theme.colors.text.disabled, userSelect: 'none' }),
  hexBytes: css({ flex: '0 0 400px', color: theme.colors.text.primary }),
  hexAscii: css({ color: theme.colors.text.secondary }),
  legend: css({
    display: 'flex',
    alignItems: 'center',
    flexWrap: 'wrap',
    gap: theme.spacing(1.5),
    marginBottom: theme.spacing(0.75),
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  legendItem: css({ display: 'inline-flex', alignItems: 'center', gap: theme.spacing(0.5) }),
  legendSwatch: css({ width: 8, height: 8, borderRadius: 2, display: 'inline-block' }),
  badgeRow: css({
    display: 'flex',
    alignItems: 'center',
    flexWrap: 'wrap',
    gap: theme.spacing(1),
    marginBottom: theme.spacing(0.75),
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
  badge: css({
    textTransform: 'uppercase',
    letterSpacing: '0.06em',
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.primary.text,
  }),
  note: css({ margin: `${theme.spacing(1)} 0 0`, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  mediaWrap: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    padding: theme.spacing(2),
    background: theme.colors.background.secondary,
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
  }),
  image: css({ maxWidth: '100%', maxHeight: '60vh', borderRadius: theme.shape.radius.default }),
  video: css({ width: '100%', maxHeight: '60vh', borderRadius: theme.shape.radius.default, background: '#000' }),
  audio: css({ width: '100%' }),
  frame: css({
    width: '100%',
    height: '64vh',
    border: 'none',
    borderRadius: theme.shape.radius.default,
    background: '#fff',
  }),
});
