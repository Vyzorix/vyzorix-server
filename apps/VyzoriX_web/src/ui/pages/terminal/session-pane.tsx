import { useCallback, useEffect, useRef, useState } from 'react';
import { css, cx } from '@emotion/css';
import type { FitAddon } from '@xterm/addon-fit';
import type { Terminal } from '@xterm/xterm';
import '@xterm/xterm/css/xterm.css';
import {
  Button,
  Icon,
  IconButton,
  Input,
  Modal,
  useStyles2,
  useTheme2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useDevice } from '@/hooks/device';
import { requestTerminalConfirmation } from '@/lib/terminal/confirmation';
import { appendTerminalOutput, clearTerminalOutput, getTerminalOutput } from '@/lib/terminal/output-cache';
import { registerTerminalSender } from '@/lib/terminal/terminal-bridge';
import { getLocalGrant, revokeLocalAccess } from '@/lib/terminal/local-mode';
import { useLocalMode } from '@/hooks/terminal/use-local-mode';
import { useTerminalSocket, type TerminalFailure, type TerminalState } from '@/lib/terminal/use-terminal-socket';
import { AdbToggleDialog } from './adb-toggle-dialog';
import { TerminalApprovalDialog } from './terminal-approval-dialog';
import { useTerminalApproval } from '@/hooks/terminal/use-terminal-approval';
import { LocalModeDialog } from './local-mode-dialog';
import { useAuthStore } from '@/stores';

const encoder = new TextEncoder();

const FONT_SIZE_KEY = 'vyzorix.terminal.fontSize';
const MIN_FONT_SIZE = 10;
const MAX_FONT_SIZE = 24;
const DEFAULT_FONT_SIZE = 13;

function readFontSize(): number {
  try {
    const raw = window.localStorage.getItem(FONT_SIZE_KEY);
    const parsed = raw === null ? Number.NaN : Number(raw);
    if (!Number.isFinite(parsed)) return DEFAULT_FONT_SIZE;
    return Math.min(MAX_FONT_SIZE, Math.max(MIN_FONT_SIZE, Math.round(parsed)));
  } catch {
    return DEFAULT_FONT_SIZE;
  }
}

export const SESSION_STATE_LABEL: Record<TerminalState, string> = {
  idle: 'idle',
  connecting: 'connecting',
  open: 'live',
  reattached: 'reattached',
  closed: 'detached',
  error: 'error',
};

export function sessionStateTone(theme: VyzorixTheme, state: TerminalState): string {
  if (state === 'open' || state === 'reattached') return theme.colors.success.text;
  if (state === 'connecting') return theme.colors.warning.text;
  if (state === 'closed' || state === 'error') return theme.colors.error.text;
  return theme.colors.text.disabled;
}

interface XtermInternal {
  _core?: { _viewport?: { scrollToLine?: (line: number, disableSmoothScroll?: boolean) => void } };
}

function scrollToLineImmediate(terminal: Terminal, line: number): void {
  const viewport = (terminal as unknown as XtermInternal)._core?._viewport;
  if (viewport?.scrollToLine) {
    viewport.scrollToLine(line, true);
    return;
  }
  terminal.scrollToLine(line);
}

function bufferText(terminal: Terminal): string {
  const buffer = terminal.buffer.active;
  const lines: string[] = [];
  for (let index = 0; index < buffer.length; index += 1) {
    const line = buffer.getLine(index);
    lines.push(line ? line.translateToString(true) : '');
  }
  while (lines.length > 0 && lines[lines.length - 1] === '') lines.pop();
  return lines.join('\n');
}

type Modifier = 'ctrl' | 'alt';

interface KeyDef {
  id: string;
  label: string;
  plain?: string;
  ctrl?: string;
  alt?: string;
  modifier?: Modifier;
}

const KEYBAR: KeyDef[] = [
  { id: 'ctrl', label: 'Ctrl', modifier: 'ctrl' },
  { id: 'alt', label: 'Alt', modifier: 'alt' },
  { id: 'esc', label: 'Esc', plain: '\x1b' },
  { id: 'tab', label: 'Tab', plain: '\t' },
  { id: 'shift-tab', label: '⇧Tab', plain: '\x1b[Z' },
  { id: 'up', label: '↑', plain: '\x1b[A', ctrl: '\x1b[1;5A', alt: '\x1b[1;3A' },
  { id: 'down', label: '↓', plain: '\x1b[B', ctrl: '\x1b[1;5B', alt: '\x1b[1;3B' },
  { id: 'left', label: '←', plain: '\x1b[D', ctrl: '\x1b[1;5D', alt: '\x1b[1;3D' },
  { id: 'right', label: '→', plain: '\x1b[C', ctrl: '\x1b[1;5C', alt: '\x1b[1;3C' },
  { id: 'home', label: 'Home', plain: '\x1b[H', ctrl: '\x1b[1;5H', alt: '\x1b[1;3H' },
  { id: 'end', label: 'End', plain: '\x1b[F', ctrl: '\x1b[1;5F', alt: '\x1b[1;3F' },
  { id: 'pgup', label: 'PgUp', plain: '\x1b[5~', ctrl: '\x1b[5;5~', alt: '\x1b[5;3~' },
  { id: 'pgdn', label: 'PgDn', plain: '\x1b[6~', ctrl: '\x1b[6;5~', alt: '\x1b[6;3~' },
  { id: 'pipe', label: '|', plain: '|' },
  { id: 'tilde', label: '~', plain: '~' },
  { id: 'slash', label: '/', plain: '/' },
  { id: 'dash', label: '-', plain: '-' },
  { id: 'c-c', label: '^C', plain: '\x03' },
  { id: 'c-d', label: '^D', plain: '\x04' },
  { id: 'c-l', label: '^L', plain: '\x0c' },
  { id: 'c-z', label: '^Z', plain: '\x1a' },
  { id: 'enter', label: '⏎', plain: '\r' },
];

