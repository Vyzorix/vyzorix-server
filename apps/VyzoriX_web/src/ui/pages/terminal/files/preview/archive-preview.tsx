import { Button, LoadingPlaceholder, useStyles2 } from '@vyzorix/ui';
import { useEffect, useState } from 'react';
import { describeError } from '@/lib/error';
import { readArchive, type ArchiveContents } from '@/lib/terminal/archive';
import { downloadFile } from '@/hooks/files/use-files';
import { StatusSurface } from '@/ui/components/shared/surface-state';
import { formatSize } from '../path';
import { getPreviewStyles } from './styles';

export const MAX_ARCHIVE_PREVIEW_BYTES = 48 * 1024 * 1024;
const MAX_ROWS = 500;

type State =
  | { status: 'loading' }
  | { status: 'ready'; contents: ArchiveContents }
  | { status: 'error'; message: string };

export interface ArchivePreviewProps {
  deviceId: string;
  path: string;
  name: string;
  secret?: boolean;
  onExtract: () => void;
  fullscreen?: boolean;
}

export function ArchivePreview({ deviceId, path, name, secret = false, onExtract, fullscreen = false }: ArchivePreviewProps) {
  const styles = useStyles2(getPreviewStyles);
  const [state, setState] = useState<State>({ status: 'loading' });

  useEffect(() => {
    let cancelled = false;
    setState({ status: 'loading' });

    void downloadFile(deviceId, path, { secret })
      .then(async (blob) => {
        if (blob.size > MAX_ARCHIVE_PREVIEW_BYTES) {
          throw new Error(`This archive is ${formatSize(blob.size)}; the in-browser reader is limited to ${formatSize(MAX_ARCHIVE_PREVIEW_BYTES)}.`);
        }
        const contents = await readArchive(name, new Uint8Array(await blob.arrayBuffer()));
        if (!cancelled) setState({ status: 'ready', contents });
      })
      .catch((error: unknown) => {
        if (!cancelled) setState({ status: 'error', message: describeError(error) });
      });

    return () => {
      cancelled = true;
    };
  }, [deviceId, path, name, secret]);

  if (state.status === 'loading') return <LoadingPlaceholder text="Reading the archive…" />;
  if (state.status === 'error') {
    return <StatusSurface icon="alert-triangle" tone="error" title="Could not read the archive" detail={state.message} />;
  }

  const shown = state.contents.entries.slice(0, MAX_ROWS);

  return (
    <>
      <div className={styles.viewport} style={fullscreen ? { height: 'calc(100dvh - 230px)' } : undefined}>
        <div style={{ padding: '6px 0' }}>
          {shown.map((entry) => (
            <div key={entry.path} className={styles.hexRow} style={{ height: 22, lineHeight: '22px' }}>
              <span className={styles.hexOffset} style={{ flexBasis: 64 }}>
                {entry.isDir ? 'dir' : 'file'}
              </span>
              <span className={styles.hexBytes} style={{ flex: 1 }}>
                {entry.path}
              </span>
              <span className={styles.hexAscii}>{entry.isDir ? '—' : formatSize(entry.size)}</span>
            </div>
          ))}
        </div>
      </div>
      <p className={styles.note}>
        {state.contents.entries.length} entries · {formatSize(state.contents.totalBytes)} unpacked
        {state.contents.entries.length > MAX_ROWS ? ` · showing the first ${MAX_ROWS}` : ''}
      </p>
      <div style={{ display: 'flex', justifyContent: 'flex-end', marginTop: 8 }}>
        <Button variant="primary" size="sm" icon="package" onClick={onExtract}>
          Extract…
        </Button>
      </div>
    </>
  );
}
