import type {
  VyzorAnalyticsAdapter,
  VyzorAnalyticsConsent,
  VyzorAnalyticsUserProperties,
} from './vyzor-analytics-adapter';
import { readVyzorFirebaseConfig, type VyzorFirebaseConfig } from './vyzor-firebase-config';

export interface FirebaseAnalyticsSdk {
  initializeApp(config: VyzorFirebaseConfig): unknown;
  getAnalytics(app: unknown): unknown;
  isSupported(): Promise<boolean>;
  logEvent(analytics: unknown, name: string, params?: Record<string, unknown>): void;
  setUserId(analytics: unknown, id: string | null): void;
  setUserProperties(analytics: unknown, properties: Record<string, unknown>): void;
  setAnalyticsCollectionEnabled(analytics: unknown, enabled: boolean): void;
}

async function loadFirebase(): Promise<FirebaseAnalyticsSdk | null> {

  if (typeof window === 'undefined') return null;

  const [{ initializeApp }, analytics] = await Promise.all([
    import('firebase/app'),
    import('firebase/analytics'),
  ]);

  if (!(await analytics.isSupported())) return null;

  return {
    initializeApp,
    getAnalytics: analytics.getAnalytics,
    isSupported: analytics.isSupported,
    logEvent: analytics.logEvent,
    setUserId: analytics.setUserId,
    setUserProperties: analytics.setUserProperties,
    setAnalyticsCollectionEnabled: analytics.setAnalyticsCollectionEnabled,
  };
}

export class VyzorFirebaseAnalyticsAdapter implements VyzorAnalyticsAdapter {
  private sdk: FirebaseAnalyticsSdk | null = null;
  private analytics: unknown = null;
  private consent: VyzorAnalyticsConsent = 'pending';
  private initPromise: Promise<void> | null = null;

  constructor(private readonly loader: () => Promise<FirebaseAnalyticsSdk | null> = loadFirebase) {}

  private ensure(): Promise<void> {
    if (this.consent !== 'granted') return Promise.resolve();
    if (this.initPromise) return this.initPromise;

    this.initPromise = (async () => {
      const config = readVyzorFirebaseConfig();
      if (!config) return;

      const sdk = await this.loader();
      if (!sdk) return;

      this.sdk = sdk;
      const app = sdk.initializeApp(config);
      this.analytics = sdk.getAnalytics(app);
      sdk.setAnalyticsCollectionEnabled(this.analytics, true);
    })();

    return this.initPromise;
  }

  track(event: string, properties?: Record<string, unknown>): void {
    if (this.consent !== 'granted') return;
    void this.ensure().then(() => {
      if (this.sdk && this.analytics) this.sdk.logEvent(this.analytics, event, properties);
    });
  }

  page(name: string, properties?: Record<string, unknown>): void {
    if (this.consent !== 'granted') return;
    void this.ensure().then(() => {
      if (!this.sdk || !this.analytics) return;
      this.sdk.logEvent(this.analytics, 'page_view', {
        page_path: name,
        page_location: typeof window !== 'undefined' ? window.location.href : name,
        page_title: typeof document !== 'undefined' ? document.title : name,
        ...properties,
      });
    });
  }

  identify(distinctId: string, properties?: VyzorAnalyticsUserProperties): void {
    if (this.consent !== 'granted') return;
    void this.ensure().then(() => {
      if (!this.sdk || !this.analytics) return;
      this.sdk.setUserId(this.analytics, distinctId);
      if (properties) {
        const flat: Record<string, unknown> = {};
        for (const [key, value] of Object.entries(properties)) {
          if (value !== null) flat[key] = value;
        }
        this.sdk.setUserProperties(this.analytics, flat);
      }
    });
  }

  flush(): void {}

  reset(): void {
    void this.ensure().then(() => {
      if (this.sdk && this.analytics) this.sdk.setUserId(this.analytics, null);
    });
  }

  setConsent(consent: VyzorAnalyticsConsent): void {
    this.consent = consent;

    if (consent === 'granted') {
      void this.ensure();
      return;
    }

    if (this.sdk && this.analytics) {
      this.sdk.setAnalyticsCollectionEnabled(this.analytics, false);
    }
  }
}
