import { cx } from '@emotion/css';
import { Icon, useStyles2 } from '@vyzorix/ui';
import { crumbs } from './path';
import { getFilesStyles } from './styles';

export interface FileBreadcrumbsProps {
  path: string;
  onNavigate: (path: string) => void;
}

export function FileBreadcrumbs({ path, onNavigate }: FileBreadcrumbsProps) {
  const styles = useStyles2(getFilesStyles);
  const parts = crumbs(path);

  return (
    <nav className={styles.crumbs} aria-label="Current folder">
      {parts.map((part, index) => {
        const current = index === parts.length - 1;
        return (
          <span key={part.path} className={styles.sep}>
            {index > 0 ? <Icon name="chevron-right" size="sm" /> : null}
            <button
              type="button"
              className={cx(styles.crumb, current && styles.crumbCurrent)}
              aria-current={current ? 'page' : undefined}
              onClick={() => onNavigate(part.path)}
            >
              {part.name}
            </button>
          </span>
        );
      })}
    </nav>
  );
}
