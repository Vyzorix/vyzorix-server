import { cx } from '@emotion/css';
import { useStyles2 } from '@vyzorix/ui';
import type { FsEntry } from '@/hooks/files/use-files';
import { FileTypeIcon } from './file-icon';
import { FileRowMenu } from './file-row-menu';
import type { FileAccess } from './permissions';
import { formatSize } from './path';
import { getFilesStyles } from './styles';

export interface FileRowsProps {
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
  onExtract?: (entry: FsEntry) => void;
}

export function FileRows({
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
  onExtract,
}: FileRowsProps) {
  const styles = useStyles2(getFilesStyles);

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
              disabled={busy}
              onChange={onToggleAll}
            />
          </th>
          <th>Name</th>
          <th>Type</th>
          <th>Size</th>
          <th>Mode</th>
          <th aria-label="Actions" />
        </tr>
      </thead>
      <tbody>
        {entries.map((entry) => {
          const isDir = entry.type === 'dir';
          const isSelected = selected.has(entry.name);
          return (
            <tr
              key={entry.name}
              aria-selected={isSelected}
              className={cx(isSelected && styles.rowSelected)}
            >
              <td className={styles.checkCell} data-label="">
                <input
                  type="checkbox"
                  aria-label={`Select ${entry.name}`}
                  checked={isSelected}
                  disabled={busy}
                  onChange={() => onToggle(entry.name)}
                />
              </td>
              <td data-label="Name">
                <button
                  type="button"
                  className={cx(styles.rowName, isDir ? styles.rowNameDir : styles.rowNameFile)}
                  onClick={() => onOpen(entry)}
                  title={entry.name}
                >
                  <FileTypeIcon name={entry.name} isDirectory={isDir} size="md" />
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
