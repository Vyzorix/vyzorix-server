import { cx } from '@emotion/css';
import { useStyles2 } from '@vyzorix/ui';
import type { FsEntry } from '@/hooks/files/use-files';
import { FileTypeIcon } from './file-icon';
import { FileRowMenu } from './file-row-menu';
import type { FileAccess } from './permissions';
import { getFilesStyles } from './styles';

export interface FileGridProps {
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

export function FileGrid({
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
}: FileGridProps) {
  const styles = useStyles2(getFilesStyles);

  return (
    <div className={styles.grid}>
      {entries.map((entry) => (
        <div key={entry.name} className={cx(styles.gridCell, selected.has(entry.name) && styles.gridCellSelected)}>
          <input
            type="checkbox"
            className={styles.gridCheck}
            aria-label={`Select ${entry.name}`}
            checked={selected.has(entry.name)}
            disabled={busy}
            onChange={() => onToggle(entry.name)}
          />
          <button type="button" className={styles.gridOpen} onClick={() => onOpen(entry)}>
            <span className={styles.gridIcon}>
              <FileTypeIcon name={entry.name} isDirectory={entry.type === 'dir'} size="xl" />
            </span>
            <span className={styles.gridName}>{entry.name}</span>
          </button>
          {entry.secret ? <span className={styles.secretTag}>secret</span> : null}
          <div className={styles.gridMenu}>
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
      ))}
    </div>
  );
}
