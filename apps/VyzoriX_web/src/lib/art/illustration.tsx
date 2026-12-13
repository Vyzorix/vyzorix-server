import { css, cx } from '@emotion/css';
import { createElement } from 'react';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { ILLUSTRATIONS, type IllustrationName, type IllNode } from './catalog';

export interface IllustrationProps {
  name: IllustrationName;

  size?: number;

  decorative?: boolean;

  animate?: boolean;

  label?: string;
  className?: string;
}

const DRAW_CSS = `@keyframes vyz-ill-draw{from{stroke-dashoffset:1}to{stroke-dashoffset:0}}@keyframes vyz-ill-fade{from{opacity:0}to{opacity:1}}[data-ill-animate] [stroke]{stroke-dasharray:1;stroke-dashoffset:1;animation:vyz-ill-draw .9s cubic-bezier(.22,1,.36,1) forwards}[data-ill-animate] [data-accent=fill]{opacity:0;animation:vyz-ill-fade .5s ease .35s forwards}@media (prefers-reduced-motion:reduce){[data-ill-animate] *{animation:none!important;stroke-dashoffset:0!important;opacity:1!important}}`;

function nodes(nodes: IllNode[]) {
  return nodes.map(([tag, attrs], i) => createElement(tag, { key: `${tag}-${i}`, ...attrs }));
}

export function Illustration({ name, size = 96, decorative = true, animate = false, label, className }: IllustrationProps) {
  const styles = useStyles2(getStyles);
  const spec = ILLUSTRATIONS[name];

  if (!spec) return null;

  return (
    <span className={cx(styles.art, className)} data-illustration={name} aria-hidden={decorative ? true : undefined}>
      <svg
        width={size}
        height={size}
        viewBox="0 0 24 24"
        fill="none"
        role={decorative ? undefined : 'img'}
        aria-label={decorative ? undefined : (label ?? spec.title)}
        aria-hidden={decorative ? true : undefined}
        data-ill-animate={animate ? '' : undefined}
        className={styles.svg}
      >
        {animate ? <style>{DRAW_CSS}</style> : null}
        {nodes(spec.primary)}
        {nodes(spec.accent)}
      </svg>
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

    '& [data-accent="stroke"]': { stroke: theme.colors.primary.main },
    '& [data-accent="fill"]': { fill: theme.colors.primary.main },
  }),
  svg: css({ overflow: 'visible' }),
});
