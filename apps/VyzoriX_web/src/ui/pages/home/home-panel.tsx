import { type ReactNode } from 'react';
import { css } from '@emotion/css';
import { Tabs, useStyles2, type VyzorixTheme } from '@vyzorix/ui';

export interface HomePanelTab {
  id: string;
  label: string;
  count?: number;
  content: ReactNode;
}

export interface HomePanelProps {
  title: string;
  tabs: HomePanelTab[];
  active: string;
  onChange: (id: string) => void;
  footer?: ReactNode;
}

export function HomePanel({ title, tabs, active, onChange, footer }: HomePanelProps) {
  const styles = useStyles2(getStyles);
  const current = tabs.find((tab) => tab.id === active) ?? tabs[0];

  if (!current) return null;

  return (
    <section className={styles.panel} aria-label={title}>
      <h2 className={styles.title}>{title}</h2>
      <Tabs
        tabs={tabs.map((tab) => ({
          label: tab.count === undefined ? tab.label : `${tab.label} ${tab.count}`,
          value: tab.id,
        }))}
        value={current.id}
        onChange={onChange}
        aria-label={`${title} views`}
      />
      <div className={styles.body} role="tabpanel">
        {current.content}
      </div>
      {footer ? <div className={styles.footer}>{footer}</div> : null}
    </section>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  panel: css({
    display: 'flex',
    flexDirection: 'column',
    minWidth: 0,
    padding: theme.spacing(2),
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.primary,
  }),
  title: css({
    margin: `0 0 ${theme.spacing(1)}`,
    fontSize: theme.typography.lg.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  body: css({
    display: 'flex',
    flexDirection: 'column',
    flexGrow: 1,
    minHeight: 188,
    paddingTop: theme.spacing(1),
  }),
  footer: css({
    display: 'flex',
    justifyContent: 'flex-end',
    marginTop: theme.spacing(1),
    paddingTop: theme.spacing(1),
    borderTop: `1px solid ${theme.colors.border.weak}`,
  }),
});
