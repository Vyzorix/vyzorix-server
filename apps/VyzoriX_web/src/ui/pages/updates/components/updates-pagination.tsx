import { css } from '@emotion/css';
import { Button, useStyles2, type VyzorixTheme } from '@vyzorix/ui';

export interface UpdatesPaginationProps {
  page: number;
  totalPages: number;
  total?: number;
  onChange: (page: number) => void;
}

export function UpdatesPagination({ page, totalPages, total, onChange }: UpdatesPaginationProps) {
  const styles = useStyles2(getStyles);
  if (totalPages <= 1 && total === undefined) return null;

  return (
    <div className={styles.row}>
      <span className={styles.copy}>
        Page {page}
        {totalPages > 0 ? ` of ${totalPages}` : ''}
        {total !== undefined ? ` · ${total} total` : ''}
      </span>
      <div className={styles.actions}>
        <Button
          variant="secondary"
          size="sm"
          disabled={page <= 1}
          onClick={() => onChange(page - 1)}
        >
          Previous
        </Button>
        <Button
          variant="secondary"
          size="sm"
          disabled={totalPages > 0 ? page >= totalPages : false}
          onClick={() => onChange(page + 1)}
        >
          Next
        </Button>
      </div>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  row: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
    flexWrap: 'wrap',
  }),
  copy: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  actions: css({ display: 'flex', gap: theme.spacing(0.5) }),
});
