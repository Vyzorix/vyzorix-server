import type {
  VyzorAnalyticsAdapter,
  VyzorAnalyticsConsent,
  VyzorAnalyticsUserProperties,
} from './vyzor-analytics-adapter';

/**
 * Fans every call out to each adapter in order.
 *
 * The provider can now have more than one sink (PostHog and Firebase, say) without
 * the rest of the app knowing. Each adapter keeps its own consent state, so a
 * misbehaving sink cannot suppress the others.
 */
export class VyzorCompositeAnalyticsAdapter implements VyzorAnalyticsAdapter {
  constructor(private readonly adapters: VyzorAnalyticsAdapter[]) {}

  identify(distinctId: string, properties?: VyzorAnalyticsUserProperties): void {
    for (const adapter of this.adapters) adapter.identify(distinctId, properties);
  }

  track(event: string, properties?: Record<string, unknown>): void {
    for (const adapter of this.adapters) adapter.track(event, properties);
  }

  page(name: string, properties?: Record<string, unknown>): void {
    for (const adapter of this.adapters) adapter.page(name, properties);
  }

  flush(): void {
    for (const adapter of this.adapters) adapter.flush();
  }

  reset(): void {
    for (const adapter of this.adapters) adapter.reset();
  }

  setConsent(consent: VyzorAnalyticsConsent): void {
    for (const adapter of this.adapters) adapter.setConsent(consent);
  }
}