const MAX_WRITE_CHUNK = 64 * 1024;

const KEYBAR_RESERVE = 52;

export interface SessionPaneProps {
  deviceId: string;
  sessionId: string;
  record: boolean;
  ttlSeconds: number;
  active: boolean;
  visible?: boolean;
  onStateChange: (state: TerminalState) => void;
  onEditExpiry: () => void;
  onOpenSessions: () => void;
  onNewSession: () => void;
}

export function SessionPane({
  deviceId,
  sessionId,
  record,
  ttlSeconds,
  active,
  visible = true,
  onStateChange,
  onEditExpiry,
  onOpenSessions,
  onNewSession,
}: SessionPaneProps) {
  const theme = useTheme2();
  const styles = useStyles2(getStyles);
  const wrapRef = useRef<HTMLDivElement | null>(null);
  const hostRef = useRef<HTMLDivElement | null>(null);
  const terminalRef = useRef<Terminal | null>(null);
  const fitRef = useRef<FitAddon | null>(null);
  const pendingChunksRef = useRef<Uint8Array[]>([]);
  const pendingAckRef = useRef<Array<() => void>>([]);
  const rafRef = useRef(0);
  const [ready, setReady] = useState(false);
  const [failure, setFailure] = useState<TerminalFailure | null>(null);
  const error = failure?.message ?? null;
  const [fullscreen, setFullscreen] = useState(false);
  const [paneHeight, setPaneHeight] = useState(0);
  const [size, setSize] = useState({ rows: 0, cols: 0 });
  const [modifier, setModifier] = useState<Modifier | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [findOpen, setFindOpen] = useState(false);
  const [findQuery, setFindQuery] = useState('');
  const [findStatus, setFindStatus] = useState('');
  const [detailsOpen, setDetailsOpen] = useState(false);
  const [keyboardInset, setKeyboardInset] = useState(0);
  const [keysHidden, setKeysHidden] = useState(false);
  const [forceKeys, setForceKeys] = useState(false);
  const [fontSize, setFontSize] = useState(readFontSize);
  const [fontBarOpen, setFontBarOpen] = useState(false);

  const [localRevoked, setLocalRevoked] = useState(false);
  const [localRefresh, setLocalRefresh] = useState(0);
  const [localDialogOpen, setLocalDialogOpen] = useState(false);
  const [adbOpen, setAdbOpen] = useState(false);
  const findCursor = useRef(0);
  const prevKeyboardInsetRef = useRef(0);
  const fontSizeRef = useRef(fontSize);
  fontSizeRef.current = fontSize;
  const fullscreenRef = useRef(fullscreen);
  fullscreenRef.current = fullscreen;

  const device = useDevice(deviceId);
  const capabilities = useCapabilities();
  const user = useAuthStore((store) => store.user);

  const flushOutput = useCallback(() => {
    rafRef.current = 0;
    const terminal = terminalRef.current;
    const chunks = pendingChunksRef.current;
    const acks = pendingAckRef.current;

    if (!terminal) {
      pendingChunksRef.current = [];
      pendingAckRef.current = [];
      for (const ack of acks) ack();
      return;
    }
    if (chunks.length === 0) return;

    let taken = 0;
    let total = 0;
    while (taken < chunks.length) {
      const next = chunks[taken]!;
      if (total > 0 && total + next.length > MAX_WRITE_CHUNK) break;
      total += next.length;
      taken += 1;
    }

    const outChunks = chunks.slice(0, taken);
    const outAcks = acks.slice(0, taken);
    pendingChunksRef.current = chunks.slice(taken);
    pendingAckRef.current = acks.slice(taken);

    const merged = new Uint8Array(total);
    let offset = 0;
    for (const chunk of outChunks) {
      merged.set(chunk, offset);
      offset += chunk.length;
    }

    terminal.write(merged, () => {
      for (const ack of outAcks) ack();
    });

    if (pendingChunksRef.current.length > 0) rafRef.current = requestAnimationFrame(flushOutput);
  }, []);

  const enqueue = useCallback(
    (bytes: Uint8Array, done: () => void) => {
      appendTerminalOutput(sessionId, bytes);
      pendingChunksRef.current.push(bytes);
      pendingAckRef.current.push(done);
      if (rafRef.current === 0) rafRef.current = requestAnimationFrame(flushOutput);
    },
    [flushOutput, sessionId],
  );

  const fitTerminal = useCallback(() => {
    const terminal = terminalRef.current;
    const fitAddon = fitRef.current;
    const host = hostRef.current;

    if (!terminal || !fitAddon || !host || host.getClientRects().length === 0) return;

    const before = terminal.buffer.active;
    const wasAtBottom = before.viewportY >= before.baseY;
    const line = before.viewportY;

    fitAddon.fit();

    const after = terminal.buffer.active;
    scrollToLineImmediate(terminal, wasAtBottom ? after.baseY : Math.min(line, after.baseY));
  }, []);

  const confirmation = useCallback(() => requestTerminalConfirmation(deviceId), [deviceId]);

  const endLocalAccess = useCallback(async () => {
    try {
      const revoked = await revokeLocalAccess(deviceId);
      setLocalRevoked(true);
      setNotice(revoked ? 'Local access revoked' : 'Local access ended');
    } catch (e) {
      setNotice(e instanceof Error ? e.message : 'Could not revoke local access');
    }
  }, [deviceId]);
  const approval = useTerminalApproval(deviceId, ready);
  const localMode = useLocalMode(deviceId, ready, confirmation, localRefresh, approval.approvalId);
  const localGrant = localMode === 'local' && !localRevoked ? getLocalGrant() : null;
  const approvalReady = approval.status === 'ready' || approval.approvalId !== null;
  const socketEnabled = ready && localMode !== 'probing' && approvalReady;
  const {
    state,
    expiresAt,
    sendInput,
    resize,
    reconnect,
  } = useTerminalSocket({
    deviceId,
    enabled: socketEnabled,
    sessionId,
    record,
    ttlSeconds,
    confirmationToken: confirmation,
    localGrant,
    approvalId: approval.approvalId,
    onData: (data, done) => enqueue(data, done),
    onError: setFailure,
  });

  useEffect(() => {
    const host = hostRef.current;
    if (!host) return;

    let disposed = false;
    let terminal: Terminal | null = null;
    let fit: FitAddon | null = null;
    let dataSub: { dispose: () => void } | null = null;
    let resizeSub: { dispose: () => void } | null = null;
    let detachTouch: (() => void) | null = null;
    let frame = 0;

    const onWindowResize = () => fitTerminal();
    window.addEventListener('resize', onWindowResize);

    void Promise.all([import('@xterm/xterm'), import('@xterm/addon-fit')])
      .then(([xterm, addonFit]) => {
        if (disposed) return;

        terminal = new xterm.Terminal({
          cursorBlink: true,
          fontSize: fontSizeRef.current,
          fontFamily: "'JetBrains Mono', 'SFMono-Regular', Menlo, Consolas, monospace",
          scrollback: 10000,

          scrollSensitivity: 2.5,
          fastScrollSensitivity: 6,
          smoothScrollDuration: 0,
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
        fit = new addonFit.FitAddon();
        terminal.loadAddon(fit);
        terminal.open(host);

        const cached = getTerminalOutput(sessionId);
        if (cached) terminal.write(cached);
        terminalRef.current = terminal;
        fitRef.current = fit;

        let touchLastY = 0;
        let touchPixels = 0;
        let touchStartViewport = 0;
        let touchVelocity = 0;
        let touchLastTickPixels = 0;
        let touchDragging = false;
        let touchScrolling = false;
        let touchCell = 16;
        let touchRaf = 0;
        const measureCell = () => {
          const screen = host.querySelector('.xterm-screen');
          const rows = terminal?.rows ?? 0;
          touchCell = screen && rows > 0 ? screen.clientHeight / rows || 16 : 16;
        };

        const touchTargetLine = (term: Terminal): number => {
          const line = touchStartViewport - Math.round(touchPixels / touchCell);
          return Math.max(0, Math.min(term.buffer.active.baseY, line));
        };

        const tickTouch = () => {
          touchRaf = 0;
          const term = terminalRef.current;
          if (!term) return;
          if (touchDragging) {
            const delta = touchPixels - touchLastTickPixels;
            touchLastTickPixels = touchPixels;
            touchVelocity = delta;

            if (delta === 0) return;
          } else if (Math.abs(touchVelocity) > 0.3) {
            touchPixels += touchVelocity;
            touchVelocity *= 0.95;
          } else {
            return;
          }
          scrollToLineImmediate(term, touchTargetLine(term));
          if (touchDragging || Math.abs(touchVelocity) > 0.3) {
            touchRaf = requestAnimationFrame(tickTouch);
          }
        };
        const ensureTouchRaf = () => {
          if (!touchRaf) touchRaf = requestAnimationFrame(tickTouch);
        };
        const onTouchStart = (event: TouchEvent) => {
          if (event.touches.length !== 1) {
            touchDragging = false;
            return;
          }
          measureCell();
          touchLastY = event.touches[0]!.clientY;
          touchPixels = 0;
          touchLastTickPixels = 0;
          touchVelocity = 0;
          touchStartViewport = terminalRef.current?.buffer.active.viewportY ?? 0;
          touchDragging = true;
          touchScrolling = false;
        };
        const onTouchMove = (event: TouchEvent) => {
          if (event.touches.length !== 1) return;
          const y = event.touches[0]!.clientY;
          const dy = y - touchLastY;
          touchLastY = y;
          touchPixels += dy;
          touchVelocity = dy;
          if (!touchScrolling) {
            if (Math.abs(touchPixels) < 6) return;
            touchScrolling = true;
          }
          event.preventDefault();
          ensureTouchRaf();
        };
        const onTouchEnd = () => {
          touchDragging = false;
          touchScrolling = false;
          if (Math.abs(touchVelocity) > 0.3) ensureTouchRaf();
        };
        host.addEventListener('touchstart', onTouchStart, { passive: true });
        host.addEventListener('touchmove', onTouchMove, { passive: false });
        host.addEventListener('touchend', onTouchEnd, { passive: true });
        host.addEventListener('touchcancel', onTouchEnd, { passive: true });
        detachTouch = () => {
          if (touchRaf) cancelAnimationFrame(touchRaf);
          touchRaf = 0;
          host.removeEventListener('touchstart', onTouchStart);
          host.removeEventListener('touchmove', onTouchMove);
          host.removeEventListener('touchend', onTouchEnd);
          host.removeEventListener('touchcancel', onTouchEnd);
        };

        dataSub = terminal.onData((value) => {
          sendInput(encoder.encode(value));
        });
        resizeSub = terminal.onResize(({ rows, cols }) => {
          setSize({ rows, cols });
          resize(rows, cols);
        });
        terminal.attachCustomKeyEventHandler((event) => {
          if (event.type !== 'keydown') return true;
          if (event.key === 'Escape' && fullscreenRef.current) {
            setFullscreen(false);
            return false;
          }
          if (event.shiftKey && event.key === 'PageUp') {
            terminal?.scrollPages(-1);
            return false;
          }
          if (event.shiftKey && event.key === 'PageDown') {
            terminal?.scrollPages(1);
            return false;
          }
          if (event.ctrlKey && event.shiftKey && event.key === 'Home') {
            terminal?.scrollToTop();
            return false;
          }
          if (event.ctrlKey && event.shiftKey && event.key === 'End') {
            terminal?.scrollToBottom();
            return false;
          }
          return true;
        });

        frame = requestAnimationFrame(() => {
          fitTerminal();
          setSize({ rows: terminal?.rows ?? 0, cols: terminal?.cols ?? 0 });
          setReady(true);
          terminal?.focus();
        });
      })
      .catch(() => {
        if (!disposed) setFailure({ code: 'unknown', message: 'Could not load the terminal renderer.' });
      });

    return () => {
      disposed = true;
      cancelAnimationFrame(frame);
      if (rafRef.current) cancelAnimationFrame(rafRef.current);
      rafRef.current = 0;
      pendingChunksRef.current = [];
      pendingAckRef.current = [];
      window.removeEventListener('resize', onWindowResize);
      detachTouch?.();
      dataSub?.dispose();
      resizeSub?.dispose();
      terminal?.dispose();
      terminalRef.current = null;
      fitRef.current = null;
    };
  }, [sendInput, resize, fitTerminal, sessionId]);

  useEffect(() => {
    onStateChange(state);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [state]);

  useEffect(() => {
    if (state !== 'open' && state !== 'reattached') return;
    setFailure(null);
    const terminal = terminalRef.current;
    if (!terminal) return;
    fitTerminal();
    resize(terminal.rows, terminal.cols);
    setSize({ rows: terminal.rows, cols: terminal.cols });
  }, [state, resize, fitTerminal]);

  useEffect(() => {
    try {
      window.localStorage.setItem(FONT_SIZE_KEY, String(fontSize));
    } catch {}
  }, [fontSize]);

  useEffect(() => {
    const terminal = terminalRef.current;
    if (!terminal || terminal.options.fontSize === fontSize) return;
    terminal.options.fontSize = fontSize;
    fitTerminal();
  }, [fontSize, fitTerminal]);

  useEffect(() => {
    if (state === 'closed') clearTerminalOutput(sessionId);
  }, [state, sessionId]);

  useEffect(() => {
    if (fullscreen) {
      setPaneHeight(0);
      return;
    }
    let raf = 0;
    const measure = () => {
      if (raf !== 0) return;
      raf = requestAnimationFrame(() => {
        raf = 0;
        const element = wrapRef.current;

        if (!element || element.getClientRects().length === 0) return;
        const top = element.getBoundingClientRect().top;

        const viewport = window.visualViewport;
        const viewportHeight = viewport?.height ?? window.innerHeight;
        const reserve = keyboardInset > 0 ? KEYBAR_RESERVE : 0;
        setPaneHeight(Math.max(240, Math.round(viewportHeight - top - 8 - reserve)));
      });
    };
    const onScroll = (event: Event) => {

      const target = event.target;
      if (target instanceof Node && hostRef.current?.contains(target)) return;
      measure();
    };
    measure();
    window.addEventListener('resize', measure);
    document.addEventListener('scroll', onScroll, true);
    return () => {
      if (raf !== 0) cancelAnimationFrame(raf);
      window.removeEventListener('resize', measure);
      document.removeEventListener('scroll', onScroll, true);
    };
  }, [fullscreen, active, keyboardInset, visible]);

  useEffect(() => {
    const id = requestAnimationFrame(() => fitTerminal());
    return () => cancelAnimationFrame(id);
  }, [fullscreen, paneHeight, fitTerminal]);

  useEffect(() => {
    if (!active) return;
    const id = requestAnimationFrame(() => {
      fitTerminal();
      terminalRef.current?.focus();
    });
    return () => cancelAnimationFrame(id);
  }, [active, fitTerminal]);

  useEffect(() => {
    if (!visible) return;

    const id = requestAnimationFrame(() => {
      fitTerminal();
      const terminal = terminalRef.current;
      if (terminal) terminal.refresh(0, Math.max(0, terminal.rows - 1));
    });
    return () => cancelAnimationFrame(id);
  }, [visible, fitTerminal]);

  useEffect(() => {
    if (!fullscreen) return;
    const previous = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setFullscreen(false);
    };
    window.addEventListener('keydown', onKey);
    return () => {
      document.body.style.overflow = previous;
      window.removeEventListener('keydown', onKey);
    };
  }, [fullscreen]);

  useEffect(() => {
    const viewport = window.visualViewport;
    if (!viewport) return;

    let baseline = Math.max(viewport.height, window.innerHeight);
    const update = () => {
      const height = viewport.height;
      if (height > baseline) baseline = height;
      const inset = Math.max(0, Math.round(baseline - height - viewport.offsetTop));
      setKeyboardInset(inset > 120 ? inset : 0);
    };
    const reset = () => {
      baseline = viewport.height;
      update();
    };
    update();
    viewport.addEventListener('resize', update);
    viewport.addEventListener('scroll', update);
    window.addEventListener('orientationchange', reset);
    return () => {
      viewport.removeEventListener('resize', update);
      viewport.removeEventListener('scroll', update);
      window.removeEventListener('orientationchange', reset);
    };
  }, []);

  const isTouchDevice =
    typeof navigator !== 'undefined' && (navigator.maxTouchPoints ?? 0) > 0;

  useEffect(() => {

    if (keyboardInset > 0 && prevKeyboardInsetRef.current === 0) {
      setKeysHidden(false);
    }
    prevKeyboardInsetRef.current = keyboardInset;
  }, [keyboardInset]);

  useEffect(() => {
    if (keyboardInset <= 0) return;

    const id = requestAnimationFrame(() => {
      fitTerminal();
      terminalRef.current?.scrollToBottom();
    });
    return () => cancelAnimationFrame(id);
  }, [keyboardInset, fitTerminal]);

  useEffect(() => {
    findCursor.current = 0;
    setFindStatus('');
  }, [findQuery]);

  useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(() => setNotice(null), 2500);
    return () => window.clearTimeout(timer);
  }, [notice]);

  const emit = useCallback(
    (data: string) => {
      const terminal = terminalRef.current;
      if (terminal) {
        terminal.input(data);
        terminal.focus();
        return;
      }
      sendInput(encoder.encode(data));
    },
    [sendInput],
  );

  const pressKey = (key: KeyDef) => {
    if (key.modifier) {
      setModifier((current) => (current === key.modifier ? null : (key.modifier ?? null)));
      return;
    }
    const modified = modifier ? key[modifier] : undefined;
    setModifier(null);
    emit(modified ?? key.plain ?? '');
  };

  useEffect(() => {
    if (!active) return;
    registerTerminalSender((data) => emit(data));

    return () => registerTerminalSender(null);
  }, [active, emit]);

  const copyBuffer = async () => {
    const terminal = terminalRef.current;
    if (!terminal) return;
    const selection = terminal.getSelection();
    const text = selection.length > 0 ? selection : bufferText(terminal);
    try {
      await navigator.clipboard.writeText(text);
      setNotice(`Copied ${text.length} characters`);
    } catch {
      setNotice('Could not copy to the clipboard');
    }
  };

  const clearBuffer = () => {
    terminalRef.current?.clear();
    clearTerminalOutput(sessionId);
    setNotice('Buffer cleared');
  };

  const runFind = (direction: 1 | -1) => {
    const terminal = terminalRef.current;
    const query = findQuery.trim();
    if (!terminal || query === '') {
      setFindStatus('');
      return;
    }

    const buffer = terminal.buffer.active;
    const needle = query.toLowerCase();
    const matches: { line: number; col: number }[] = [];
    for (let lineIndex = 0; lineIndex < buffer.length; lineIndex += 1) {
      const line = buffer.getLine(lineIndex);
      if (!line) continue;
      const text = line.translateToString(true).toLowerCase();
      let from = 0;
      for (;;) {
        const at = text.indexOf(needle, from);
        if (at < 0) break;
        matches.push({ line: lineIndex, col: at });
        from = at + needle.length;
      }
    }

    if (matches.length === 0) {
      setFindStatus('No matches');
      return;
    }

    findCursor.current = (findCursor.current + direction + matches.length) % matches.length;
    const match = matches[findCursor.current]!;
    terminal.select(match.col, match.line, query.length);
    terminal.scrollToLine(Math.max(0, match.line - Math.floor(terminal.rows / 2)));
    setFindStatus(`${findCursor.current + 1} / ${matches.length}`);
  };

  const deviceName = device.data?.device_name || device.data?.model || deviceId;
  const model = device.data?.model;
  const osVersion = device.data?.os_version;
  const role = capabilities.myRole ?? 'member';
  const sessionLabel = sessionId ? sessionId.slice(0, 8) : '—';
  const stateLabel = SESSION_STATE_LABEL[state];
  const disconnected = state === 'closed' || state === 'error';
  const policyEnded = failure?.code === 'expired' || failure?.code === 'idle';
  const overlayTitle = policyEnded ? 'Session ended' : state === 'closed' ? 'Session detached' : 'Session lost';
  const overlayDesc = policyEnded
    ? failure?.message
    : state === 'closed'
      ? 'The shell was closed. Open a new session on this device to continue.'
      : error || 'The socket dropped. Reattach to the same device to resume.';
  const overlayAction =
    failure?.code === 'limit' || failure?.code === 'duplicate'
      ? { label: 'Sessions', onClick: onOpenSessions }
      : failure?.code === 'capability'
        ? null
        : policyEnded
          ? { label: 'New session', onClick: onNewSession }
          : state === 'closed'
            ? { label: 'Open a new session', onClick: onNewSession }
            : { label: 'Reconnect', onClick: reconnect };
  const showKeys = forceKeys || ((isTouchDevice || keyboardInset > 0) && !keysHidden);

  return (
    <div
      ref={wrapRef}
      className={cx(styles.wrap, fullscreen && styles.wrapFull)}
      style={{ display: active ? 'flex' : 'none', height: !fullscreen && paneHeight ? paneHeight : undefined }}
    >
      <div className={styles.bar}>
        <div className={styles.barId}>
          <span className={styles.dot} style={{ background: sessionStateTone(theme, state) }} />
          <span className={styles.barUser}>{user?.name || user?.email || 'user'}</span>
          <span className={styles.barAt}>@</span>
          <span className={styles.barHost}>vyzorix</span>
          <span className={styles.barSep}>·</span>
          <span className={styles.barDev}>{deviceId}</span>
          <IconButton
            name="globe"
            size="sm"
            fill="text"
            aria-label="Local mode"
            title="Local mode"
            className={localDialogOpen ? styles.activeIcon : undefined}
            onClick={() => setLocalDialogOpen(true)}
          />
          {localMode === 'local' && !localRevoked ? (
            <>
              <span className={styles.localBadge}>local</span>
              <IconButton
                name="log-out"
                size="sm"
                fill="text"
                aria-label="Revoke local access"
                title="Revoke local access"
                onClick={() => void endLocalAccess()}
              />
            </>
          ) : null}
        </div>
        <span className={styles.spacer} />
        {notice ? <span className={styles.notice} role="status">{notice}</span> : null}
        <div className={styles.actions}>
          <IconButton name="search" size="sm" fill="text" aria-label="Find in buffer" title="Find in buffer" onClick={() => setFindOpen((value) => !value)} />
          <IconButton name="copy" size="sm" fill="text" aria-label="Copy buffer" title="Copy" onClick={() => void copyBuffer()} />
          <IconButton name="trash" size="sm" fill="text" aria-label="Clear buffer" title="Clear buffer" onClick={clearBuffer} />
          <IconButton name="clock" size="sm" fill="text" aria-label="Edit session expiry" title="Session expiry" onClick={onEditExpiry} />
          <IconButton name="info" size="sm" fill="text" aria-label="Session details" title="Session details" onClick={() => setDetailsOpen(true)} />
          <IconButton
            name="sliders"
            size="sm"
            fill="text"
            aria-label="Text size"
            title="Text size"
            className={fontBarOpen ? styles.activeIcon : undefined}
            onClick={() => setFontBarOpen((value) => !value)}
          />
          {capabilities.canSurface('commands', 'write') ? (
            <IconButton
              name="smartphone"
              size="sm"
              fill="text"
              aria-label="Wireless ADB"
              title="Wireless ADB"
              className={adbOpen ? styles.activeIcon : undefined}
              onClick={() => setAdbOpen(true)}
            />
          ) : null}
          <IconButton
            name="terminal"
            size="sm"
            fill="text"
            aria-label={showKeys ? 'Hide on-screen keys' : 'Show on-screen keys'}
            title={showKeys ? 'Hide on-screen keys' : 'Show on-screen keys'}
            className={showKeys ? styles.activeIcon : undefined}
            onClick={() => {
              if (showKeys) {
                setKeysHidden(true);
                setForceKeys(false);
              } else {
                setKeysHidden(false);
                setForceKeys(true);
              }
            }}
          />
          <IconButton
            name={fullscreen ? 'minimize' : 'maximize'}
            size="sm"
            fill="text"
            aria-label={fullscreen ? 'Exit full screen' : 'Full screen'}
            title={fullscreen ? 'Exit full screen' : 'Full screen'}
            onClick={() => setFullscreen((value) => !value)}
          />
        </div>
      </div>

      {findOpen ? (
        <div className={styles.findBar}>
          <Input
            value={findQuery}
            autoFocus
            placeholder="Find in buffer"
            aria-label="Find in buffer"
            onChange={(event) => setFindQuery(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === 'Enter') {
                event.preventDefault();
                runFind(event.shiftKey ? -1 : 1);
              }
            }}
          />
          <Button size="sm" variant="secondary" onClick={() => runFind(-1)}>
            Previous
          </Button>
          <Button size="sm" variant="secondary" onClick={() => runFind(1)}>
            Next
          </Button>
          <span className={styles.findStatus}>{findStatus}</span>
          <span className={styles.spacer} />
          <IconButton name="x" size="sm" fill="text" aria-label="Close find" onClick={() => setFindOpen(false)} />
        </div>
      ) : null}

      {fontBarOpen ? (
        <div className={styles.fontBar}>
          <span className={styles.fontLabel}>Text size</span>
          <IconButton
            name="minus"
            size="sm"
            fill="text"
            aria-label="Smaller text"
            title="Smaller"
            onClick={() => setFontSize((value) => Math.max(MIN_FONT_SIZE, value - 1))}
          />
          <input
            type="range"
            min={MIN_FONT_SIZE}
            max={MAX_FONT_SIZE}
            step={1}
            value={fontSize}
            className={styles.fontRange}
            aria-label="Terminal text size"
            onChange={(event) => setFontSize(Number(event.target.value))}
          />
          <IconButton
            name="plus"
            size="sm"
            fill="text"
            aria-label="Larger text"
            title="Larger"
            onClick={() => setFontSize((value) => Math.min(MAX_FONT_SIZE, value + 1))}
          />
          <span className={styles.fontValue}>{fontSize}px</span>
        </div>
      ) : null}

      {record && (state === 'open' || state === 'reattached') ? (
        <div className={styles.recordBanner} role="status">
          <span className={styles.recordDot} />
          Recording this session
        </div>
      ) : null}

      {error ? (
        <div className={styles.error} role="alert">
          <span>{error}</span>
          {overlayAction ? (
            <Button size="sm" variant="secondary" onClick={overlayAction.onClick}>
              {overlayAction.label}
            </Button>
          ) : null}
        </div>
      ) : null}

      <div className={styles.screenWrap}>
        <div ref={hostRef} className={styles.screen} onClick={() => terminalRef.current?.focus()} />
        {disconnected ? (
          <div className={styles.overlay}>
            <div className={styles.overlayCard}>
              <div className={styles.overlayTitle}>{overlayTitle}</div>
              <div className={styles.overlayDesc}>{overlayDesc}</div>
              {overlayAction ? (
                <Button variant="primary" size="sm" onClick={overlayAction.onClick}>
                  {overlayAction.label}
                </Button>
              ) : null}
            </div>
          </div>
        ) : null}
      </div>

      {showKeys ? (
        <div
          className={cx(styles.keybar, keyboardInset > 0 ? styles.keybarDocked : styles.keybarInline)}
          style={keyboardInset > 0 ? { bottom: keyboardInset } : undefined}
          role="toolbar"
          aria-label="On-screen keys"
        >
          <div className={styles.keyScroll}>
            {KEYBAR.map((key) => (
              <button
                key={key.id}
                type="button"
                className={cx(styles.key, key.modifier && modifier === key.modifier && styles.keyActive)}
                aria-pressed={key.modifier ? modifier === key.modifier : undefined}
                onClick={() => pressKey(key)}
              >
                {key.label}
              </button>
            ))}
          </div>
          <IconButton
            name="chevron-down"
            size="sm"
            fill="text"
            aria-label="Hide on-screen keys"
            title="Hide on-screen keys"
            onClick={() => {
              setKeysHidden(true);
              setForceKeys(false);
            }}
          />
        </div>
      ) : null}

      {keyboardInset > 0 && keysHidden ? (
        <button
          type="button"
          className={styles.keyHandle}
          style={{ bottom: keyboardInset }}
          aria-label="Show on-screen keys"
          onClick={() => setKeysHidden(false)}
        >
          <Icon name="chevron-up" size="sm" />
        </button>
      ) : null}

      <Modal title="Session details" isOpen={detailsOpen} onDismiss={() => setDetailsOpen(false)} width={520}>
        <dl className={styles.details}>
          <dt>Device</dt>
          <dd>{[deviceName, model, osVersion ? `Android ${osVersion}` : null].filter(Boolean).join(' · ')}</dd>
          <dt>IMEI</dt>
          <dd className={styles.mono}>{deviceId}</dd>
          <dt>User</dt>
          <dd>{user?.name || user?.email || 'user'} · {role}</dd>
          <dt>Grant</dt>
          <dd className={styles.grant}>devices.shell.write</dd>
          <dt>Session</dt>
          <dd className={styles.mono}>{sessionLabel}</dd>
          <dt>State</dt>
          <dd>{stateLabel}</dd>
          <dt>Recording</dt>
          <dd>{record ? 'on' : 'off'}</dd>
          <dt>Expires</dt>
          <dd>{expiresAt ? new Date(expiresAt).toLocaleString() : 'idle TTL only'}</dd>
          <dt>Size</dt>
          <dd>{size.cols}×{size.rows}</dd>
        </dl>
      </Modal>

      <AdbToggleDialog imei={deviceId} isOpen={adbOpen} onDismiss={() => setAdbOpen(false)} />
      <TerminalApprovalDialog
        approval={approval}
        isOpen={approval.status === 'needed' && approval.approvalId === null}
      />
      <LocalModeDialog
        deviceId={deviceId}
        isOpen={localDialogOpen}
        onDismiss={() => setLocalDialogOpen(false)}
        onChanged={(state) => {
          if (state === 'revoked') {
            setLocalRevoked(true);
          } else {
            setLocalRevoked(false);
            setLocalRefresh((value) => value + 1);
          }
        }}
      />
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  wrap: css({
    display: 'flex',
    flexDirection: 'column',
    flex: 1,
    minHeight: 0,
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    overflow: 'hidden',
    background: '#0f0f0f',
  }),
  wrapFull: css({
    position: 'fixed',
    inset: 0,

    zIndex: theme.zIndex.modalBackdrop - 2,
    padding: theme.spacing(1),
    borderRadius: 0,
    border: 'none',
    background: theme.colors.background.page,
  }),
  bar: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    padding: `${theme.spacing(0.75)} ${theme.spacing(1.5)}`,
    borderBottom: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.elevated,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  barId: css({ display: 'inline-flex', alignItems: 'center', gap: theme.spacing(0.5), minWidth: 0 }),
  barUser: css({ color: theme.colors.primary.text, fontWeight: theme.typography.fontWeightMedium }),
  barAt: css({ color: theme.colors.text.disabled }),
  barHost: css({ color: theme.colors.text.primary, fontWeight: theme.typography.fontWeightMedium }),
  barSep: css({ color: theme.colors.text.disabled }),
  barDev: css({
    fontFamily: "'JetBrains Mono', monospace",
    color: theme.colors.text.secondary,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
  }),
  spacer: css({ flex: 1 }),
  notice: css({ color: theme.colors.success.text, fontSize: theme.typography.sm.fontSize, whiteSpace: 'nowrap' }),
  actions: css({ display: 'inline-flex', alignItems: 'center', gap: 2 }),
  activeIcon: css({ color: theme.colors.primary.text }),
  findBar: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    padding: `${theme.spacing(0.75)} ${theme.spacing(1.5)}`,
    borderBottom: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.elevated,
  }),
  findStatus: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary, whiteSpace: 'nowrap' }),
  fontBar: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    padding: `${theme.spacing(0.5)} ${theme.spacing(1.5)}`,
    borderBottom: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.elevated,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
  fontLabel: css({ whiteSpace: 'nowrap' }),
  fontRange: css({ flex: 1, minWidth: 120, accentColor: theme.colors.primary.main }),
  fontValue: css({
    fontFamily: "'JetBrains Mono', monospace",
    minWidth: 44,
    textAlign: 'right',
    color: theme.colors.text.primary,
  }),
  localBadge: css({
    marginLeft: theme.spacing(0.5),
    padding: '0 6px',
    borderRadius: 999,
    border: `1px solid ${theme.colors.success.text}`,
    color: theme.colors.success.text,
    fontSize: 10,
    textTransform: 'uppercase',
    letterSpacing: '0.05em',
  }),
  recordBanner: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(0.75),
    padding: `${theme.spacing(0.5)} ${theme.spacing(1)}`,
    borderLeft: `3px solid ${theme.colors.warning.text}`,
    background: theme.colors.background.secondary,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
  recordDot: css({
    width: 8,
    height: 8,
    borderRadius: '50%',
    background: theme.colors.warning.text,
  }),
  error: css({
    padding: `${theme.spacing(0.5)} ${theme.spacing(1.5)}`,
    color: theme.colors.error.text,
    fontSize: theme.typography.sm.fontSize,
    borderBottom: `1px solid ${theme.colors.border.weak}`,
  }),
  screenWrap: css({ position: 'relative', flex: 1, minHeight: 0 }),
  screen: css({
    height: '100%',
    minHeight: 0,
    padding: 0,

    touchAction: 'none',
    overscrollBehavior: 'contain',
    '& .xterm': { height: '100%' },

    '& .xterm-viewport': { overflow: 'hidden' },

    '& .xterm-scrollable-element': { right: '0 !important' },
    '& .xterm-scrollable-element > .scrollbar': { display: 'none !important' },
  }),
  overlay: css({
    position: 'absolute',
    inset: 0,
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'center',
    background: 'rgba(15, 15, 15, 0.82)',
    padding: theme.spacing(2),
  }),
  overlayCard: css({
    maxWidth: 460,
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    gap: theme.spacing(1),
    textAlign: 'center',
    padding: theme.spacing(2.5),
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.elevated,
  }),
  overlayTitle: css({
    fontSize: theme.typography.lg.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  overlayDesc: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary, lineHeight: 1.55 }),
  keybar: css({
    display: 'flex',
    alignItems: 'center',
    gap: 4,
    padding: `${theme.spacing(0.5)} ${theme.spacing(0.75)}`,
    background: theme.colors.background.elevated,
  }),
  keybarInline: css({ borderTop: `1px solid ${theme.colors.border.weak}` }),
  keybarDocked: css({
    position: 'fixed',
    left: 0,
    right: 0,
    zIndex: theme.zIndex.modalBackdrop - 1,
    borderTop: `1px solid ${theme.colors.border.medium}`,
    boxShadow: theme.shadows.z2,
  }),
  keyScroll: css({
    display: 'flex',
    alignItems: 'center',
    gap: 4,
    flex: 1,
    minWidth: 0,
    overflowX: 'auto',
    overflowY: 'hidden',
    touchAction: 'pan-x',
    scrollbarWidth: 'thin',
  }),
  key: css({
    flex: '0 0 auto',
    minWidth: 46,
    height: 38,
    padding: `0 ${theme.spacing(1)}`,
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.sm,
    background: theme.colors.background.primary,
    color: theme.colors.text.primary,
    fontFamily: "'JetBrains Mono', monospace",
    fontSize: theme.typography.sm.fontSize,
    cursor: 'pointer',
    '&:hover': { background: theme.colors.action.hover, borderColor: theme.colors.border.strong },
    '&:active': { background: theme.colors.action.selected },
  }),
  keyActive: css({ background: theme.colors.action.selected, borderColor: theme.colors.primary.main }),
  keyHandle: css({
    position: 'fixed',
    right: 10,
    zIndex: theme.zIndex.modalBackdrop - 1,
    width: 44,
    height: 30,
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    border: `1px solid ${theme.colors.border.medium}`,
    borderBottom: 'none',
    borderRadius: `${theme.shape.radius.sm} ${theme.shape.radius.sm} 0 0`,
    background: theme.colors.background.elevated,
    color: theme.colors.text.primary,
    cursor: 'pointer',
  }),
  details: css({
    display: 'grid',
    gridTemplateColumns: 'auto 1fr',
    gap: `${theme.spacing(0.75)} ${theme.spacing(2)}`,
    margin: 0,
    fontSize: theme.typography.sm.fontSize,
    '& dt': { color: theme.colors.text.disabled, textTransform: 'uppercase', letterSpacing: '0.05em', fontSize: 11 },
    '& dd': { margin: 0, color: theme.colors.text.primary, overflowWrap: 'anywhere' },
  }),
  grant: css({ color: theme.colors.primary.text }),
  mono: css({ fontFamily: "'JetBrains Mono', monospace" }),
  dot: css({ width: 8, height: 8, borderRadius: '50%', display: 'inline-block', flex: '0 0 auto' }),
});
