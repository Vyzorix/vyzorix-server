import { useEffect, useRef, useState } from 'react';
import { sealedFetch } from '@/lib/api/channel';
import { css } from '@emotion/css';
import { Button, LoadingPlaceholder, Modal, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import type { FitAddon } from '@xterm/addon-fit';
import type { Terminal } from '@xterm/xterm';
import '@xterm/xterm/css/xterm.css';
import { recordingUrl } from '@/hooks/terminal/use-recordings';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';

interface CastEvent {
  at: number;
  data: string;
}

type PlayerState =
  | { status: 'loading' }
  | { status: 'error'; error: unknown }
  | { status: 'ready'; events: CastEvent[]; width: number; height: number };

function parseCast(text: string): { events: CastEvent[]; width: number; height: number } {
  const lines = text.split('\n');
  let width = 80;
  let height = 24;
  try {
    const header = JSON.parse(lines[0] ?? '{}') as { width?: number; height?: number };
    width = header.width ?? width;
    height = header.height ?? height;
  } catch {}

  const events: CastEvent[] = [];
  for (const line of lines.slice(1)) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    try {
      const event = JSON.parse(trimmed) as [number, string, string];
      if (Array.isArray(event) && event[1] === 'o' && typeof event[2] === 'string') {
        events.push({ at: event[0] * 1000, data: event[2] });
      }
    } catch {}
  }

  return { events, width, height };
}

export interface RecordingPlayerProps {
  deviceId: string;
  sessionId: string;
  isOpen: boolean;
  onDismiss: () => void;
}

export function RecordingPlayer({ deviceId, sessionId, isOpen, onDismiss }: RecordingPlayerProps) {
  const styles = useStyles2(getStyles);
  const hostRef = useRef<HTMLDivElement | null>(null);
  const [state, setState] = useState<PlayerState>({ status: 'loading' });
  const [playKey, setPlayKey] = useState(0);

  useEffect(() => {
    if (!isOpen) return;

    let cancelled = false;
    setState({ status: 'loading' });
    sealedFetch(recordingUrl(deviceId, sessionId), { credentials: 'include' })
      .then(async (response) => {
        if (!response.ok) throw new Error(`request failed (${response.status})`);
        return response.text();
      })
      .then((text) => {
        if (cancelled) return;
        const cast = parseCast(text);
        setState({ status: 'ready', ...cast });
      })
      .catch((error: unknown) => {
        if (!cancelled) setState({ status: 'error', error });
      });

    return () => {
      cancelled = true;
    };
  }, [isOpen, deviceId, sessionId]);

  useEffect(() => {
    if (!isOpen || state.status !== 'ready' || !hostRef.current) return;

    let disposed = false;
    let terminal: Terminal | null = null;
    let fit: FitAddon | null = null;
    const timers: number[] = [];
    const start = state.events[0]?.at ?? 0;

    void Promise.all([import('@xterm/xterm'), import('@xterm/addon-fit')]).then(([xterm, addonFit]) => {
      if (disposed || !hostRef.current) return;

      terminal = new xterm.Terminal({
        convertEol: false,
        cursorBlink: false,
        disableStdin: true,
        fontSize: 13,
        fontFamily: "'JetBrains Mono', 'SFMono-Regular', Menlo, Consolas, monospace",
        scrollback: 10000,
        theme: {
          background: '#0f0f0f',
          foreground: '#e6e6e6',
          cursor: '#fb7185',
          selectionBackground: '#3a1d24',
          black: '#1a1a1a',
          red: '#fb7185',
          green: '#73bf69',
          yellow: '#f2cc60',
          blue: '#6ea8fe',
          magenta: '#c792ea',
          cyan: '#89ddff',
          white: '#e6e6e6',
        },
      });
      terminal.resize(state.width, state.height);
      fit = new addonFit.FitAddon();
      terminal.loadAddon(fit);
      terminal.open(hostRef.current);
      fit.fit();

      for (const event of state.events) {
        timers.push(window.setTimeout(() => terminal?.write(event.data), Math.max(0, event.at - start)));
      }
    });

    const onResize = () => fit?.fit();
    window.addEventListener('resize', onResize);

    return () => {
      disposed = true;
      window.removeEventListener('resize', onResize);
      for (const timer of timers) window.clearTimeout(timer);
      terminal?.dispose();
    };
  }, [isOpen, state, playKey]);

  return (
    <Modal
      title="Recording"
      isOpen={isOpen}
      onDismiss={onDismiss}
      width={900}
      headerActions={
        <Button size="sm" variant="secondary" icon="refresh-cw" onClick={() => setPlayKey((value) => value + 1)}>
          Replay
        </Button>
      }
    >
      {state.status === 'loading' ? <LoadingPlaceholder text="Loading the recording…" /> : null}
      {state.status === 'error' ? <ApiErrorSurface title="Could not load the recording" error={state.error} /> : null}
      {state.status === 'ready' ? (
        <div className={styles.screenWrap}>
          <div ref={hostRef} className={styles.screen} />
          <p className={styles.note}>
            Replaying {state.events.length} output event{state.events.length === 1 ? '' : 's'} · {state.width}×{state.height}
          </p>
        </div>
      ) : null}
    </Modal>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  screenWrap: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  screen: css({
    height: 460,
    padding: theme.spacing(1),
    borderRadius: theme.shape.radius.default,
    background: '#0f0f0f',
    overflow: 'hidden',
  }),
  note: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
