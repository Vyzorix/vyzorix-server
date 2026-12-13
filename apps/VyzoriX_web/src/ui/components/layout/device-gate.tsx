import { LoadingPlaceholder } from '@vyzorix/ui';
import { Navigate, useRouterState } from '@tanstack/react-router';
import { useCapabilities } from '@/hooks/_shared';

const DEVICE_ROUTE_PREFIXES = [
  '/app/devices',
  '/app/telemetry',
  '/app/updates',
  '/app/terminal',
  '/app/apps',
  '/app/launcher',
];

function matchesRoute(pathname: string, prefix: string): boolean {
  return pathname === prefix || pathname.startsWith(`${prefix}/`);
}

export function DeviceGate({ children }: { children: React.ReactNode }) {
  const { hasDevices, isLoading } = useCapabilities();
  const pathname = useRouterState({ select: (state) => state.location.pathname });
  const deviceRoute = DEVICE_ROUTE_PREFIXES.some((prefix) => matchesRoute(pathname, prefix));

  if (!deviceRoute) return <>{children}</>;
  if (isLoading) {
    return <LoadingPlaceholder text="Checking your devices…" />;
  }
  if (!hasDevices) {
    return <Navigate to="/app" replace />;
  }

  return <>{children}</>;
}
