import { cx } from '@emotion/css';
import { Button, IconButton, LoadingPlaceholder, useStyles2 } from '@vyzorix/ui';
import { useCallback, useEffect, useRef, useState } from 'react';
import { describeError } from '@/lib/error';
import {
  copyPath,
  downloadFile,
  isSecretName,
  joinPath,
  makeDirectory,
  parentPath,
  removePath,
  renamePath,
  saveFile,
  uploadFile,
  type FsEntry,
} from '@/hooks/files/use-files';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { DeviceSurfaceButton } from '@/ui/components/shared/permission-action';
import { EmptySurface, StatusSurface } from '@/ui/components/shared/surface-state';
import { DirectoryTree } from './directory-tree';
import { FileBreadcrumbs } from './file-breadcrumbs';
import { FileGrid } from './file-grid';
import { BulkDeleteDialog, DeleteFileDialog, NameDialog, SecretFileDialog } from './file-dialogs';
import { ExtractDialog } from './file-extract-dialog';
import { FilePreview } from './file-preview';
import { FileTable } from './file-table';
import { useFileAccess } from './permissions';
import { saveBlob } from './path';
import { getFilesStyles } from './styles';
import { useDirectory } from './use-directory';
import { useLocalMode } from '@/hooks/terminal/use-local-mode';
import { requestTerminalConfirmation } from '@/lib/terminal/confirmation';

type Dialog =
  | { kind: 'new-folder' }
  | { kind: 'rename'; entry: FsEntry }
  | { kind: 'copy'; entry: FsEntry }
  | { kind: 'delete'; entry: FsEntry }
  | { kind: 'bulk-delete' }
  | { kind: 'extract'; entry: FsEntry }
  | null;

type SecretAction = 'read' | 'download' | 'copy' | 'upload';

interface SecretPrompt {
  entry: FsEntry;
  action: SecretAction;
  files?: File[];
}

interface ProgressState {
  label: string;
  loaded: number;
  total: number;
}

export interface FilesTabProps {
  deviceId: string;
  onOpenTerminal: (path: string) => boolean;
}

