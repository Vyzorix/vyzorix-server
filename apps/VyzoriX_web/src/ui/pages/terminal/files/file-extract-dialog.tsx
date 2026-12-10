import { css } from '@emotion/css';
import { Alert, Button, Field, Input, LoadingPlaceholder, Modal, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useCallback, useEffect, useRef, useState } from 'react';
import { describeError } from '@/lib/error';
import { archiveBaseName, readArchive, type ArchiveContents } from '@/lib/terminal/archive';
import { downloadFile, joinPath, makeDirectory, uploadFile, type FsEntry } from '@/hooks/files/use-files';
import { formatSize } from './path';

export const MAX_ARCHIVE_BYTES = 48 * 1024 * 1024;
export const MAX_UNCOMPRESSED_BYTES = 256 * 1024 * 1024;

type Phase =
  | { status: 'reading' }
  | { status: 'ready'; contents: ArchiveContents }
  | { status: 'extracting'; contents: ArchiveContents; done: number; total: number }
  | { status: 'done'; files: number }
  | { status: 'error'; message: string };

export interface ExtractDialogProps {
  isOpen: boolean;
  deviceId: string;
  cwd: string;
  entry: FsEntry | null;
  secret?: boolean;
  onCancel: () => void;
  onDone: () => void;
}

function parentOf(path: string): string {
  const index = path.lastIndexOf('/');
  return index <= 0 ? '' : path.slice(0, index);
}

export function ExtractDialog({ isOpen, deviceId, cwd, entry, secret = false, onCancel, onDone }: ExtractDialogProps) {
  const styles = useStyles2(getStyles);
  const [destination, setDestination] = useState('');
  const [phase, setPhase] = useState<Phase>({ status: 'reading' });
  const cancelled = useRef(false);
  const name = entry?.name ?? '';
  const path = entry ? joinPath(cwd, entry.name) : '';

  useEffect(() => {
    if (!isOpen || !entry) return;

    cancelled.current = false;
    setPhase({ status: 'reading' });
    setDestination(joinPath(cwd, archiveBaseName(entry.name) || 'extracted'));

    void downloadFile(deviceId, path, { secret })
      .then(async (blob) => {
        if (blob.size > MAX_ARCHIVE_BYTES) {
          throw new Error(
            `This archive is ${formatSize(blob.size)}. The in-browser extractor is limited to ${formatSize(MAX_ARCHIVE_BYTES)}.`,
          );
        }
        const contents = await readArchive(entry.name, new Uint8Array(await blob.arrayBuffer()));
        if (contents.totalBytes > MAX_UNCOMPRESSED_BYTES) {
          throw new Error(
            `The archive expands to ${formatSize(contents.totalBytes)}. The in-browser extractor is limited to ${formatSize(MAX_UNCOMPRESSED_BYTES)}.`,
          );
        }
        if (!cancelled.current) setPhase({ status: 'ready', contents });
      })
      .catch((error: unknown) => {
        if (!cancelled.current) setPhase({ status: 'error', message: describeError(error) });
      });

    return () => {
      cancelled.current = true;
    };
  }, [isOpen, deviceId, path, entry, cwd, secret]);

  const extract = useCallback(async () => {
    if (phase.status !== 'ready') return;
    const { contents } = phase;
    const root = `/${destination.trim().replace(/^\/+/, '').replace(/\/+$/, '')}`;

    if (root.split('/').includes('..')) {
      setPhase({ status: 'error', message: 'The destination folder cannot contain "..".' });
      return;
    }

    const files = contents.entries.filter((item) => !item.isDir);
    setPhase({ status: 'extracting', contents, done: 0, total: files.length });

    try {
      for (const item of contents.entries) {
        if (cancelled.current) return;
        const target = joinPath(root, item.path);
        if (item.isDir) {
          await makeDirectory(deviceId, target);
          continue;
        }

        const parent = parentOf(target);
        if (parent) await makeDirectory(deviceId, parent);

        const data = item.data ?? new Uint8Array();
        const file = new File([data as unknown as BlobPart], item.path.split('/').pop() ?? 'file');
        await uploadFile(deviceId, target, file);
        setPhase((current) =>
          current.status === 'extracting' ? { ...current, done: current.done + 1 } : current,
        );
      }

      setPhase({ status: 'done', files: files.length });
      onDone();
    } catch (error) {
      setPhase({ status: 'error', message: describeError(error) });
    }
  }, [phase, destination, deviceId, onDone]);

  const close = () => {
    cancelled.current = true;
    onCancel();
  };

  return (
    <Modal title={`Extract ${name}`} isOpen={isOpen} onDismiss={close} width={560}>
      <div className={styles.form}>
        {phase.status === 'reading' ? <LoadingPlaceholder text="Reading the archive…" /> : null}

        {phase.status === 'error' ? (
          <Alert severity="error" title="Could not extract the archive">
            {phase.message}
          </Alert>
        ) : null}

        {phase.status === 'ready' ? (
          <>
            <Alert severity="info" title={`${phase.contents.entries.length} entries · ${formatSize(phase.contents.totalBytes)} unpacked`}>
              Files are written into the container filesystem. An existing file with the same path is replaced.
            </Alert>
            <Field label="Destination folder" description="The folder is created if it does not exist.">
              <Input value={destination} onChange={(event) => setDestination(event.target.value)} aria-label="Destination folder" />
            </Field>
          </>
        ) : null}

        {phase.status === 'extracting' ? (
          <Alert severity="info" title="Extracting">
            {phase.done} of {phase.total} files written.
          </Alert>
        ) : null}

        {phase.status === 'done' ? (
          <Alert severity="success" title="Extraction complete">
            {phase.files} files were written to {destination}.
          </Alert>
        ) : null}

        <div className={styles.actions}>
          <Button type="button" variant="secondary" fill="text" onClick={close}>
            {phase.status === 'done' ? 'Close' : 'Cancel'}
          </Button>
          {phase.status === 'ready' ? (
            <Button type="button" variant="primary" icon="package" onClick={() => void extract()}>
              Extract
            </Button>
          ) : null}
          {phase.status === 'extracting' ? (
            <Button type="button" variant="secondary" onClick={close}>
              Stop
            </Button>
          ) : null}
        </div>
      </div>
    </Modal>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  form: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  actions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1) }),
});
