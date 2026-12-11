import { css, cx } from '@emotion/css';
import { createElement } from 'react';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { ILLUSTRATIONS, type IllNode } from './catalog';
import { Illustration } from './illustration';

function glyphNodes(list: IllNode[]) {
  return list.map(([tag, attrs], i) => createElement(tag, { key: `${tag}-${i}`, ...attrs }));
}

export function InboxZeroArt({ size = 200 }: { size?: number }) {
  const styles = useStyles2(getStyles);
  const spec = ILLUSTRATIONS.inbox;
  if (!spec) return null;

  return (
    <span className={cx(styles.wrap)} aria-hidden="true">
      <svg width={size} height={Math.round(size * 0.75)} viewBox="0 0 160 120" fill="none" className={styles.svg}>
        <g transform="translate(40 22) scale(3.3)">
          {glyphNodes(spec.primary)}
          {glyphNodes(spec.accent)}
        </g>
        <circle cx="118" cy="34" r="14" fill="currentColor" data-accent="fill" />
        <path d="M111 34l5 5 9-9" stroke="currentColor" strokeWidth={3} strokeLinecap="round" strokeLinejoin="round" />
        <path d="M28 26v8M24 30h8" stroke="currentColor" data-accent="stroke" strokeWidth={2.2} strokeLinecap="round" />
        <path d="M132 84v8M128 88h8" stroke="currentColor" data-accent="stroke" strokeWidth={2.2} strokeLinecap="round" />
      </svg>
    </span>
  );
}

export type NotificationSceneVariant = 'inbox' | 'devices' | 'filtered';

export function NotificationScene({ variant, size = 200 }: { variant: NotificationSceneVariant; size?: number }) {
  if (variant === 'inbox') return <InboxZeroArt size={size} />;
  return <Illustration name={variant === 'devices' ? 'smartphone' : 'sliders-horizontal'} size={size} />;
}

const getStyles = (theme: VyzorixTheme) => ({
  wrap: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    lineHeight: 0,
    color: theme.colors.text.primary,
    '& svg': { display: 'block', maxWidth: '100%', height: 'auto' },
    '& [data-accent="stroke"]': { stroke: theme.colors.primary.main },
    '& [data-accent="fill"]': { fill: theme.colors.primary.main },
  }),
  svg: css({ overflow: 'visible' }),
});
