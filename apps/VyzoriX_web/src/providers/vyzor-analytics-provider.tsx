import { useEffect, useMemo, useState, type ReactNode } from 'react';
import {
  VyzorCompositeAnalyticsAdapter,
  VyzorNoopAnalyticsAdapter,
  readVyzorAnalyticsConfig,
  readVyzorFirebaseConfig,
  type VyzorAnalyticsAdapter,
} from '@/lib/analytics';
import { VyzorAnalyticsContext } from '@/lib/analytics/vyzor-analytics-context';
import { useVyzorConsentStore } from '@/stores/vyzor-consent-store';

interface VyzorAnalyticsProviderProps {
  children: ReactNode;
}

/**
 * Builds one adapter per configured sink.
 *
 * Each sink is imported lazily and only when its own config exists, so a build with
 * neither PostHog nor Firebase ships none of that code. The two are independent:
 * adding Firebase must not require a PostHog key, and vice versa.
 */
async function createAdapters(): Promise<VyzorAnalyticsAdapter[]> {
  const adapters: VyzorAnalyticsAdapter[] = [];

  if (readVyzorAnalyticsConfig().enabled) {
    const { VyzorPostHogAnalyticsAdapter } = await import(
      '@/lib/analytics/vyzor-posthog-analytics-adapter'
    );
    adapters.push(new VyzorPostHogAnalyticsAdapter());
  }

  if (readVyzorFirebaseConfig()) {
    const { VyzorFirebaseAnalyticsAdapter } = await import(
      '@/lib/analytics/vyzor-firebase-analytics-adapter'
    );
    adapters.push(new VyzorFirebaseAnalyticsAdapter());
  }

  return adapters;
}

export function VyzorAnalyticsProvider({ children }: VyzorAnalyticsProviderProps) {
  const consent = useVyzorConsentStore((s) => s.consent);
  const [adapter, setAdapter] = useState<VyzorAnalyticsAdapter>(
    () => new VyzorNoopAnalyticsAdapter(),
  );

  useEffect(() => {
    let cancelled = false;

    createAdapters().then((adapters) => {
      if (cancelled || adapters.length === 0) return;

      setAdapter(
        adapters.length === 1 ? adapters[0]! : new VyzorCompositeAnalyticsAdapter(adapters),
      );
    });

    return () => {
      cancelled = true;
    };
  }, []);

  // Runs on mount and on every consent change, so an adapter created later still
  // learns the decision the visitor already made.
  useEffect(() => {
    adapter.setConsent(consent);
  }, [adapter, consent]);

  const value = useMemo(() => ({ adapter }), [adapter]);

  return (
    <VyzorAnalyticsContext.Provider value={value}>
      {children}
    </VyzorAnalyticsContext.Provider>
  );
}
