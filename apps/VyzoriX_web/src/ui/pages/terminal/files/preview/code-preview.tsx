import { useStyles2, useTheme2 } from '@vyzorix/ui';
import { useEffect, useMemo, useState } from 'react';
import { describeError } from '@/lib/error';
import { decodeText, readBytes } from '@/hooks/files/use-files';
import { getHighlighter, languageForPath, shikiThemeFor } from '@/ui/components/shared/code-block';
import { LoadingPlaceholder } from '@vyzorix/ui';
import { StatusSurface } from '@/ui/components/shared/surface-state';
import { ROW_HEIGHT, getPreviewStyles } from './styles';
import { useVirtualRows } from './use-virtual-rows';

export const MAX_TEXT_BYTES = 2 * 1024 * 1024;

interface Token {
  content: string;
  color?: string;
}

type State =
  | { status: 'loading' }
  | { status: 'ready'; lines: string[]; truncated: boolean }
  | { status: 'error'; message: string };

export interface CodePreviewProps {
  deviceId: string;
  path: string;
  name: string;
  secret?: boolean;
  fullscreen?: boolean;
}

export function CodePreview({ deviceId, path, name, secret = false, fullscreen = false }: CodePreviewProps) {
  const styles = useStyles2(getPreviewStyles);
  const theme = useTheme2();
  const [state, setState] = useState<State>({ status: 'loading' });
  const [tokenState, setTokenState] = useState<{ start: number; tokens: Token[][] } | null>(null);

  useEffect(() => {
    let cancelled = false;
    setState({ status: 'loading' });
    setTokenState(null);

    void readBytes(deviceId, path, MAX_TEXT_BYTES, secret)
      .then(({ bytes, truncated }) => {
        if (cancelled) return;
        const lines = decodeText(bytes).split('\n');
        if (lines.length > 1 && lines[lines.length - 1] === '') lines.pop();
        setState({ status: 'ready', lines, truncated });
      })
      .catch((error: unknown) => {
        if (!cancelled) setState({ status: 'error', message: describeError(error) });
      });

    return () => {
      cancelled = true;
    };
  }, [deviceId, path, secret]);

  const lines = state.status === 'ready' ? state.lines : [];
  const { ref, onScroll, start, end } = useVirtualRows(lines.length, ROW_HEIGHT);
  const language = useMemo(() => languageForPath(name), [name]);
  const shikiTheme = shikiThemeFor(theme);
  const highlight = language !== 'text';

  useEffect(() => {
    if (state.status !== 'ready' || !highlight) {
      setTokenState(null);
      return;
    }

    let cancelled = false;
    const slice = state.lines.slice(start, end);
    if (slice.length === 0) {
      setTokenState(null);
      return;
    }

    void getHighlighter(language, shikiTheme)
      .then((highlighter) => {
        if (cancelled) return;
        const result = highlighter.codeToTokensBase(slice.join('\n'), { lang: language, theme: shikiTheme });
        setTokenState({ start, tokens: result as Token[][] });
      })
      .catch(() => {
        if (!cancelled) setTokenState(null);
      });

    return () => {
      cancelled = true;
    };
  }, [state, start, end, highlight, language, shikiTheme]);

  if (state.status === 'loading') return <LoadingPlaceholder text="Reading the file…" />;
  if (state.status === 'error') {
    return <StatusSurface icon="alert-triangle" tone="error" title="Could not read the file" detail={state.message} />;
  }

  const visible = lines.slice(start, end);

  return (
    <>
      <div className={styles.badgeRow}>
        <span className={styles.badge}>{language === 'text' ? 'plain text' : language}</span>
        <span>{lines.length} lines</span>
        {state.truncated ? <span>· showing the first 2 MB</span> : null}
        {highlight && tokenState === null ? <span>· highlighting…</span> : null}
      </div>
      <div
        ref={ref}
        className={styles.viewport}
        style={fullscreen ? { height: 'calc(100dvh - 190px)' } : undefined}
        onScroll={onScroll}
      >
        <div className={styles.content} style={{ height: lines.length * ROW_HEIGHT }}>
          <div className={styles.window} style={{ transform: `translateY(${start * ROW_HEIGHT}px)` }}>
            {visible.map((line, index) => {
              const lineTokens = tokenState?.start === start ? tokenState.tokens[index] : undefined;
              return (
                <div key={start + index} className={styles.line}>
                  <span className={styles.gutter}>{start + index + 1}</span>
                  <span className={styles.code}>
                    {lineTokens
                      ? lineTokens.map((token, tokenIndex) => (
                          <span key={tokenIndex} style={token.color ? { color: token.color } : undefined}>
                            {token.content}
                          </span>
                        ))
                      : line}
                  </span>
                </div>
              );
            })}
          </div>
        </div>
      </div>
      {state.truncated ? (
        <p className={styles.note}>
          Showing the first {Math.round(MAX_TEXT_BYTES / 1024 / 1024)} MB of {name}. Download the file to see all of it.
        </p>
      ) : null}
    </>
  );
}
