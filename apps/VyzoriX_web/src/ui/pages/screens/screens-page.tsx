import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type PointerEvent as ReactPointerEvent,
} from 'react';
import { css } from '@emotion/css';
import { Button, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useLocalMode } from '@/hooks/terminal/use-local-mode';
import { useLauncherApps, type LauncherApp } from '@/hooks/screens/use-launcher';
import { annexbToAvcc, avcDescription, encodeScreenInput, isKeyFrame } from '@/lib/screens/frames';
import {
  useScreenSocket,
  type ScreenControl,
  type ScreenSocket,
} from '@/lib/screens/use-screen-socket';
import { notifyError } from '@/stores/toast-store';
import { DocHint } from '@/ui/components/shared/doc-hint';
import { DOCS_LAUNCHER } from '@/lib/docs';
import { StatusSurface } from '@/ui/components/shared/surface-state';

export interface ScreensPageProps {
  imei: string | null;
  initialPackage: string | null;
}

type Decoder = {
  configure: (config: unknown) => void;
  decode: (chunk: unknown) => void;
  close: () => void;
};

const VideoDecoderCtor = (
  globalThis as unknown as { VideoDecoder?: new (init: unknown) => Decoder }
).VideoDecoder;
const EncodedVideoChunkCtor = (
  globalThis as unknown as { EncodedVideoChunk?: new (init: unknown) => unknown }
).EncodedVideoChunk;

export function ScreensPage({ imei, initialPackage }: ScreensPageProps) {
  const styles = useStyles2(getStyles);
  const mode = useLocalMode(imei, true);
  const apps = useLauncherApps(imei, mode === 'local', '', 'all');
  const handlers = useRef(new Map<string, (bytes: Uint8Array) => void>());
  const configs = useRef(new Map<string, { csd0: Uint8Array; csd1: Uint8Array }>());

  const registerVideo = useCallback((screenId: string, handler: (bytes: Uint8Array) => void) => {
    handlers.current.set(screenId, handler);

    return () => handlers.current.delete(screenId);
  }, []);

  const onVideo = useCallback((screenId: string, bytes: Uint8Array) => {
    handlers.current.get(screenId)?.(bytes);
  }, []);

  const onConfig = useCallback((screenId: string, csd0: Uint8Array, csd1: Uint8Array) => {
    configs.current.set(screenId, { csd0, csd1 });
  }, []);

  const onControl = useCallback((message: ScreenControl) => {
    if (message.type === 'screens_error') {
      notifyError(
        `${message.code ?? 'screens_error'}: ${message.detail ?? 'the device refused the screen'}`,
      );
    }
  }, []);

  const socket = useScreenSocket({
    deviceId: imei,
    enabled: mode === 'local',
    onVideo,
    onConfig,
    onControl,
  });

  if (!imei) {
    return (
      <StatusSurface
        illustration="resources"
        tone="warning"
        title="Choose a device"
        detail="Open the screens from a device's Launcher, or add ?imei= to the URL."
      />
    );
  }

  if (mode !== 'local') {
    return (
      <StatusSurface
        illustration="resources"
        tone="progress"
        title="Local mode is required"
        detail="Screen video never leaves the phone's loopback port. Open this device from the same machine."
      />
    );
  }

  const packageOptions = apps.data?.packages ?? [];

  return (
    <div className={styles.page}>
      <header className={styles.header}>
        <div>
          <h1 className={styles.title}>Screens</h1>
          <p className={styles.subtitle}>
            Two apps, two virtual displays.{' '}
            {socket.state === 'open' ? 'Connected.' : `${socket.state}…`}
            {socket.error ? ` ${socket.error}` : ''}
          </p>
        </div>
      </header>

      <DocHint
        href={DOCS_LAUNCHER}
        label="Read the virtual screens guide"
        newUser="New here? A virtual screen is a second display on the phone. Pick an app in each pane and press Start; the video stays on this machine."
        returning={[
          'Welcome back. Pick an app in each pane and press Start.',
          'Two panes, two apps. Tap a pane to control it.',
        ]}
        familiar={['Reference: pick an app per pane, Start, tap to control, Close to free it.']}
      >
        Two apps, two virtual displays. Video stays on this machine.
      </DocHint>

      <div className={styles.grid}>
        <ScreenPane
          screenId="s1"
          label="Screen 1"
          apps={packageOptions}
          initialPackage={initialPackage}
          socket={socket}
          registerVideo={registerVideo}
          configs={configs}
        />
        <ScreenPane
          screenId="s2"
          label="Screen 2"
          apps={packageOptions}
          initialPackage={null}
          socket={socket}
          registerVideo={registerVideo}
          configs={configs}
        />
      </div>
    </div>
  );
}

interface ScreenPaneProps {
  screenId: string;
  label: string;
  apps: LauncherApp[];
  initialPackage: string | null;
  socket: ScreenSocket;
  registerVideo: (screenId: string, handler: (bytes: Uint8Array) => void) => () => void;
  configs: { current: Map<string, { csd0: Uint8Array; csd1: Uint8Array }> };
}

