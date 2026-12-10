import type {
  ConnectivityConfig,
  ConnectivityMonitor,
  ConnectivityCallback,
  NetworkState,
  QueuedRequest,
} from './connectivity.types';

import { DEFAULT_CONNECTIVITY_CONFIG } from './connectivity.types';

const STORAGE_KEY = 'vyzorix_offline_queue';

/** How often an idle page re-probes the server, so a lost connection is noticed. */
const HEARTBEAT_INTERVAL_MS = 30_000;

interface SerializedRequest {
  id: string;
  method: string;
  url: string;
  data?: unknown;
  params?: Record<string, unknown>;
  headers?: Record<string, string>;
  timestamp: number;
}

interface NetInfoModule {
  addEventListener: (
    listener: (state: { isConnected: boolean | null }) => void,
  ) => () => void;
  fetch: () => Promise<{ isConnected: boolean | null }>;
}

function loadNetInfo(): Promise<NetInfoModule> {
  const specifier = '@react-native-community/netinfo';
  return import( specifier).then((mod) => {
    const m = mod as { default?: NetInfoModule } & NetInfoModule;
    return m.default ?? m;
  });
}

function generateRequestId(): string {
  return `req_${Date.now()}_${Math.random().toString(36).substring(2, 9)}`;
}

function saveQueueToStorage(queue: Map<string, QueuedRequest>): void {
  if (typeof localStorage === 'undefined') return;
  const serialized: SerializedRequest[] = [];
  queue.forEach((req) => {
    serialized.push({
      id: req.id,
      method: req.method,
      url: req.url,
      data: req.data,
      params: req.params,
      headers: req.headers,
      timestamp: req.timestamp,
    });
  });
  localStorage.setItem(STORAGE_KEY, JSON.stringify(serialized));
}

function loadQueueFromStorage(): SerializedRequest[] {
  if (typeof localStorage === 'undefined') return [];
  try {
    const stored = localStorage.getItem(STORAGE_KEY);
    if (!stored) return [];
    return JSON.parse(stored);
  } catch {
    return [];
  }
}

function clearStorage(): void {
  if (typeof localStorage === 'undefined') return;
  localStorage.removeItem(STORAGE_KEY);
}

function getBrowserOnlineStatus(): boolean {
  return typeof navigator !== 'undefined' ? navigator.onLine : true;
}

function isReactNative(): boolean {
  return typeof navigator !== 'undefined' && (navigator as { product?: string }).product === 'ReactNative';
}

function setupWebListeners(onChange: (online: boolean) => void): () => void {
  if (typeof window === 'undefined') return () => {};
  const handleOnline = (): void => onChange(true);
  const handleOffline = (): void => onChange(false);
  window.addEventListener('online', handleOnline);
  window.addEventListener('offline', handleOffline);
  return () => {
    window.removeEventListener('online', handleOnline);
    window.removeEventListener('offline', handleOffline);
  };
}

function setupReactNativeListeners(onChange: (online: boolean) => void): () => void {
  if (!isReactNative()) return () => {};

  let unsubscribe: (() => void) | null = null;
  let cancelled = false;

  void (async () => {
    try {
      const NetInfo = await loadNetInfo();
      if (cancelled) return;
      unsubscribe = NetInfo.addEventListener((state) => {
        onChange(state.isConnected ?? true);
      });
    } catch {

    }
  })();

  return () => {
    cancelled = true;
    if (typeof unsubscribe === 'function') unsubscribe();
  };
}

