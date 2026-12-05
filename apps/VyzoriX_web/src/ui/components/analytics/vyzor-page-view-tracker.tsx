import { useEffect, useRef } from 'react';
import { useRouterState } from '@tanstack/react-router';
import { useVyzorAnalytics } from '@/hooks/analytics/use-vyzor-analytics';

/**
 * Reports `app_loaded` once and a `page_view` for each route change.
 *
 * The dedupe key includes the `page` function itself: the provider installs a noop
 * adapter first and swaps in the real one asynchronously, so the first route change
 * would otherwise be swallowed and never reported by the live sink.
 */
export function VyzorPageViewTracker() {
  const pathname = useRouterState({ select: (state) => state.location.pathname });
  const { page, track, events } = useVyzorAnalytics();
  const last = useRef<{ path: string; reporter: unknown } | null>(null);
  const loaded = useRef(false);

  useEffect(() => {
    if (!loaded.current) {
      loaded.current = true;
      track(events.appLoaded, { path: pathname });
    }
  }, [track, events, pathname]);

  useEffect(() => {
    if (last.current && last.current.path === pathname && last.current.reporter === page) {
      return;
    }

    last.current = { path: pathname, reporter: page };
    page(pathname);
  }, [pathname, page]);

  return null;
}