function ScreenPane({
  screenId,
  label,
  apps,
  initialPackage,
  socket,
  registerVideo,
  configs,
}: ScreenPaneProps) {
  const styles = useStyles2(getStyles);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const decoderRef = useRef<Decoder | null>(null);
  const timestampRef = useRef(0);
  const useAvccRef = useRef(false);
  const [selected, setSelected] = useState(initialPackage ?? '');
  const [running, setRunning] = useState(false);
  const [status, setStatus] = useState('Idle');

  useEffect(() => {
    if (initialPackage) setSelected(initialPackage);
  }, [initialPackage]);

  const ensureDecoder = useCallback((): Decoder | null => {
    if (decoderRef.current) return decoderRef.current;
    if (!VideoDecoderCtor || !EncodedVideoChunkCtor) {
      setStatus('WebCodecs is not available in this browser');

      return null;
    }

    const config = configs.current.get(screenId);
    const description = config ? avcDescription(config.csd0, config.csd1) : new Uint8Array(0);
    const useAvcc = description.length > 0;
    useAvccRef.current = useAvcc;

    const decoder = new VideoDecoderCtor({
      output: (frame: unknown) => {
        const canvas = canvasRef.current;
        const context = canvas?.getContext('2d');
        if (canvas && context) {
          context.drawImage(frame as CanvasImageSource, 0, 0, canvas.width, canvas.height);
        }
        (frame as { close?: () => void }).close?.();
      },
      error: (error: unknown) => setStatus(String(error)),
    });
    decoder.configure({
      codec: 'avc1.42E01E',
      optimizeForLatency: true,
      ...(useAvcc ? { description } : {}),
    });
    decoderRef.current = decoder;

    return decoder;
  }, [configs, screenId]);

  useEffect(
    () =>
      registerVideo(screenId, (bytes) => {
        const decoder = ensureDecoder();
        if (!decoder) return;
        decoder.decode(
          new EncodedVideoChunkCtor!({
            type: isKeyFrame(bytes) ? 'key' : 'delta',
            timestamp: timestampRef.current++,
            data: useAvccRef.current ? annexbToAvcc(bytes) : bytes,
          }),
        );
        setStatus(`Live · ${timestampRef.current} frames`);
      }),
    [ensureDecoder, registerVideo, screenId],
  );

  useEffect(
    () => () => {
      decoderRef.current?.close();
      decoderRef.current = null;
    },
    [],
  );

  const start = () => {
    if (!selected) {
      setStatus('Choose an app first');

      return;
    }

    socket.openScreen({ screenId, packageName: selected });
    setRunning(true);
    setStatus('Starting…');
  };

  const stop = () => {
    socket.closeScreen(screenId);
    decoderRef.current?.close();
    decoderRef.current = null;
    setRunning(false);
    setStatus('Closed');
  };

  const tap = (event: ReactPointerEvent<HTMLCanvasElement>) => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const rect = canvas.getBoundingClientRect();
    const x = Math.round(((event.clientX - rect.left) / rect.width) * 65535);
    const y = Math.round(((event.clientY - rect.top) / rect.height) * 65535);
    socket.sendInput(screenId, encodeScreenInput(screenId, 1, x, y));
  };

  return (
    <section className={styles.pane}>
      <header className={styles.paneHeader}>
        <strong>{label}</strong>
        <select
          className={styles.select}
          value={selected}
          onChange={(event) => setSelected(event.target.value)}
          disabled={running}
        >
          <option value="">Choose an app…</option>
          {apps.map((app) => (
            <option key={app.packageName} value={app.packageName}>
              {app.label || app.packageName}
            </option>
          ))}
        </select>
        {running ? (
          <Button size="sm" variant="secondary" onClick={stop}>
            Close
          </Button>
        ) : (
          <Button size="sm" variant="primary" onClick={start} disabled={socket.state !== 'open'}>
            Start
          </Button>
        )}
      </header>
      <canvas
        ref={canvasRef}
        width={720}
        height={1280}
        className={styles.canvas}
        onPointerDown={tap}
      />
      <footer className={styles.status}>{status}</footer>
    </section>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  page: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2), padding: theme.spacing(2) }),
  header: css({ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }),
  title: css({ margin: 0, fontSize: 20 }),
  subtitle: css({ margin: 0, color: theme.colors.text.secondary, fontSize: 13 }),
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(320px, 1fr))',
    gap: theme.spacing(2),
  }),
  pane: css({
    display: 'flex',
    flexDirection: 'column',
    borderRadius: theme.shape.radius.lg,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    overflow: 'hidden',
  }),
  paneHeader: css({
    display: 'flex',
    gap: theme.spacing(1),
    alignItems: 'center',
    padding: theme.spacing(1),
    borderBottom: `1px solid ${theme.colors.border.weak}`,
  }),
  select: css({
    flex: 1,
    padding: `${theme.spacing(0.5)} ${theme.spacing(1)}`,
    borderRadius: theme.shape.radius.md,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    color: theme.colors.text.primary,
  }),
  canvas: css({
    width: '100%',
    aspectRatio: '9 / 16',
    background: '#000',
    touchAction: 'none',
    cursor: 'crosshair',
  }),
  status: css({ padding: theme.spacing(1), fontSize: 12, color: theme.colors.text.secondary }),
});
