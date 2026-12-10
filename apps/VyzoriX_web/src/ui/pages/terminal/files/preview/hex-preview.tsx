import { LoadingPlaceholder, useStyles2, useTheme2, type VyzorixTheme } from '@vyzorix/ui';
import { useEffect, useState } from 'react';
import { describeError } from '@/lib/error';
import { readBytes } from '@/hooks/files/use-files';
import { StatusSurface } from '@/ui/components/shared/surface-state';
import { HEX_ROW_HEIGHT, getPreviewStyles } from './styles';
import { useVirtualRows } from './use-virtual-rows';

export const MAX_HEX_BYTES = 1024 * 1024;
const BYTES_PER_ROW = 16;

type State =
  | { status: 'loading' }
  | { status: 'ready'; bytes: Uint8Array; truncated: boolean; size: number }
  | { status: 'error'; message: string };

export interface HexPreviewProps {
  deviceId: string;
  path: string;
  name: string;
  secret?: boolean;
  fullscreen?: boolean;
}

function asciiFor(byte: number): string {
  return byte >= 32 && byte <= 126 ? String.fromCharCode(byte) : '.';
}

type ByteTone = 'printable' | 'space' | 'zero' | 'control' | 'binary';

function byteTone(byte: number): ByteTone {
  if (byte === 0) return 'zero';
  if (byte === 32) return 'space';
  if (byte >= 33 && byte <= 126) return 'printable';
  if (byte < 32 || byte === 127) return 'control';
  return 'binary';
}

function toneColor(theme: VyzorixTheme, tone: ByteTone): string {
  switch (tone) {
    case 'printable':
      return theme.colors.text.primary;
    case 'space':
      return theme.colors.text.secondary;
    case 'zero':
      return theme.colors.text.disabled;
    case 'control':
      return theme.colors.warning.text;
    default:
      return theme.colors.info.text;
  }
}

export function HexPreview({ deviceId, path, name, secret = false, fullscreen = false }: HexPreviewProps) {
  const styles = useStyles2(getPreviewStyles);
  const theme = useTheme2();
  const [state, setState] = useState<State>({ status: 'loading' });

  useEffect(() => {
    let cancelled = false;
    setState({ status: 'loading' });

    void readBytes(deviceId, path, MAX_HEX_BYTES, secret)
      .then(({ bytes, truncated, size }) => {
        if (!cancelled) setState({ status: 'ready', bytes, truncated, size });
      })
      .catch((error: unknown) => {
        if (!cancelled) setState({ status: 'error', message: describeError(error) });
      });

    return () => {
      cancelled = true;
    };
  }, [deviceId, path, secret]);

  const bytes = state.status === 'ready' ? state.bytes : new Uint8Array();
  const rows = Math.ceil(bytes.length / BYTES_PER_ROW);
  const { ref, onScroll, start, end } = useVirtualRows(rows, HEX_ROW_HEIGHT);

  if (state.status === 'loading') return <LoadingPlaceholder text="Reading the file…" />;
  if (state.status === 'error') {
    return <StatusSurface icon="alert-triangle" tone="error" title="Could not read the file" detail={state.message} />;
  }

  const legend: { label: string; tone: ByteTone }[] = [
    { label: 'printable', tone: 'printable' },
    { label: 'space', tone: 'space' },
    { label: 'zero', tone: 'zero' },
    { label: 'control', tone: 'control' },
    { label: 'binary', tone: 'binary' },
  ];

  return (
    <>
      <div className={styles.legend}>
        {legend.map((item) => (
          <span key={item.tone} className={styles.legendItem}>
            <span className={styles.legendSwatch} style={{ background: toneColor(theme, item.tone) }} />
            {item.label}
          </span>
        ))}
      </div>
      <div
        ref={ref}
        className={styles.viewport}
        style={fullscreen ? { height: 'calc(100dvh - 190px)' } : undefined}
        onScroll={onScroll}
      >
        <div className={styles.content} style={{ height: rows * HEX_ROW_HEIGHT }}>
          <div className={styles.window} style={{ transform: `translateY(${start * HEX_ROW_HEIGHT}px)` }}>
            {Array.from({ length: Math.max(0, end - start) }, (_, index) => {
              const row = start + index;
              const offset = row * BYTES_PER_ROW;
              const slice = bytes.subarray(offset, Math.min(offset + BYTES_PER_ROW, bytes.length));
              return (
                <div key={row} className={styles.hexRow}>
                  <span className={styles.hexOffset}>{offset.toString(16).padStart(8, '0')}</span>
                  <span className={styles.hexBytes}>
                    {Array.from(slice, (byte, byteIndex) => (
                      <span key={byteIndex} style={{ color: toneColor(theme, byteTone(byte)) }}>
                        {byte.toString(16).padStart(2, '0')}
                        {byteIndex < BYTES_PER_ROW - 1 ? ' ' : ''}
                      </span>
                    ))}
                    {slice.length < BYTES_PER_ROW
                      ? ' '.repeat((BYTES_PER_ROW - slice.length) * 3)
                      : ''}
                  </span>
                  <span className={styles.hexAscii}>
                    {Array.from(slice, (byte, byteIndex) => (
                      <span
                        key={byteIndex}
                        style={{ color: byte >= 32 && byte <= 126 ? theme.colors.text.primary : theme.colors.text.disabled }}
                      >
                        {asciiFor(byte)}
                      </span>
                    ))}
                  </span>
                </div>
              );
            })}
          </div>
        </div>
      </div>
      <p className={styles.note}>
        {state.truncated
          ? `Showing the first ${Math.round(MAX_HEX_BYTES / 1024)} KB of ${name} (${state.size} bytes). Download the file to see all of it.`
          : `${state.size} bytes, shown as hexadecimal and ASCII.`}
      </p>
    </>
  );
}
