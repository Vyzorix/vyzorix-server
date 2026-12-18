import { useCallback, useEffect, useRef, useState } from 'react';
import {
  PTY_CHANNEL,
  PtyFrameType,
  decodeFrame,
  decodeSessionData,
  encodeControl,
  encodeDataFrame,
  parseServerMessage,
} from './frames';
import { ensureLocalChannel, localWsUrl } from './local-mode';
import { getFormatterClient, type FormatterSession } from './ptyfmt';
import type { LocalChannel } from './local-crypto';
import { ensureServerChannel } from '@/lib/api/channel';
import type { LocalGrant } from './local-mode';

export type TerminalState = 'idle' | 'connecting' | 'open' | 'reattached' | 'closed' | 'error';

export type TerminalFailureCode =
  | 'offline'
  | 'limit'
  | 'duplicate'
  | 'expired'
  | 'idle'
  | 'capability'
  | 'confirmation'
  | 'unknown';

export interface TerminalFailure {
  code: TerminalFailureCode;
  message: string;
}

const FAILURES: { pattern: RegExp; code: TerminalFailureCode; message: string }[] = [
  { pattern: /offline/i, code: 'offline', message: 'The device is offline. Reconnect when it comes back.' },
  { pattern: /limit reached/i, code: 'limit', message: 'This device already has four live sessions. Close one to open another.' },
  { pattern: /already in use/i, code: 'duplicate', message: 'That session is already open. Reattach it from Sessions.' },
  { pattern: /capability/i, code: 'capability', message: 'Your role cannot open a shell on this device.' },
  { pattern: /expired/i, code: 'expired', message: 'This session reached its time limit. Open a new one to continue.' },
  {
    pattern: /mfa|confirmation|step.?up/i,
    code: 'confirmation',
    message: 'This needs a second factor. Complete the confirmation prompt to continue.',
  },
];

export function terminalFailure(message: string): TerminalFailure {
  for (const failure of FAILURES) {
    if (failure.pattern.test(message)) return { code: failure.code, message: failure.message };
  }

  return { code: 'unknown', message: message || 'The terminal connection failed.' };
}

export function terminalCloseFailure(reason: string): TerminalFailure | null {
  if (reason === 'session_expired') {
    return { code: 'expired', message: 'This session reached its time limit. Open a new one to continue.' };
  }
  if (reason === 'idle_timeout') {
    return { code: 'idle', message: 'This session closed after 15 minutes without input. Open a new one to continue.' };
  }

  return null;
}

const MAX_RECONNECT_ATTEMPTS = 8;
const ACK_DELAY_MS = 20;

