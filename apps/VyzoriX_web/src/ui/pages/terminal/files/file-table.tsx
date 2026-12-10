import { useRef, useState } from 'react';
import { cx } from '@emotion/css';
import { useStyles2 } from '@vyzorix/ui';
import type { FsEntry } from '@/hooks/files/use-files';
import { FileTypeIcon } from './file-icon';
import { FileRowMenu } from './file-row-menu';
import type { FileAccess } from './permissions';
import { formatSize } from './path';
import { getFilesStyles } from './styles';

export interface FileTableProps {
  entries: FsEntry[];
  access: FileAccess;
  busy: boolean;
  selected: Set<string>;
  onToggle: (name: string) => void;
  onToggleAll: () => void;
  onOpen: (entry: FsEntry) => void;
  onDownload: (entry: FsEntry) => void;
  onRename: (entry: FsEntry) => void;
  onDelete: (entry: FsEntry) => void;
  onCopy: (entry: FsEntry) => void;
  onOpenTerminal: (entry: FsEntry) => void;
  onUp: () => void;
  onExtract?: (entry: FsEntry) => void;
}

export function FileTable({
  entries,
  access,
  busy,
  selected,
  onToggle,
  onToggleAll,
  onOpen,
  onDownload,
  onRename,
  onDelete,
  onCopy,
  onOpenTerminal,
  onUp,
  onExtract,
}: FileTableProps) {
  const styles = useStyles2(getFilesStyles);
  const bodyRef = useRef<HTMLTableSectionElement | null>(null);
  const [cursor, setCursor] = useState(0);

  const focusRow = (index: number) => {
    const rows = bodyRef.current?.querySelectorAll<HTMLTableRowElement>('tr[data-row]');
    if (!rows || rows.length === 0) return;

    const next = Math.max(0, Math.min(index, rows.length - 1));
    setCursor(next);
    rows[next]?.focus();
  };

  const onKeyDown = (event: React.KeyboardEvent<HTMLTableRowElement>, index: number, entry: FsEntry) => {
    switch (event.key) {
      case 'ArrowDown':
        event.preventDefault();
        focusRow(index + 1);
        break;
      case 'ArrowUp':
        event.preventDefault();
        focusRow(index - 1);
        break;
      case 'Home':
        event.preventDefault();
        focusRow(0);
        break;
      case 'End':
        event.preventDefault();
        focusRow(entries.length - 1);
        break;
      case 'Enter':
        event.preventDefault();
        onOpen(entry);
        break;
      case ' ':
        event.preventDefault();
        onToggle(entry.name);
        break;
      case 'Backspace':
        event.preventDefault();
        onUp();
        break;
      default:
        break;
    }
  };

  const allSelected = entries.length > 0 && entries.every((entry) => selected.has(entry.name));

  return (
    <table className={styles.table}>
      <thead>
        <tr>
          <th className={styles.checkCell}>
            <input
              type="checkbox"
              aria-label="Select all"
              checked={allSelected}
              onChange={onToggleAll}
              disabled={busy}
            />
          </th>
          <th>Name</th>
          <th>Type</th>
          <th>Size</th>
          <th>Mode</th>
          <th aria-label="Actions" />
        </tr>
      </thead>
      <tbody ref={bodyRef}>
        {entries.map((entry, index) => {
          const isDir = entry.type === 'dir';
          return (
            <tr
              key={entry.name}
              data-row
              tabIndex={cursor === index ? 0 : -1}
              aria-selected={selected.has(entry.name)}
              className={cx(selected.has(entry.name) && styles.rowSelected)}
              onFocus={() => setCursor(index)}
              onKeyDown={(event) => onKeyDown(event, index, entry)}
            >
              <td className={styles.checkCell} data-label="">
                <input
                  type="checkbox"
                  aria-label={`Select ${entry.name}`}
                  checked={selected.has(entry.name)}
                  disabled={busy}
                  onChange={() => onToggle(entry.name)}
                />
              </td>
              <td data-label="Name">
                <button
                  type="button"
                  className={cx(styles.rowName, isDir ? styles.rowNameDir : styles.rowNameFile)}
                  onClick={() => onOpen(entry)}
                >
                  <FileTypeIcon name={entry.name} isDirectory={isDir} />
                  {entry.name}
                </button>
                {entry.secret ? <span className={styles.secretTag}>secret</span> : null}
              </td>
              <td className={styles.muted} data-label="Type">
                {entry.type}
              </td>
              <td className={styles.muted} data-label="Size">
                {isDir ? '—' : formatSize(entry.size)}
              </td>
              <td className={styles.mono} data-label="Mode">
                {entry.mode}
              </td>
              <td className={styles.actions} data-label="">
                <FileRowMenu
                  entry={entry}
                  access={access}
                  busy={busy}
                  onOpen={onOpen}
                  onDownload={onDownload}
                  onRename={onRename}
                  onDelete={onDelete}
                  onCopy={onCopy}
                  onOpenTerminal={onOpenTerminal}
                  onExtract={onExtract}
                />
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}
