import { IconButton, Menu, type MenuItem } from '@vyzorix/ui';
import { archiveKindForName } from '@/lib/terminal/archive';
import type { FsEntry } from '@/hooks/files/use-files';
import type { FileAccess } from './permissions';

export interface FileRowMenuProps {
  entry: FsEntry;
  access: Pick<FileAccess, 'read' | 'write' | 'delete'>;
  busy?: boolean;
  onOpen: (entry: FsEntry) => void;
  onDownload: (entry: FsEntry) => void;
  onRename: (entry: FsEntry) => void;
  onDelete: (entry: FsEntry) => void;
  onCopy: (entry: FsEntry) => void;
  onOpenTerminal: (entry: FsEntry) => void;
  onExtract?: (entry: FsEntry) => void;
}

export function FileRowMenu({
  entry,
  access,
  busy,
  onOpen,
  onDownload,
  onRename,
  onDelete,
  onCopy,
  onOpenTerminal,
  onExtract,
}: FileRowMenuProps) {
  const isDir = entry.type === 'dir';
  const items: MenuItem[] = [];

  if (access.read) {
    items.push({ label: 'Open', icon: isDir ? 'folder' : 'file-text', onClick: () => onOpen(entry) });
  }
  if (isDir) {
    items.push({ label: 'Open in terminal', icon: 'terminal', onClick: () => onOpenTerminal(entry) });
  }
  if (access.read && !isDir) {
    items.push({ label: 'Download', icon: 'download', onClick: () => onDownload(entry) });
  }
  if (access.write && !isDir) {
    items.push({ label: 'Copy', icon: 'copy', onClick: () => onCopy(entry) });
  }
  if (access.write && !isDir && onExtract && archiveKindForName(entry.name)) {
    items.push({ label: 'Extract', icon: 'package', onClick: () => onExtract(entry) });
  }
  if (access.write) {
    items.push({ label: 'Rename', icon: 'pencil', onClick: () => onRename(entry) });
  }
  if (access.delete) {
    items.push({ label: 'Delete', icon: 'trash', destructive: true, onClick: () => onDelete(entry) });
  }

  if (items.length === 0) return null;

  return (
    <Menu items={items.map((item) => ({ ...item, disabled: busy }))}>
      <IconButton name="more-vertical" size="sm" variant="secondary" fill="text" aria-label={`Actions for ${entry.name}`} />
    </Menu>
  );
}