export function FilesTab({ deviceId, onOpenTerminal }: FilesTabProps) {
  const styles = useStyles2(getFilesStyles);
  const access = useFileAccess();
  const [cwd, setCwd] = useState('/');
  const [dialog, setDialog] = useState<Dialog>(null);
  const [secret, setSecret] = useState<SecretPrompt | null>(null);
  const [preview, setPreview] = useState<FsEntry | null>(null);
  const [view, setView] = useState<'list' | 'grid'>('list');
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [progress, setProgress] = useState<ProgressState | null>(null);
  const [dragging, setDragging] = useState(false);
  const [treeOpen, setTreeOpen] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const confirmation = useCallback(() => requestTerminalConfirmation(deviceId), [deviceId]);
  const localMode = useLocalMode(deviceId, access.read, confirmation);
  const uploadRef = useRef<HTMLInputElement | null>(null);
  const { entries, loading, busy, listError, actionError, refreshKey, truncated, refresh, run, clearActionError } =
    useDirectory(deviceId, cwd);

  useEffect(() => {
    setSelected(new Set());
  }, [cwd]);

  useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(() => setNotice(null), 6000);
    return () => window.clearTimeout(timer);
  }, [notice]);

  const pathOf = (entry: FsEntry) => joinPath(cwd, entry.name);

  const canReadSecret = (entry: FsEntry) => {
    if (entry.secret && !access.write) {
      setNotice('Reading a secret file needs the shell write action.');
      return false;
    }

    return true;
  };

  const openEntry = (entry: FsEntry) => {
    if (entry.type === 'dir') {
      setCwd(pathOf(entry));
      return;
    }
    if (!canReadSecret(entry)) return;
    if (entry.secret) {
      setSecret({ entry, action: 'read' });
      return;
    }
    setPreview(entry);
  };

  const runDownload = (entry: FsEntry, confirmed: boolean) => {
    void run(async () => {
      const label = `Downloading ${entry.name}`;
      setProgress({ label, loaded: 0, total: entry.size });
      const options = {
        secret: confirmed,
        onProgress: (loaded: number, total: number) => setProgress({ label, loaded, total }),
      };

      try {
        let saved = false;
        try {
          saved = await saveFile(deviceId, pathOf(entry), entry.name, options);
        } catch (error) {
          if ((error as DOMException)?.name === 'AbortError') return;
        }

        if (!saved) saveBlob(entry.name, await downloadFile(deviceId, pathOf(entry), options));
      } finally {
        setProgress(null);
      }
    });
  };

  const download = (entry: FsEntry) => {
    if (!canReadSecret(entry)) return;
    if (entry.secret) {
      setSecret({ entry, action: 'download' });
      return;
    }
    runDownload(entry, false);
  };

  const uploadFiles = (files: File[], confirmed: boolean) => {
    if (files.length === 0) return;

    void run(async () => {
      try {
        for (const file of files) {
          const existing = entries.find((entry) => entry.name === file.name);
          const label = `Uploading ${file.name}`;
          setProgress({ label, loaded: 0, total: file.size });
          await uploadFile(deviceId, joinPath(cwd, file.name), file, {
            secret: confirmed || existing?.secret || isSecretName(file.name),
            expectedMtime: existing?.mtime,
            expectedSize: existing?.size,
            onProgress: (loaded: number, total: number) => setProgress({ label, loaded, total }),
          });
        }
      } finally {
        setProgress(null);
      }
    });
  };

  const onUpload = (files: File[]) => {
    if (files.length === 0) return;

    const secretFile = files
      .map((file) => ({ file, entry: entries.find((entry) => entry.name === file.name) }))
      .find((item) => item.entry?.secret || isSecretName(item.file.name));
    if (secretFile) {
      setSecret({
        entry: secretFile.entry ?? {
          name: secretFile.file.name,
          type: 'file',
          size: 0,
          mode: '',
          mtime: 0,
          secret: true,
        },
        action: 'upload',
        files,
      });
      return;
    }

    uploadFiles(files, false);
  };

  const copyEntry = (entry: FsEntry) => {
    if (entry.secret) {
      setSecret({ entry, action: 'copy' });
      return;
    }
    setDialog({ kind: 'copy', entry });
  };

  const createFolder = async (name: string) => {
    if (await run(() => makeDirectory(deviceId, joinPath(cwd, name)))) setDialog(null);
  };

  const renameEntry = async (entry: FsEntry, name: string) => {
    if (name === entry.name) {
      setDialog(null);
      return;
    }
    const ok = await run(() =>
      renamePath(deviceId, pathOf(entry), joinPath(cwd, name), {
        expectedMtime: entry.mtime,
        expectedSize: entry.size,
      }),
    );
    if (ok) setDialog(null);
  };

  const copyEntryAs = async (entry: FsEntry, name: string) => {
    const ok = await run(() =>
      copyPath(deviceId, pathOf(entry), joinPath(cwd, name), false, entry.secret),
    );
    if (ok) setDialog(null);
  };

  const deleteEntry = async (entry: FsEntry) => {
    const ok = await run(() => removePath(deviceId, pathOf(entry), entry.type === 'dir'));
    if (ok) setDialog(null);
  };

  const deleteSelected = async () => {
    const targets = entries.filter((entry) => selected.has(entry.name));
    const ok = await run(async () => {
      for (const entry of targets) {
        await removePath(deviceId, pathOf(entry), entry.type === 'dir');
      }
    });
    if (ok) {
      setSelected(new Set());
      setDialog(null);
    }
  };

  const downloadSelected = () => {
    const targets = entries.filter((entry) => selected.has(entry.name) && entry.type !== 'dir');
    if (targets.some((entry) => entry.secret)) {
      setNotice('Secret files must be downloaded one at a time.');
      return;
    }

    void run(async () => {
      for (const entry of targets) {
        saveBlob(entry.name, await downloadFile(deviceId, pathOf(entry)));
      }
    });
  };

  const toggle = (name: string) => {
    setSelected((current) => {
      const next = new Set(current);
      if (next.has(name)) next.delete(name);
      else next.add(name);
      return next;
    });
  };

  const toggleAll = () => {
    setSelected((current) =>
      current.size === entries.length ? new Set() : new Set(entries.map((entry) => entry.name)),
    );
  };

  const openTerminal = (path: string) => {
    if (!onOpenTerminal(path)) setNotice('Open the Session tab and start a shell first.');
  };

  const confirmSecret = () => {
    if (!secret) return;
    const prompt = secret;
    setSecret(null);

    if (prompt.action === 'read') setPreview(prompt.entry);
    if (prompt.action === 'download') runDownload(prompt.entry, true);
    if (prompt.action === 'copy') setDialog({ kind: 'copy', entry: prompt.entry });
    if (prompt.action === 'upload' && prompt.files) uploadFiles(prompt.files, true);
  };

  const hasEntries = entries.length > 0;
  const progressPercent = progress && progress.total > 0 ? Math.min(100, Math.round((progress.loaded / progress.total) * 100)) : 0;

  return (
    <div className={styles.layout}>
      {treeOpen ? <div className={styles.treeBackdrop} onClick={() => setTreeOpen(false)} /> : null}
      <div className={cx(styles.treeSheet, treeOpen && styles.treeSheetOpen)}>
        <DirectoryTree
          deviceId={deviceId}
          activePath={cwd}
          refreshKey={refreshKey}
          onOpen={(path) => {
            setCwd(path);
            setTreeOpen(false);
          }}
        />
      </div>

      <section
        className={cx(styles.main, styles.mainRelative)}
        onDragOver={(event) => {
          event.preventDefault();
          setDragging(true);
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={(event) => {
          event.preventDefault();
          setDragging(false);
          onUpload(Array.from(event.dataTransfer.files));
        }}
      >
        <div className={styles.bar}>
          <Button
            size="sm"
            variant="secondary"
            icon="arrow-up"
            onClick={() => setCwd(parentPath(cwd))}
            disabled={cwd === '/'}
          >
            Up
          </Button>
          <Button
            size="sm"
            variant="secondary"
            icon="folder"
            className={styles.mobileBrowse}
            onClick={() => setTreeOpen(true)}
          >
            Browse
          </Button>
          <FileBreadcrumbs path={cwd} onNavigate={setCwd} />
          <span className={styles.spacer} />
          {localMode === 'local' ? <span className={styles.localBadge}>local</span> : null}
          <span className={styles.viewToggle} role="group" aria-label="File layout">
            <IconButton
              name="list"
              size="sm"
              variant="secondary"
              fill={view === 'list' ? 'solid' : 'text'}
              aria-label="List view"
              aria-pressed={view === 'list'}
              onClick={() => setView('list')}
            />
            <IconButton
              name="layout-grid"
              size="sm"
              variant="secondary"
              fill={view === 'grid' ? 'solid' : 'text'}
              aria-label="Icon view"
              aria-pressed={view === 'grid'}
              onClick={() => setView('grid')}
            />
          </span>
          <Button size="sm" variant="secondary" icon="terminal" onClick={() => openTerminal(cwd)}>
            Open in terminal
          </Button>
          <Button size="sm" variant="secondary" icon="refresh-cw" onClick={() => void refresh()} disabled={loading || busy}>
            Refresh
          </Button>
          <DeviceSurfaceButton surface="terminal" level="write" size="sm" variant="secondary" icon="folder" onClick={() => setDialog({ kind: 'new-folder' })} disabled={busy}>
            New folder
          </DeviceSurfaceButton>
          <DeviceSurfaceButton surface="terminal" level="write" size="sm" variant="primary" icon="upload" onClick={() => uploadRef.current?.click()} disabled={busy}>
            Upload
          </DeviceSurfaceButton>
          <input
            ref={uploadRef}
            type="file"
            hidden
            multiple
            onChange={(event) => {
              onUpload(Array.from(event.target.files ?? []));
              event.target.value = '';
            }}
          />
        </div>

        {selected.size > 0 ? (
          <div className={styles.bulkBar}>
            <span>{selected.size} selected</span>
            <span className={styles.spacer} />
            <Button size="sm" variant="secondary" icon="download" onClick={downloadSelected} disabled={busy}>
              Download
            </Button>
            <DeviceSurfaceButton surface="terminal" level="delete" size="sm" variant="destructive" icon="trash" onClick={() => setDialog({ kind: 'bulk-delete' })} disabled={busy}>
              Delete
            </DeviceSurfaceButton>
            <Button size="sm" variant="secondary" fill="text" onClick={() => setSelected(new Set())}>
              Clear
            </Button>
          </div>
        ) : null}

        {notice ? (
          <div className={styles.notice} role="status">
            {notice}
          </div>
        ) : null}

        {truncated ? (
          <div className={styles.notice} role="status">
            Showing the first 4096 entries. Open a subfolder or use the shell to see the rest.
          </div>
        ) : null}

        {progress ? (
          <div className={styles.progress} role="status">
            <span>{progress.label}</span>
            <span className={styles.progressBar}>
              <span className={styles.progressFill} style={{ width: `${progressPercent}%` }} />
            </span>
            <span>{progressPercent}%</span>
          </div>
        ) : null}

        {actionError ? (
          <StatusSurface
            icon="alert-triangle"
            tone="error"
            title="The last action failed"
            detail={describeError(actionError)}
            actions={
              <Button variant="secondary" size="sm" onClick={clearActionError}>
                Dismiss
              </Button>
            }
          />
        ) : null}

        {listError ? (
          <ApiErrorSurface title="Could not read this folder" error={listError} onRetry={() => void refresh()} />
        ) : null}

        {!listError && loading && !hasEntries ? <LoadingPlaceholder text="Reading the folder…" /> : null}

        {!listError && !loading && !hasEntries ? (
          <EmptySurface
            illustration="browse"
            title="This folder is empty"
            detail={
              access.write
                ? 'Upload a file or create a folder to put something here. The shell sees the same container filesystem.'
                : 'The shell sees the same container filesystem. Your role can read this folder but not add to it.'
            }
          />
        ) : null}

        {!listError && hasEntries ? (
          view === 'grid' ? (
            <FileGrid
              entries={entries}
              access={access}
              busy={busy}
              selected={selected}
              onToggle={toggle}
              onOpen={openEntry}
              onDownload={download}
              onRename={(entry) => setDialog({ kind: 'rename', entry })}
              onDelete={(entry) => setDialog({ kind: 'delete', entry })}
              onCopy={copyEntry}
              onOpenTerminal={(entry) => openTerminal(pathOf(entry))}
              onExtract={(entry) => setDialog({ kind: 'extract', entry })}
            />
          ) : (
            <FileTable
              entries={entries}
              access={access}
              busy={busy}
              selected={selected}
              onToggle={toggle}
              onToggleAll={toggleAll}
              onOpen={openEntry}
              onDownload={download}
              onRename={(entry) => setDialog({ kind: 'rename', entry })}
              onDelete={(entry) => setDialog({ kind: 'delete', entry })}
              onCopy={copyEntry}
              onOpenTerminal={(entry) => openTerminal(pathOf(entry))}
              onUp={() => setCwd(parentPath(cwd))}
              onExtract={(entry) => setDialog({ kind: 'extract', entry })}
            />
          )
        ) : null}

        {dragging ? <div className={styles.dropOverlay}>Drop files to upload</div> : null}
      </section>

      <NameDialog
        isOpen={dialog?.kind === 'new-folder'}
        title="New folder"
        label="Folder name"
        confirmText="Create"
        busy={busy}
        onCancel={() => setDialog(null)}
        onSubmit={(name) => void createFolder(name)}
      />

      <NameDialog
        isOpen={dialog?.kind === 'rename'}
        title="Rename"
        label="New name"
        confirmText="Rename"
        initialValue={dialog?.kind === 'rename' ? dialog.entry.name : ''}
        busy={busy}
        onCancel={() => setDialog(null)}
        onSubmit={(name) => {
          if (dialog?.kind === 'rename') void renameEntry(dialog.entry, name);
        }}
      />

      <NameDialog
        isOpen={dialog?.kind === 'copy'}
        title="Copy"
        label="Copy name"
        confirmText="Copy"
        initialValue={dialog?.kind === 'copy' ? `${dialog.entry.name}.copy` : ''}
        busy={busy}
        onCancel={() => setDialog(null)}
        onSubmit={(name) => {
          if (dialog?.kind === 'copy') void copyEntryAs(dialog.entry, name);
        }}
      />

      <DeleteFileDialog
        isOpen={dialog?.kind === 'delete'}
        name={dialog?.kind === 'delete' ? dialog.entry.name : ''}
        isDirectory={dialog?.kind === 'delete' && dialog.entry.type === 'dir'}
        busy={busy}
        onCancel={() => setDialog(null)}
        onConfirm={() => {
          if (dialog?.kind === 'delete') void deleteEntry(dialog.entry);
        }}
      />

      <BulkDeleteDialog
        isOpen={dialog?.kind === 'bulk-delete'}
        count={selected.size}
        busy={busy}
        onCancel={() => setDialog(null)}
        onConfirm={() => void deleteSelected()}
      />

      <SecretFileDialog
        isOpen={secret !== null}
        name={secret?.entry.name ?? ''}
        action={secret?.action ?? 'read'}
        busy={busy}
        onCancel={() => setSecret(null)}
        onConfirm={confirmSecret}
      />

      <ExtractDialog
        isOpen={dialog?.kind === 'extract'}
        deviceId={deviceId}
        cwd={cwd}
        entry={dialog?.kind === 'extract' ? dialog.entry : null}
        onCancel={() => setDialog(null)}
        onDone={() => {
          setDialog(null);
          void refresh();
        }}
      />

      {preview ? (
        <FilePreview
          deviceId={deviceId}
          cwd={cwd}
          entry={preview}
          secret={preview.secret}
          onClose={() => setPreview(null)}
          onExtracted={() => void refresh()}
        />
      ) : null}
    </div>
  );
}
