import { css } from '@emotion/css';
import { Button, Input, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useEffect, useRef, useState } from 'react';

interface Row {
  id: number;
  key: string;
  value: string;
}

export interface KeyValueEditorProps {
  label: string;
  description?: string;
  value: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
  keyPlaceholder?: string;
  valuePlaceholder?: string;
  addLabel?: string;
}

function toRows(value: Record<string, string>): Row[] {
  return Object.entries(value).map(([key, item], index) => ({ id: index, key, value: item }));
}

function toRecord(rows: Row[]): Record<string, string> {
  const next: Record<string, string> = {};
  for (const row of rows) {
    if (row.key.trim() !== '') next[row.key.trim()] = row.value;
  }
  return next;
}

function sameRecord(a: Record<string, string>, b: Record<string, string>): boolean {
  const aKeys = Object.keys(a);
  const bKeys = Object.keys(b);
  if (aKeys.length !== bKeys.length) return false;
  return aKeys.every((key) => a[key] === b[key]);
}

/**
 * Edits a string map (rule labels or annotations). Keys are trimmed; a row with
 * an empty key is ignored until the operator names it, so typing a key does not
 * emit a blank entry.
 */
export function KeyValueEditor({
  label,
  description,
  value,
  onChange,
  keyPlaceholder = 'key',
  valuePlaceholder = 'value',
  addLabel = 'Add entry',
}: KeyValueEditorProps) {
  const styles = useStyles2(getStyles);
  const [rows, setRows] = useState<Row[]>(() => toRows(value));
  const lastEmitted = useRef<Record<string, string>>(value);
  const nextId = useRef(rows.length);

  useEffect(() => {
    if (!sameRecord(lastEmitted.current, value)) {
      lastEmitted.current = value;
      setRows(toRows(value));
      nextId.current = Object.keys(value).length;
    }
  }, [value]);

  const emit = (nextRows: Row[]) => {
    setRows(nextRows);
    const record = toRecord(nextRows);
    lastEmitted.current = record;
    onChange(record);
  };

  const updateRow = (id: number, patch: Partial<Row>) => {
    emit(rows.map((row) => (row.id === id ? { ...row, ...patch } : row)));
  };

  const addRow = () => {
    const id = nextId.current++;
    setRows((current) => [...current, { id, key: '', value: '' }]);
  };

  const removeRow = (id: number) => {
    emit(rows.filter((row) => row.id !== id));
  };

  return (
    <div className={styles.field}>
      <span className={styles.label}>{label}</span>
      {description ? <span className={styles.description}>{description}</span> : null}
      {rows.length === 0 ? <span className={styles.empty}>None.</span> : null}
      {rows.map((row) => (
        <div key={row.id} className={styles.row}>
          <Input
            value={row.key}
            placeholder={keyPlaceholder}
            aria-label={`${label} key`}
            onChange={(event) => updateRow(row.id, { key: event.target.value })}
          />
          <Input
            value={row.value}
            placeholder={valuePlaceholder}
            aria-label={`${label} value`}
            onChange={(event) => updateRow(row.id, { value: event.target.value })}
          />
          <Button variant="secondary" size="sm" onClick={() => removeRow(row.id)}>
            Remove
          </Button>
        </div>
      ))}
      <div>
        <Button variant="secondary" size="sm" onClick={addRow}>
          {addLabel}
        </Button>
      </div>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  field: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.75) }),
  label: css({ color: theme.colors.text.primary, fontSize: theme.typography.sm.fontSize, fontWeight: theme.typography.fontWeightMedium }),
  description: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  empty: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  row: css({
    display: 'grid',
    gridTemplateColumns: 'minmax(120px, 1fr) minmax(160px, 2fr) auto',
    gap: theme.spacing(0.75),
    alignItems: 'center',
  }),
});
