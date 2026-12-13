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
  onOpen,
  onDownload,
  onRename,
  onDelete,
  onCopy,
  onOpenTerminal,
  onExtract,
}: FileRowsProps) {
  const styles = useStyles2(getFilesStyles);

  return (
    <div className={styles.rows} role="list">
      {entries.map((entry) => {
        const isSelected = selected.has(entry.name);
        return (
          <div
            key={entry.name}
            role="listitem"
            className={cx(styles.fileRow, isSelected && styles.fileRowSelected)}
          >
            <input
              type="checkbox"
              className={styles.rowCheck}
              aria-label={`Select ${entry.name}`}
              checked={isSelected}
              disabled={busy}
              onChange={() => onToggle(entry.name)}
            />
            <button
              type="button"
              className={styles.rowOpen}
              onClick={() => onOpen(entry)}
              title={entry.name}
            >
              <span className={styles.rowIcon}>
                <FileTypeIcon
                  name={entry.name}
                  isDirectory={entry.type === 'dir'}
                  size="md"
                />
              </span>
              <span className={styles.fileName}>{entry.name}</span>
            </button>
            {entry.secret ? <span className={styles.secretTag}>secret</span> : null}
            <span className={styles.rowMeta}>
              {entry.type === 'dir' ? 'Folder' : formatSize(entry.size)}
            </span>
            <div className={styles.rowMenu}>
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
            </div>
          </div>
        );
      })}
    </div>
  );
}
