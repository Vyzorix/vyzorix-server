import { useCallback } from 'react';
import {
  useOptionalVyzorAnalyticsContext,
  useVyzorAnalyticsContext,
  VYZOR_ANALYTICS_EVENTS,
  VyzorNoopAnalyticsAdapter,
  type VyzorAnalyticsAdapter,
} from '@/lib/analytics';

const FALLBACK_ADAPTER = new VyzorNoopAnalyticsAdapter();

function useAnalyticsApi(adapter: VyzorAnalyticsAdapter) {
  const track = useCallback(
    (event: string, properties?: Record<string, unknown>) => {
      adapter.track(event, properties);
    },
    [adapter],
  );

  const identify = useCallback(
    (distinctId: string, properties?: Record<string, string | number | boolean | null>) => {
      adapter.identify(distinctId, properties);
    },
    [adapter],
  );

  const page = useCallback(
    (name: string, properties?: Record<string, unknown>) => {
      adapter.page(name, properties);
    },
    [adapter],
  );

  const flush = useCallback(() => adapter.flush(), [adapter]);

  const reset = useCallback(() => adapter.reset(), [adapter]);

  return {
    track,
    identify,
    page,
    flush,
    reset,
    events: VYZOR_ANALYTICS_EVENTS,
  };
}

export function useVyzorAnalytics() {
  return useAnalyticsApi(useVyzorAnalyticsContext().adapter);
}

export function useVyzorAnalyticsOptional() {
  const context = useOptionalVyzorAnalyticsContext();

  return useAnalyticsApi(context?.adapter ?? FALLBACK_ADAPTER);
}
