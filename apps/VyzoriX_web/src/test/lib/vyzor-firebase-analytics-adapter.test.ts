import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  VyzorCompositeAnalyticsAdapter,
  VyzorFirebaseAnalyticsAdapter,
  type VyzorAnalyticsAdapter,
} from '@/lib/analytics';
import type { FirebaseAnalyticsSdk } from '@/lib/analytics/vyzor-firebase-analytics-adapter';

function fakeSdk() {
  const logEvent = vi.fn();
  const setUserId = vi.fn();
  const setUserProperties = vi.fn();
  const setAnalyticsCollectionEnabled = vi.fn();

  const sdk: FirebaseAnalyticsSdk = {
    initializeApp: vi.fn(() => ({})),
    getAnalytics: vi.fn(() => ({})),
    isSupported: vi.fn(async () => true),
    logEvent,
    setUserId,
    setUserProperties,
    setAnalyticsCollectionEnabled,
  };

  return { sdk, logEvent, setUserId, setUserProperties, setAnalyticsCollectionEnabled };
}

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
}

describe('VyzorFirebaseAnalyticsAdapter', () => {
  beforeEach(() => {
    vi.stubEnv('VITE_FIREBASE_API_KEY', 'test-key');
    vi.stubEnv('VITE_FIREBASE_PROJECT_ID', 'test-project');
    vi.stubEnv('VITE_FIREBASE_APP_ID', '1:1:web:abc');
    vi.stubEnv('VITE_FIREBASE_MEASUREMENT_ID', 'G-TEST');
  });

  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it('does nothing until consent is granted', async () => {
    const { sdk, logEvent } = fakeSdk();
    const loader = vi.fn(async () => sdk);
    const adapter = new VyzorFirebaseAnalyticsAdapter(loader);

    adapter.track('app_loaded');
    await flush();

    expect(loader).not.toHaveBeenCalled();
    expect(logEvent).not.toHaveBeenCalled();
  });

  it('logs events once consent is granted', async () => {
    const { sdk, logEvent } = fakeSdk();
    const adapter = new VyzorFirebaseAnalyticsAdapter(async () => sdk);

    adapter.setConsent('granted');
    await flush();
    adapter.track('login_succeeded', { mfa: false });
    await flush();

    expect(logEvent).toHaveBeenCalledWith(expect.anything(), 'login_succeeded', { mfa: false });
  });

  it('sends page views as GA4 page_view events', async () => {
    const { sdk, logEvent } = fakeSdk();
    const adapter = new VyzorFirebaseAnalyticsAdapter(async () => sdk);

    adapter.setConsent('granted');
    await flush();
    adapter.page('/dashboard');
    await flush();

    expect(logEvent).toHaveBeenCalledWith(
      expect.anything(),
      'page_view',
      expect.objectContaining({ page_path: '/dashboard' }),
    );
  });

  it('turns collection off when consent is withdrawn', async () => {
    const { sdk, setAnalyticsCollectionEnabled } = fakeSdk();
    const adapter = new VyzorFirebaseAnalyticsAdapter(async () => sdk);

    adapter.setConsent('granted');
    await flush();
    adapter.setConsent('denied');

    expect(setAnalyticsCollectionEnabled).toHaveBeenLastCalledWith(expect.anything(), false);
  });
});

describe('VyzorCompositeAnalyticsAdapter', () => {
  it('fans every call out to each adapter', () => {
    const a = {
      identify: vi.fn(), track: vi.fn(), page: vi.fn(), flush: vi.fn(), reset: vi.fn(), setConsent: vi.fn(),
    } satisfies VyzorAnalyticsAdapter;
    const b = {
      identify: vi.fn(), track: vi.fn(), page: vi.fn(), flush: vi.fn(), reset: vi.fn(), setConsent: vi.fn(),
    } satisfies VyzorAnalyticsAdapter;

    const composite = new VyzorCompositeAnalyticsAdapter([a, b]);
    composite.track('e', { x: 1 });
    composite.page('/p');
    composite.setConsent('granted');

    for (const adapter of [a, b]) {
      expect(adapter.track).toHaveBeenCalledWith('e', { x: 1 });
      expect(adapter.page).toHaveBeenCalledWith('/p', undefined);
      expect(adapter.setConsent).toHaveBeenCalledWith('granted');
    }
  });
});