async function checkWebConnectivity(): Promise<boolean> {
  if (typeof window === 'undefined') return true;
  try {
    const controller = new AbortController();
    const timeoutId = setTimeout(() => controller.abort(), 5000);
    // GET, not HEAD: the proxy serves /health as a GET route only, so a HEAD probe
    // answered 404 and the monitor concluded the server was unreachable while it was
    // perfectly healthy. A probe must use the method the endpoint actually supports.
    const response = await fetch(`${window.location.origin}/health`, {
      method: 'GET',
      cache: 'no-cache',
      signal: controller.signal,
    });
    clearTimeout(timeoutId);

    // A 404 or a 500 means the server answered: it is reachable, just unhappy. Only a
    // gateway failure (the proxy cannot reach the API) or a transport failure means the
    // server itself is unreachable. This is the reachability question, not a health check.
    if (response.status === 502 || response.status === 503 || response.status === 504) {
      return false;
    }

    return true;
  } catch {
    // The request never completed: DNS failure, a captive portal, or the timeout fired.
    // That is a reachability failure. It is NOT necessarily a lost network: the browser can
    // be online with a dead server, which is exactly the case the banner must distinguish.
    //
    // It must NOT fall back to `navigator.onLine`: that flag is true behind a captive portal
    // and behind a server that has died, which is the case the heartbeat exists to catch.
    return false;
  }
}

async function checkReactNativeConnectivity(): Promise<boolean> {
  if (!isReactNative()) return checkWebConnectivity();
  try {
    const NetInfo = await loadNetInfo();
    const state = await NetInfo.fetch();
    return state.isConnected ?? true;
  } catch {
    return true;
  }
}

