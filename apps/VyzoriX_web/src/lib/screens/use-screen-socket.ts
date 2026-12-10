import { useCallback, useEffect, useRef, useState } from 'react';
import {
  decodeScreenFrame,
  parseScreenConfig,
  ScreenFrameType,
  SCREEN_CHANNEL,
  splitScreenId,
} from '@/lib/screens/frames';
import { ensureLocalChannel, getLocalGrant, localWsUrl } from '@/lib/terminal/local-mode';
import type { LocalChannel } from '@/lib/terminal/local-crypto';

export type ScreenSocketState = 'idle' | 'connecting' | 'open' | 'error';

export interface ScreenControl {
  type: string;
  screenId?: string;
  displayId?: number;
  width?: number;
  height?: number;
  dpi?: number;
  tier?: number;
  mechanism?: string;
  codec?: string;
  code?: string;
  detail?: string;
  reason?: string;
}

export interface UseScreenSocketOptions {
  deviceId: string | null;
  enabled: boolean;
  onVideo: (screenId: string, bytes: Uint8Array) => void;
  onConfig?: (screenId: string, csd0: Uint8Array, csd1: Uint8Array) => void;
  onControl?: (message: ScreenControl) => void;
}

export interface ScreenSocket {
  state: ScreenSocketState;
  error: string | null;
  openScreen: (args: {
    screenId: string;
    packageName: string;
    width?: number;
    height?: number;
    dpi?: number;
  }) => void;
  closeScreen: (screenId: string) => void;
  sendInput: (screenId: string, bytes: Uint8Array) => void;
}

export function useScreenSocket({
  deviceId,
  enabled,
  onVideo,
  onConfig,
  onControl,
}: UseScreenSocketOptions): ScreenSocket {
  const [state, setState] = useState<ScreenSocketState>('idle');
  const [error, setError] = useState<string | null>(null);
  const socketRef = useRef<WebSocket | null>(null);
  const channelRef = useRef<LocalChannel | null>(null);
  const sendQueueRef = useRef<Promise<void>>(Promise.resolve());
  const pendingRef = useRef<
    Array<{ screenId: string; packageName: string; width?: number; height?: number; dpi?: number }>
  >([]);
  const callbacksRef = useRef({ onVideo, onConfig, onControl });
  callbacksRef.current = { onVideo, onConfig, onControl };

  const sendControl = useCallback((message: Record<string, unknown>) => {
    const channel = channelRef.current;
    const socket = socketRef.current;
    if (!channel || !socket || socket.readyState !== WebSocket.OPEN) return;

    const bytes = new TextEncoder().encode(JSON.stringify(message));
    sendQueueRef.current = sendQueueRef.current.then(async () => {
      const sealed = await channel.seal('ws', bytes);
      if (socket.readyState === WebSocket.OPEN) socket.send(sealed as unknown as BufferSource);
    });
  }, []);

  const sendInput = useCallback(
    (screenId: string, bytes: Uint8Array) => {
      const channel = channelRef.current;
      const socket = socketRef.current;
      if (!channel || !socket || socket.readyState !== WebSocket.OPEN) return;

      sendQueueRef.current = sendQueueRef.current.then(async () => {
        const sealed = await channel.seal('ws', bytes);
        if (socket.readyState === WebSocket.OPEN) socket.send(sealed as unknown as BufferSource);
      });

      void screenId;
    },
    [],
  );

  const openScreen = useCallback(
    (args: { screenId: string; packageName: string; width?: number; height?: number; dpi?: number }) => {
      if (state !== 'open') {
        pendingRef.current.push(args);

        return;
      }
      sendControl({
        type: 'screens_open',
        screenId: args.screenId,
        package: args.packageName,
        width: args.width ?? 720,
        height: args.height ?? 1280,
        dpi: args.dpi ?? 320,
        codec: 'h264',
      });
    },
    [sendControl, state],
  );

  const closeScreen = useCallback(
    (screenId: string) => {
      sendControl({ type: 'screens_close', screenId, reason: 'user' });
    },
    [sendControl],
  );

  useEffect(() => {
    if (!enabled || !deviceId) {
      setState('idle');
      return;
    }

    let disposed = false;
    setState('connecting');
    setError(null);

    const connect = async () => {
      const grant = getLocalGrant();
      if (!grant || grant.deviceId !== deviceId) {
        setError('local mode is not enabled for this device');
        setState('error');

        return;
      }

      let channel: LocalChannel;
      try {
        channel = await ensureLocalChannel(deviceId);
      } catch (e) {
        if (disposed) return;
        setError(e instanceof Error ? e.message : String(e));
        setState('error');

        return;
      }
      if (disposed) return;
      channelRef.current = channel;

      const ws = new WebSocket(localWsUrl(channel));
      socketRef.current = ws;
      ws.binaryType = 'arraybuffer';

      ws.onopen = () => {
        sendQueueRef.current = Promise.resolve();
        sendControl({ type: 'hello', grant: grant.token });
      };

      ws.onmessage = (event) => {
        if (typeof event.data === 'string') return;
        void channel.open('ws', new Uint8Array(event.data as ArrayBuffer)).then((opened) => {
          if (!opened || opened.length === 0) return;
          if (opened[0] === SCREEN_CHANNEL) {
            try {
              const frame = decodeScreenFrame(opened);
              if (frame.type === ScreenFrameType.VideoConfig) {
                const config = parseScreenConfig(frame.payload);
                callbacksRef.current.onConfig?.(config.screenId, config.csd0, config.csd1);
              } else if (
                frame.type === ScreenFrameType.VideoFrame ||
                frame.type === ScreenFrameType.JpegFrame
              ) {
                const { screenId, body } = splitScreenId(frame.payload);
                callbacksRef.current.onVideo(screenId, body);
              }
            } catch {}

            return;
          }

          let message: ScreenControl;
          try {
            message = JSON.parse(new TextDecoder().decode(opened)) as ScreenControl;
          } catch {
            return;
          }
          if (message.type === 'hello_ok') {
            setState('open');
            for (const pending of pendingRef.current.splice(0)) {
              sendControl({
                type: 'screens_open',
                screenId: pending.screenId,
                package: pending.packageName,
                width: pending.width ?? 720,
                height: pending.height ?? 1280,
                dpi: pending.dpi ?? 320,
                codec: 'h264',
              });
            }
          }
          callbacksRef.current.onControl?.(message);
        });
      };

      ws.onerror = () => {
        if (disposed) return;
        setError('the screen socket failed');
        setState('error');
      };

      ws.onclose = () => {
        if (disposed) return;
        setState((previous) => (previous === 'error' ? 'error' : 'idle'));
      };
    };

    void connect();

    return () => {
      disposed = true;
      socketRef.current?.close();
      socketRef.current = null;
      channelRef.current = null;
    };
  }, [deviceId, enabled, sendControl]);

  return { state, error, openScreen, closeScreen, sendInput };
}