export function createSessionId(): string {
  if (typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  const bytes = new Uint8Array(16);
  crypto.getRandomValues(bytes);
  bytes[6] = ((bytes[6] ?? 0) & 0x0f) | 0x40;
  bytes[8] = ((bytes[8] ?? 0) & 0x3f) | 0x80;
  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

function terminalUrl(
  deviceId: string,
  token: string | null,
  sessionId: string,
  e2eChannelId?: string,
  approvalId?: string | null,
): string {
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  const query = [
    token ? `confirmation_token=${encodeURIComponent(token)}` : '',
    sessionId ? `session_id=${encodeURIComponent(sessionId)}` : '',
    e2eChannelId ? `e2e=${encodeURIComponent(e2eChannelId)}` : '',
    approvalId ? `approval=${encodeURIComponent(approvalId)}` : '',
  ]
    .filter((part) => part.length > 0)
    .join('&');

  return `${protocol}//${window.location.host}/v1/dashboard/device/${encodeURIComponent(deviceId)}/terminal${query ? `?${query}` : ''}`;
}

export interface UseTerminalSocketOptions {
  deviceId: string | null;
  enabled: boolean;
  sessionId?: string;
  record?: boolean;
  ttlSeconds?: number;

  highlight?: boolean;
  localGrant?: LocalGrant | null;
  confirmationToken?: () => Promise<string | null>;
  /** A second administrator's approval for this terminal, when the policy needs one. */
  approvalId?: string | null;
  onData: (data: Uint8Array, done: () => void) => void;
  onError?: (failure: TerminalFailure) => void;
}

export interface TerminalSocket {
  state: TerminalState;
  sessionId: string;
  expiresAt: number | null;
  sendInput: (data: Uint8Array) => void;
  resize: (rows: number, cols: number) => void;
  setHighlight: (highlight: boolean) => void;
  reconnect: () => void;
  close: () => void;
}

export function useTerminalSocket({
  deviceId,
  enabled,
  sessionId: providedSessionId,
  record = false,
  ttlSeconds,
  highlight = true,
  localGrant = null,
  confirmationToken,
  approvalId = null,
  onData,
  onError,
}: UseTerminalSocketOptions): TerminalSocket {
  const [state, setState] = useState<TerminalState>('idle');
  const [expiresAt, setExpiresAt] = useState<number | null>(null);
  const [nonce, setNonce] = useState(0);
  const sessionIdRef = useRef('');

  const openedRef = useRef(false);
  const socketRef = useRef<WebSocket | null>(null);
  const attemptsRef = useRef(0);
  const reattachedRef = useRef(false);
  const intentionalRef = useRef(false);
  const reconnectTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const ackTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const pendingAcksRef = useRef(0);
  const callbacksRef = useRef({ onData, onError });
  const tokenProviderRef = useRef(confirmationToken);
  const highlightRef = useRef(highlight);
  const localGrantRef = useRef(localGrant);
  const approvalIdRef = useRef(approvalId);
  const formatterRef = useRef<FormatterSession | null>(null);
  const sendRef = useRef<(payload: string | Uint8Array) => void>(() => {});

  callbacksRef.current = { onData, onError };
  tokenProviderRef.current = confirmationToken;
  highlightRef.current = highlight;
  localGrantRef.current = localGrant;
  approvalIdRef.current = approvalId;

  useEffect(() => {
    if (!enabled || !deviceId) {
      setState('idle');
      return;
    }

    sessionIdRef.current = providedSessionId ?? createSessionId();
    openedRef.current = false;
    setExpiresAt(null);
    attemptsRef.current = 0;
    reattachedRef.current = false;
    intentionalRef.current = false;
    pendingAcksRef.current = 0;
    let disposed = false;

    const scheduleAck = (socket: WebSocket) => {
      if (ackTimerRef.current !== null) return;
      ackTimerRef.current = setTimeout(() => {
        ackTimerRef.current = null;
        const credits = pendingAcksRef.current;
        pendingAcksRef.current = 0;
        if (credits > 0 && socket.readyState === WebSocket.OPEN) {
          send(encodeControl({ type: 'pty_ack', sessionId: sessionIdRef.current, credits }));
        }
      }, ACK_DELAY_MS);
    };

    let codec: {
      seal: (bytes: Uint8Array) => Promise<Uint8Array>;
      open: (bytes: Uint8Array) => Promise<Uint8Array | null>;
    } | null = null;
    let localChannel: LocalChannel | null = null;
    let sendQueue: Promise<void> = Promise.resolve();
    let socket: WebSocket | null = null;

    const send = (payload: string | Uint8Array) => {
      if (!codec) {
        if (socket?.readyState === WebSocket.OPEN) socket.send(payload as string | BufferSource);
        return;
      }

      const bytes =
        typeof payload === 'string' ? new TextEncoder().encode(payload) : payload;
      const active = codec;
      sendQueue = sendQueue.then(async () => {
        const sealed = await active.seal(bytes);
        if (socket?.readyState === WebSocket.OPEN) socket.send(sealed as unknown as BufferSource);
      });
    };

    const sendControl = (message: Record<string, unknown>) => send(JSON.stringify(message));

    sendRef.current = send;

    const handleText = (text: string) => {
      const message = parseServerMessage(text);
      if (!message) return;
      if (message.type === 'pty_opened') {
        openedRef.current = true;
        setExpiresAt(typeof message.expiresAt === 'number' ? message.expiresAt : null);

        if (reattachedRef.current) formatterRef.current?.reset();
        setState(reattachedRef.current ? 'reattached' : 'open');
        reattachedRef.current = false;
      } else if (message.type === 'pty_closed') {
        openedRef.current = false;
        intentionalRef.current = true;
        const failure = terminalCloseFailure(message.reason ?? '');
        if (failure) callbacksRef.current.onError?.(failure);
        setState('closed');
      } else if (message.type === 'hello_ok') {

        sendControl({
          type: 'pty_open',
          sessionId: sessionIdRef.current,
          record,
          highlight: highlightRef.current,
          ...(ttlSeconds && ttlSeconds > 0 ? { ttlSeconds } : {}),
        });
      } else {
        const failure = terminalFailure(message.error ?? '');
        callbacksRef.current.onError?.(failure);

        if (failure.code === 'offline' && attemptsRef.current < MAX_RECONNECT_ATTEMPTS) {
          const delay = Math.min(500 * 2 ** attemptsRef.current, 10_000);
          attemptsRef.current += 1;
          reattachedRef.current = true;
          setState('connecting');
          reconnectTimerRef.current = setTimeout(() => void connect(), delay);
        } else {
          setState('error');
        }
      }
    };

    const handleFrame = (bytes: Uint8Array) => {
      let frame;
      try {
        frame = decodeFrame(bytes);
      } catch {
        return;
      }
      if (frame.channel !== PTY_CHANNEL || frame.type !== PtyFrameType.Data) return;

      const session = decodeSessionData(frame.payload);
      if (session.sessionId !== sessionIdRef.current) return;

      const deliver = (data: Uint8Array) => {
        if (disposed) return;
        callbacksRef.current.onData(data, () => {
          pendingAcksRef.current += 1;
          if (socket) scheduleAck(socket);
        });
      };

      const formatter = formatterRef.current;
      if (!formatter) {
        deliver(session.data);
        return;
      }
      void formatter.format(session.data).then(deliver, () => deliver(session.data));
    };

    const connect = async () => {
      if (disposed) return;
      setState('connecting');

      let token: string | null = null;
      const provider = tokenProviderRef.current;
      if (provider && !openedRef.current) {
        try {
          token = await provider();
        } catch (e) {
          if (disposed) return;
          setState('error');
          callbacksRef.current.onError?.(terminalFailure(e instanceof Error ? e.message : String(e)));
          return;
        }
      }
      if (disposed) return;

      const grant = localGrantRef.current;
      let e2eChannelId: string | undefined;
      if (grant) {
        try {
          localChannel = await ensureLocalChannel(grant.deviceId);
        } catch (e) {
          if (disposed) return;
          setState('error');
          callbacksRef.current.onError?.(terminalFailure(e instanceof Error ? e.message : String(e)));
          return;
        }
        codec = {
          seal: (bytes) => localChannel!.seal('ws', bytes),
          open: (bytes) => localChannel!.open('ws', bytes),
        };
        if (!formatterRef.current) {
          const formatter = getFormatterClient().create(highlightRef.current);
          formatter?.onFlush((output) => {
            if (!disposed) callbacksRef.current.onData(output, () => {});
          });
          formatterRef.current = formatter;
        }
      } else {
        localChannel = null;
        try {
          const serverChannel = await ensureServerChannel();
          if (serverChannel) {
            codec = { seal: serverChannel.seal, open: serverChannel.open };
            e2eChannelId = serverChannel.channelId;
          }
        } catch (e) {
          if (disposed) return;
          setState('error');
          callbacksRef.current.onError?.(terminalFailure(e instanceof Error ? e.message : String(e)));
          return;
        }
      }
      if (disposed) return;

      const ws = new WebSocket(
        localChannel
          ? localWsUrl(localChannel)
          : terminalUrl(deviceId, token, sessionIdRef.current, e2eChannelId, approvalIdRef.current),
      );
      socket = ws;
      socketRef.current = ws;
      ws.binaryType = 'arraybuffer';
      sendQueue = Promise.resolve();

      ws.onopen = () => {
        if (localChannel) {

          sendControl({ type: 'hello', grant: grant?.token ?? '' });
          return;
        }
        sendControl({
          type: 'pty_open',
          sessionId: sessionIdRef.current,
          record,
          highlight: highlightRef.current,
          ...(ttlSeconds && ttlSeconds > 0 ? { ttlSeconds } : {}),
        });
      };

      ws.onmessage = (event) => {
        if (!codec) {
          if (typeof event.data === 'string') {
            handleText(event.data);
            return;
          }
          handleFrame(new Uint8Array(event.data as ArrayBuffer));
          return;
        }

        if (typeof event.data === 'string') return;
        const active = codec;
        void active
          .open(new Uint8Array(event.data as ArrayBuffer))
          .then((opened) => {
            if (!opened || opened.length === 0) return;
            if (opened[0] === PTY_CHANNEL) {
              handleFrame(opened);
            } else {
              handleText(new TextDecoder().decode(opened));
            }
          });
      };

      ws.onclose = () => {
        if (disposed || intentionalRef.current) {
          setState('closed');
          return;
        }
        if (attemptsRef.current >= MAX_RECONNECT_ATTEMPTS) {
          setState('error');
          callbacksRef.current.onError?.(terminalFailure('Terminal connection lost.'));
          return;
        }
        const delay = Math.min(500 * 2 ** attemptsRef.current, 10_000);
        attemptsRef.current += 1;
        reattachedRef.current = true;
        setState('connecting');
        reconnectTimerRef.current = setTimeout(() => void connect(), delay);
      };
    };

    void connect();

    return () => {
      disposed = true;
      intentionalRef.current = true;
      if (reconnectTimerRef.current !== null) clearTimeout(reconnectTimerRef.current);
      if (ackTimerRef.current !== null) clearTimeout(ackTimerRef.current);
      formatterRef.current?.release();
      formatterRef.current = null;

      socketRef.current?.close();
      socketRef.current = null;
    };
  }, [deviceId, enabled, providedSessionId, record, ttlSeconds, nonce, localGrant?.token, approvalId]);

  useEffect(() => {

    const closeOnPageHide = () => {
      const socket = socketRef.current;
      if (socket && socket.readyState === WebSocket.OPEN) {

        sendRef.current(
          encodeControl({ type: 'pty_close', sessionId: sessionIdRef.current, reason: 'page_closed' }),
        );
      }
      socket?.close();
    };
    window.addEventListener('pagehide', closeOnPageHide);
    return () => window.removeEventListener('pagehide', closeOnPageHide);
  }, []);

  const sendInput = useCallback((data: Uint8Array) => {
    if (!socketRef.current || socketRef.current.readyState !== WebSocket.OPEN) return;

    formatterRef.current?.typed(data);
    sendRef.current(encodeDataFrame(sessionIdRef.current, data));
  }, []);

  const resize = useCallback((rows: number, cols: number) => {
    if (!socketRef.current || socketRef.current.readyState !== WebSocket.OPEN) return;
    sendRef.current(encodeControl({ type: 'pty_resize', sessionId: sessionIdRef.current, rows, cols }));
  }, []);

  const setHighlight = useCallback((value: boolean) => {
    highlightRef.current = value;
    const formatter = formatterRef.current;
    if (formatter) {
      formatter.setHighlight(value);
      return;
    }
    if (!socketRef.current || socketRef.current.readyState !== WebSocket.OPEN) return;
    sendRef.current(
      encodeControl({ type: 'pty_options', sessionId: sessionIdRef.current, highlight: value }),
    );
  }, []);

  const reconnect = useCallback(() => {
    setNonce((value) => value + 1);
  }, []);

  const close = useCallback(() => {
    intentionalRef.current = true;
    const socket = socketRef.current;
    if (socket && socket.readyState === WebSocket.OPEN) {
      sendRef.current(
        encodeControl({ type: 'pty_close', sessionId: sessionIdRef.current, reason: 'user_closed' }),
      );
    }
    socket?.close();
    socketRef.current = null;
    setState('closed');
  }, []);

  return { state, sessionId: sessionIdRef.current, expiresAt, sendInput, resize, setHighlight, reconnect, close };
}
