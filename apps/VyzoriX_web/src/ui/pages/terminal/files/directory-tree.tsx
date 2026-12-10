import { cx } from '@emotion/css';
import { Icon, useStyles2 } from '@vyzorix/ui';
import { useCallback, useEffect, useState } from 'react';
import { joinPath, listDirectory, type FsEntry } from '@/hooks/files/use-files';
import { getFilesStyles } from './styles';

const INDENT_PX = 16;

const TREE_TAGS: Record<string, string[]> = {
  '/': ['rootfs'],
  '/home/apps': ['bind', 'writable'],
  '/sdcard': ['bind', 'writable'],
  '/android': ['bind', 'read-only'],
  '/usr/local': ['writable'],
  '/opt': ['writable'],
  '/etc/vyzorix': ['secrets'],
  '/proc': ['pseudo', 'read-only'],
  '/sys': ['pseudo', 'read-only'],
  '/dev': ['pseudo', 'read-only'],
  '/tmp': ['writable'],
};

export interface DirectoryTreeProps {
  deviceId: string;
  activePath: string;
  refreshKey: number;
  onOpen: (path: string) => void;
}

export function DirectoryTree({ deviceId, activePath, refreshKey, onOpen }: DirectoryTreeProps) {
  const styles = useStyles2(getFilesStyles);

  return (
    <aside className={styles.tree}>
      <div className={styles.treeHead}>Container filesystem</div>
      <div className={styles.treeBody}>
        <TreeNode
          deviceId={deviceId}
          path="/"
          name="/"
          depth={0}
          activePath={activePath}
          refreshKey={refreshKey}
          onOpen={onOpen}
        />
      </div>
    </aside>
  );
}

interface TreeNodeProps {
  deviceId: string;
  path: string;
  name: string;
  depth: number;
  activePath: string;
  refreshKey: number;
  onOpen: (path: string) => void;
}

function TreeNode({ deviceId, path, name, depth, activePath, refreshKey, onOpen }: TreeNodeProps) {
  const styles = useStyles2(getFilesStyles);
  const [expanded, setExpanded] = useState(depth === 0);
  const [children, setChildren] = useState<FsEntry[] | null>(null);
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const listing = await listDirectory(deviceId, path);
      setChildren(listing.entries.filter((entry) => entry.type === 'dir'));
    } catch {
      setChildren([]);
    } finally {
      setLoading(false);
    }
  }, [deviceId, path]);

  useEffect(() => {
    if (expanded && children === null) void load();
  }, [expanded, children, load]);

  useEffect(() => {
    if (refreshKey > 0) setChildren(null);
  }, [refreshKey]);

  const isActive = path === activePath;

  return (
    <div>
      <div className={styles.treeRow} style={{ paddingLeft: depth * INDENT_PX }}>
        <button
          type="button"
          className={styles.caret}
          aria-label={expanded ? `Collapse ${name}` : `Expand ${name}`}
          aria-expanded={expanded}
          onClick={() => setExpanded((value) => !value)}
        >
          <Icon name={expanded ? 'chevron-down' : 'chevron-right'} size="md" />
        </button>
        <span className={styles.treeGlyph} aria-hidden="true">
          <Icon name={expanded ? 'folder-open' : 'folder'} size="sm" />
        </span>
        <button
          type="button"
          className={cx(styles.treeName, isActive && styles.treeNameActive)}
          aria-current={isActive ? 'true' : undefined}
          onClick={() => onOpen(path)}
        >
          {name}
        </button>
        {(TREE_TAGS[path] ?? []).map((tag) => (
          <span key={tag} className={styles.treeTag}>
            {tag}
          </span>
        ))}
      </div>

      {expanded && loading ? <div className={styles.treeLoading}>Loading…</div> : null}
      {expanded
        ? children?.map((child) => {
            const childPath = joinPath(path, child.name);
            return (
              <TreeNode
                key={childPath}
                deviceId={deviceId}
                path={childPath}
                name={child.name}
                depth={depth + 1}
                activePath={activePath}
                refreshKey={refreshKey}
                onOpen={onOpen}
              />
            );
          })
        : null}
    </div>
  );
}