export function createConnectivityMonitor(
  config: Partial<ConnectivityConfig> = {}
): ConnectivityMonitor {
  const fullConfig: ConnectivityConfig = {
    ...DEFAULT_CONNECTIVITY_CONFIG,
    ...config,
  };

  let isOnline = getBrowserOnlineStatus();
  let serverReachable = isOnline;
  let state: NetworkState = {
    isOnline,
    serverReachable,
    wasOnline: serverReachable,
    lastChecked: Date.now(),
    // Not yet decided: the value above is the browser's guess, not a probe result.
    checked: false,
  };

  const subscribers = new Set<ConnectivityCallback>();
  const requestQueue = new Map<string, QueuedRequest>();
  const pendingPromises = new Map<string, { resolve: (v: unknown) => void; reject: (e: Error) => void }>();
  let isFlushing = false;

  function notifySubscribers(): void {
    subscribers.forEach((callback) => {
      try {
        callback(state);
      } catch (error) {
        console.error('[Connectivity] Subscriber error:', error);
      }
    });
  }

  function updateState(updates: Partial<NetworkState>): void {
    const prevState = { ...state };
    state = { ...state, ...updates, lastChecked: Date.now() };

    // Notify on a change of either flag: a probe that confirms the seed value still moves
    // the state from "unchecked" to "checked", and a consumer waiting for a decision needs
    // that transition. Callers must therefore pass `checked` in `updates` rather than
    // assigning it to `state` first — a pre-assignment makes prevState and state agree, so
    // this comparison sees no change and never notifies.
    if (
      prevState.isOnline !== state.isOnline ||
      prevState.serverReachable !== state.serverReachable ||
      prevState.checked !== state.checked
    ) {
      const transition =
        prevState.serverReachable === state.serverReachable
          ? `CHECKED net=${state.isOnline ? 'ONLINE' : 'OFFLINE'} server=${state.serverReachable ? 'REACHABLE' : 'UNREACHABLE'}`
          : `net=${state.isOnline ? 'ONLINE' : 'OFFLINE'} server=${prevState.serverReachable ? 'REACHABLE' : 'UNREACHABLE'} → ${state.serverReachable ? 'REACHABLE' : 'UNREACHABLE'}`;
      console.log(`[Connectivity] ${transition}`);
      notifySubscribers();

      if (state.serverReachable && !prevState.serverReachable) {
        flushQueueInternal();
      }
    }
  }

  // `checked` is optional here because the two callers mean different things. A browser
  // online/offline event is only a hint, so it leaves the decision flag alone; a transport
  // failure or success is direct evidence, so it passes checked: true and settles the state.
  function handleNetworkChange(online: boolean, checked?: boolean): void {
    isOnline = online;
    const reachable = online ? serverReachable : false;
    const updates: Partial<NetworkState> = {
      isOnline: online,
      serverReachable: reachable,
      wasOnline: reachable,
    };
    if (checked !== undefined) {
      updates.checked = checked;
    } else if (!online) {
      // An offline event is a strong signal: there is no network to reach the server.
      updates.checked = true;
    }
    updateState(updates);
  }

  async function executeRequest(request: QueuedRequest): Promise<unknown> {
    console.log(`[Connectivity] Executing ${request.method} ${request.url}`);
    const axios = (await import('axios')).default;
    const response = await axios({
      method: request.method,
      url: request.url,
      data: request.data,
      params: request.params,
      headers: request.headers,
    });
    return response.data;
  }

  async function flushQueueInternal(): Promise<void> {
    if (isFlushing || !serverReachable || requestQueue.size === 0) return;

    isFlushing = true;
    const now = Date.now();
    const requests = Array.from(requestQueue.values()).sort((a, b) => a.timestamp - b.timestamp);

    console.log(`[Connectivity] Flushing ${requests.length} queued requests`);

    for (const request of requests) {
      if (!serverReachable) break;

      const age = now - request.timestamp;
      if (fullConfig.enableStaleDetection && age > fullConfig.maxRequestAge) {
        const pending = pendingPromises.get(request.id);
        if (pending) {
          pending.reject(new Error(`Request stale (${Math.round(age / 1000)}s old)`));
          pendingPromises.delete(request.id);
        }
        requestQueue.delete(request.id);
        continue;
      }

      try {
        const result = await executeRequest(request);
        const pending = pendingPromises.get(request.id);
        if (pending) {
          pending.resolve(result);
          pendingPromises.delete(request.id);
        }
        requestQueue.delete(request.id);
      } catch (error) {
        const pending = pendingPromises.get(request.id);
        if (pending) {
          pending.reject(error as Error);
          pendingPromises.delete(request.id);
        }
        requestQueue.delete(request.id);
      }
    }

    saveQueueToStorage(requestQueue);
    isFlushing = false;
  }

  let probe: (() => void) | null = null;
  setupWebListeners((online) => {
    handleNetworkChange(online);
    // The online event is only a hint; probe the server to learn whether it is reachable.
    if (online) probe?.();
  });
  setupReactNativeListeners(handleNetworkChange);

  const stored = loadQueueFromStorage();
  if (stored.length > 0) {
    console.log(`[Connectivity] Restored ${stored.length} queued requests from storage`);
    stored.forEach((sr: SerializedRequest) => {
      requestQueue.set(sr.id, { ...sr, resolve: () => {}, reject: () => {} });
    });
    if (serverReachable) flushQueueInternal();
  }

  const monitor: ConnectivityMonitor = {
    getState(): NetworkState {
      return { ...state };
    },

    isOnline(): boolean {
      return isOnline;
    },

    isReachable(): boolean {
      return serverReachable;
    },

    subscribe(callback: ConnectivityCallback): () => void {
      subscribers.add(callback);
      callback(state);
      return () => subscribers.delete(callback);
    },

    queueRequest(request: Omit<QueuedRequest, 'id' | 'timestamp' | 'resolve' | 'reject'>): Promise<unknown> {
      if (!fullConfig.enableOfflineQueue) {
        return Promise.reject(new Error('Offline queueing is disabled'));
      }

      if (requestQueue.size >= fullConfig.maxQueueSize) {
        return Promise.reject(new Error(`Queue full (max: ${fullConfig.maxQueueSize})`));
      }

      const id = generateRequestId();

      return new Promise<unknown>((resolve, reject) => {
        pendingPromises.set(id, { resolve, reject });

        const queuedRequest: QueuedRequest = {
          ...request,
          id,
          timestamp: Date.now(),
          resolve,
          reject,
        };

        requestQueue.set(id, queuedRequest);
        saveQueueToStorage(requestQueue);

        console.log(`[Connectivity] Queued ${request.method} ${request.url} (${requestQueue.size} total)`);

        if (serverReachable) flushQueueInternal();
      });
    },

    getQueuedRequests(): QueuedRequest[] {
      return Array.from(requestQueue.values()).sort((a, b) => a.timestamp - b.timestamp);
    },

    clearQueue(): void {
      const count = requestQueue.size;
      pendingPromises.forEach((p) => p.reject(new Error('Queue cleared')));
      pendingPromises.clear();
      requestQueue.clear();
      clearStorage();
      console.log(`[Connectivity] Cleared ${count} queued requests`);
    },

    async flushQueue(): Promise<void> {
      return flushQueueInternal();
    },

    getQueueSize(): number {
      return requestQueue.size;
    },

    async checkConnectivity(): Promise<boolean> {
      if (isReactNative()) {
        const connected = await checkReactNativeConnectivity();
        handleNetworkChange(connected, true);
        return connected;
      }

      const reachable = await checkWebConnectivity();
      // The probe decides server reachability. It deliberately does not change `isOnline`:
      // the browser owns the network fact, and a dead server is not a disconnected network.
      updateState({ serverReachable: reachable, checked: true });
      return reachable;
    },

    // A transport-level failure is direct evidence the server is unreachable, so it flips
    // the state at once instead of waiting for the next probe. That is what makes the banner
    // appear while the page is open: without this, a server that died after load went
    // unnoticed until something happened to poll.
    reportRequestFailed(): void {
      const online = getBrowserOnlineStatus();
      if (serverReachable) {
        console.warn('[Connectivity] A request failed at the transport level; marking server unreachable');
      }

      updateState({
        isOnline: online,
        serverReachable: false,
        wasOnline: false,
        checked: true,
      });
    },

    // A completed request is stronger evidence than a probe: real work reached the server.
    reportRequestSucceeded(): void {
      if (!serverReachable) {
        console.info('[Connectivity] A request reached the server; marking it reachable');
      }

      updateState({
        isOnline: true,
        serverReachable: true,
        wasOnline: true,
        checked: true,
      });
    },

    startHeartbeat(intervalMs = HEARTBEAT_INTERVAL_MS): () => void {
      const timer = setInterval(() => {
        // Only probe while visible: a background tab does not need to keep a server warm,
        // and the browser throttles timers there anyway.
        if (typeof document !== 'undefined' && document.hidden) return;
        void monitor.checkConnectivity();
      }, intervalMs);

      return () => clearInterval(timer);
    },

    // Reset in place. The instance stays the same so every existing subscriber — the store,
    // and through it the banner — keeps receiving updates. Swapping the singleton instead
    // left those subscriptions pointing at a monitor nobody updated.
    reset(): void {
      isOnline = getBrowserOnlineStatus();
      serverReachable = isOnline;
      state = { isOnline, serverReachable, wasOnline: serverReachable, lastChecked: Date.now(), checked: false };
      requestQueue.clear();
      pendingPromises.clear();
      clearStorage();
      notifySubscribers();
    },
  };

  probe = () => {
    void monitor.checkConnectivity();
  };

  return monitor;
}

let defaultMonitor: ConnectivityMonitor | null = null;

export function getConnectivityMonitor(): ConnectivityMonitor {
  if (!defaultMonitor) {
    defaultMonitor = createConnectivityMonitor();
  }
  return defaultMonitor;
}

export function initConnectivityMonitor(config?: Partial<ConnectivityConfig>): ConnectivityMonitor {
  if (defaultMonitor) return defaultMonitor;
  defaultMonitor = createConnectivityMonitor(config);
  return defaultMonitor;
}

/**
 * resetConnectivityMonitor returns the monitor to a fresh state.
 *
 * It resets the existing instance rather than dropping it: the monitor holds subscribers, and
 * a new instance would leave every one of them bound to an object nobody updates again. That
 * is not hypothetical — nulling the singleton here silently disconnected the store, and the
 * offline banner stopped appearing.
 */
export function resetConnectivityMonitor(): void {
  if (defaultMonitor) {
    defaultMonitor.reset();
  }
}
