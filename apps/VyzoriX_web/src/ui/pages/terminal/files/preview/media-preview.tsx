import { Button, LoadingPlaceholder, useStyles2 } from '@vyzorix/ui';
import { useEffect, useState } from 'react';
import { describeError } from '@/lib/error';
import { downloadFile } from '@/hooks/files/use-files';
import { mimeForName } from '@/lib/terminal/file-kind';
import { StatusSurface } from '@/ui/components/shared/surface-state';
import { saveBlob } from '../path';
import { getPreviewStyles } from './styles';

export const MAX_MEDIA_BYTES = 64 * 1024 * 1024;

type MediaKind = 'image' | 'video' | 'audio' | 'pdf';

type State =
  | { status: 'idle' }
  | { status: 'loading' }
  | { status: 'ready'; url: string; size: number }
  | { status: 'error'; message: string };

export interface MediaPreviewProps {
  deviceId: string;
  path: string;
  name: string;
  kind: MediaKind;
  size: number;
  secret?: boolean;
  fullscreen?: boolean;
}

export function MediaPreview({ deviceId, path, name, kind, size, secret = false, fullscreen = false }: MediaPreviewProps) {
  const styles = useStyles2(getPreviewStyles);
  const [forced, setForced] = useState(false);
  const [failed, setFailed] = useState(false);
  const [state, setState] = useState<State>({ status: 'idle' });

  const tooLarge = size > MAX_MEDIA_BYTES && !forced;

  useEffect(() => {
    if (tooLarge) return;

    let cancelled = false;
    let objectUrl: string | null = null;
    setState({ status: 'loading' });
    setFailed(false);

    void downloadFile(deviceId, path, { secret })
      .then((blob) => {
        if (cancelled) return;
        const typed = blob.type ? blob : new Blob([blob], { type: mimeForName(name) });
        objectUrl = URL.createObjectURL(typed);
        setState({ status: 'ready', url: objectUrl, size: typed.size });
      })
      .catch((error: unknown) => {
        if (!cancelled) setState({ status: 'error', message: describeError(error) });
      });

    return () => {
      cancelled = true;
      if (objectUrl) URL.revokeObjectURL(objectUrl);
    };
  }, [deviceId, path, name, tooLarge, secret]);

  const download = () => {
    void downloadFile(deviceId, path, { secret }).then((blob) => saveBlob(name, blob));
  };

  if (tooLarge) {
    return (
      <StatusSurface
        icon="alert-triangle"
        tone="warning"
        title="This file is large"
        detail={`${name} is ${Math.round(size / 1024 / 1024)} MB. Loading it into the browser may use a lot of memory. Download it instead, or load it here.`}
        actions={
          <>
            <Button variant="primary" size="sm" onClick={() => setForced(true)}>
              Load anyway
            </Button>
            <Button variant="secondary" size="sm" icon="download" onClick={download}>
              Download
            </Button>
          </>
        }
      />
    );
  }

  if (state.status === 'loading' || state.status === 'idle') {
    return <LoadingPlaceholder text="Loading the file…" />;
  }

  if (state.status === 'error') {
    return <StatusSurface icon="alert-triangle" tone="error" title="Could not load the file" detail={state.message} />;
  }

  if (failed) {
    return (
      <StatusSurface
        icon="alert-triangle"
        tone="warning"
        title="This browser cannot show this format"
        detail={`${name} loaded, but the browser has no decoder for it. Download the file to open it in another app.`}
        actions={
          <Button variant="secondary" size="sm" icon="download" onClick={download}>
            Download
          </Button>
        }
      />
    );
  }

  return (
    <div className={styles.mediaWrap}>
      {kind === 'image' ? (
        <img
          src={state.url}
          alt={name}
          className={styles.image}
          style={fullscreen ? { maxHeight: 'calc(100dvh - 220px)' } : undefined}
          onError={() => setFailed(true)}
        />
      ) : null}
      {kind === 'video' ? (
        <video
          src={state.url}
          controls
          className={styles.video}
          style={fullscreen ? { maxHeight: 'calc(100dvh - 220px)' } : undefined}
          onError={() => setFailed(true)}
        />
      ) : null}
      {kind === 'audio' ? (
        <audio src={state.url} controls className={styles.audio} onError={() => setFailed(true)} />
      ) : null}
      {kind === 'pdf' ? (
        <iframe
          src={state.url}
          title={name}
          className={styles.frame}
          style={fullscreen ? { height: 'calc(100dvh - 210px)' } : undefined}
        />
      ) : null}
      <span className={styles.note}>
        {name} · {Math.max(1, Math.round(state.size / 1024))} KB · served from the device container
      </span>
    </div>
  );
}
