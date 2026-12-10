import { IconButton, LoadingPlaceholder, Modal } from '@vyzorix/ui';
import { useEffect, useState } from 'react';
import { kindForName, isMediaKind } from '@/lib/terminal/file-kind';
import { joinPath, looksBinary, readBytes, type FsEntry } from '@/hooks/files/use-files';
import { ArchivePreview } from './preview/archive-preview';
import { CodePreview } from './preview/code-preview';
import { HexPreview } from './preview/hex-preview';
import { MediaPreview } from './preview/media-preview';
import { ExtractDialog } from './file-extract-dialog';
import { FileTypeIcon } from './file-icon';

type Resolved = 'code' | 'hex' | 'image' | 'video' | 'audio' | 'pdf' | 'archive';

export interface FilePreviewProps {
  deviceId: string;
  cwd: string;
  entry: FsEntry;
  secret: boolean;
  onClose: () => void;
  onExtracted: () => void;
}

export function FilePreview({ deviceId, cwd, entry, secret, onClose, onExtracted }: FilePreviewProps) {
  const path = joinPath(cwd, entry.name);
  const [resolved, setResolved] = useState<Resolved | null>(null);
  const [extracting, setExtracting] = useState(false);
  const [fullscreen, setFullscreen] = useState(false);

  useEffect(() => {
    setFullscreen(false);
    const kind = kindForName(entry.name);
    if (isMediaKind(kind)) {
      setResolved(kind as Resolved);
      return;
    }
    if (kind === 'archive') {
      setResolved('archive');
      return;
    }
    if (kind === 'binary') {
      setResolved('hex');
      return;
    }
    if (kind === 'code' || kind === 'text' || kind === 'log') {
      setResolved('code');
      return;
    }

    let cancelled = false;
    setResolved(null);
    void readBytes(deviceId, path, 8192, secret)
      .then(({ bytes }) => {
        if (!cancelled) setResolved(looksBinary(bytes) ? 'hex' : 'code');
      })
      .catch(() => {
        if (!cancelled) setResolved('hex');
      });

    return () => {
      cancelled = true;
    };
  }, [deviceId, path, entry.name, secret]);

  return (
    <>
      <Modal
        title={entry.name}
        isOpen
        onDismiss={onClose}
        width={resolved === 'image' || resolved === 'video' ? 960 : 880}
        fullscreen={fullscreen}
        headerActions={
          <>
            <FileTypeIcon name={entry.name} size="md" />
            <IconButton
              name={fullscreen ? 'minimize' : 'maximize'}
              size="sm"
              fill="text"
              aria-label={fullscreen ? 'Exit full screen' : 'Full screen'}
              onClick={() => setFullscreen((value) => !value)}
            />
          </>
        }
      >
        {resolved === null ? <LoadingPlaceholder text="Detecting the file type…" /> : null}
        {resolved === 'code' ? (
          <CodePreview deviceId={deviceId} path={path} name={entry.name} secret={secret} fullscreen={fullscreen} />
        ) : null}
        {resolved === 'hex' ? (
          <HexPreview deviceId={deviceId} path={path} name={entry.name} secret={secret} fullscreen={fullscreen} />
        ) : null}
        {resolved === 'image' || resolved === 'video' || resolved === 'audio' || resolved === 'pdf' ? (
          <MediaPreview
            deviceId={deviceId}
            path={path}
            name={entry.name}
            kind={resolved}
            size={entry.size}
            secret={secret}
            fullscreen={fullscreen}
          />
        ) : null}
        {resolved === 'archive' ? (
          <ArchivePreview
            deviceId={deviceId}
            path={path}
            name={entry.name}
            secret={secret}
            onExtract={() => setExtracting(true)}
            fullscreen={fullscreen}
          />
        ) : null}
      </Modal>

      <ExtractDialog
        isOpen={extracting}
        deviceId={deviceId}
        cwd={cwd}
        entry={entry}
        secret={secret}
        onCancel={() => setExtracting(false)}
        onDone={() => {
          setExtracting(false);
          onExtracted();
          onClose();
        }}
      />
    </>
  );
}
