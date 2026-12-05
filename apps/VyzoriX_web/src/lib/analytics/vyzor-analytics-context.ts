import { createContext, useContext } from 'react';
import type { VyzorAnalyticsAdapter } from '@/lib/analytics';

interface VyzorAnalyticsContextValue {
  adapter: VyzorAnalyticsAdapter;
}

export const VyzorAnalyticsContext =
  createContext<VyzorAnalyticsContextValue | null>(null);

export function useVyzorAnalyticsContext(): VyzorAnalyticsContextValue {
  const ctx = useContext(VyzorAnalyticsContext);
  if (!ctx) {
    throw new Error('useVyzorAnalyticsContext must be used within VyzorAnalyticsProvider');
  }
  return ctx;
}

/**
 * The context without the guard.
 *
 * Analytics is a cross-cutting concern: a missing provider must disable reporting,
 * not throw out of a login or a command dispatch. Hooks on critical paths use this
 * and fall back to the noop adapter; hooks that are analytics-only keep the guard.
 */
export function useOptionalVyzorAnalyticsContext(): VyzorAnalyticsContextValue | null {
  return useContext(VyzorAnalyticsContext);
}
