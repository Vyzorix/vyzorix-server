import { APP_VERSION_LABEL } from '@/lib/app-version';

export function AppVersion({ className, label = 'Console' }: { className?: string; label?: string }) {
  return (
    <span className={className} data-testid="app-version">
      {label} {APP_VERSION_LABEL}
    </span>
  );
}
