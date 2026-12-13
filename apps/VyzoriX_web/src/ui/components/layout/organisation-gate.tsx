import { LoadingPlaceholder } from '@vyzorix/ui';
import { Navigate } from '@tanstack/react-router';
import { useRouterState } from '@tanstack/react-router';
import { useCurrentOrganizationId } from '@/hooks/_shared';
import { useOrganizations } from '@/hooks/organization';
import { useGetAuthMfaStatus } from '@/generated-rq/mfa/mfa-management';
import { useAuthStore } from '@/stores';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { MfaRequiredSurface } from '@/ui/components/shared/mfa-required-surface';
import { StatusSurface } from '@/ui/components/shared/surface-state';
import { useVyzorTranslation } from '@/hooks/i18n';

function SelectOrganisationSurface() {
  return (
    <StatusSurface
      icon="users"
      tone="progress"
      title="Choose an organisation"
      detail="Pick an organisation from the switcher above to open its settings and data."
    />
  );
}

const ACCOUNT_ROUTE_PREFIXES = ['/app/profile', '/app/notifications', '/app/api-keys', '/app/organizations', '/app/authentication'];

const INSTANCE_ROUTE_PREFIXES = ['/app/admin/instance-admins', '/app/admin/sign-in-policy'];

function matchesRoute(pathname: string, prefix: string): boolean {
  return pathname === prefix || pathname.startsWith(`${prefix}/`);
}

export function OrganisationGate({ children }: { children: React.ReactNode }) {
  const { t } = useVyzorTranslation();
  const { data, isLoading, isError, error, refetch } = useOrganizations();
  const organizationId = useCurrentOrganizationId();
  const blockedOrg = useAuthStore((s) => s.mfaPolicyBlockedOrg);
  const pathname = useRouterState({ select: (state) => state.location.pathname });
  const mfa = useGetAuthMfaStatus({
    query: {
      enabled: Boolean(organizationId),

      staleTime: 0,
      refetchOnMount: 'always',
      refetchOnReconnect: true,
    },
  });

  const instanceSurface = INSTANCE_ROUTE_PREFIXES.some((prefix) =>
    matchesRoute(pathname, prefix),
  );
  const accountSurface = ACCOUNT_ROUTE_PREFIXES.some((prefix) => matchesRoute(pathname, prefix));

  const appHome = pathname === '/app';
  if (instanceSurface || accountSurface || appHome) {
    return <>{children}</>;
  }

  if (isLoading) {
    return (
      <LoadingPlaceholder
        text={t('organizations.loading', { defaultValue: 'Loading organisations…' })}
      />
    );
  }

  if (isError) {
    return (
      <ApiErrorSurface
        title="Could not load your organisations"
        error={error}
        onRetry={() => void refetch()}
      />
    );
  }

  if (!data) {
    return (
      <LoadingPlaceholder
        text={t('organizations.loading', { defaultValue: 'Loading organisations…' })}
      />
    );
  }

  const organizations = data.organizations ?? [];

  if (organizations.length === 0) {

    if (pathname === '/app') return <>{children}</>;

    return <Navigate to="/app" replace />;
  }

  const organizationIds = new Set(
    organizations
      .map((organization) => organization.id)
      .filter((id): id is string => Boolean(id)),
  );
  if (organizationId && !organizationIds.has(organizationId)) {
    return <Navigate to="/app" replace />;
  }

  if (blockedOrg && !organizationId) {
    return <MfaRequiredSurface />;
  }

  if (organizationId && mfa.isLoading && !mfa.data) {
    return (
      <LoadingPlaceholder
        text={t('organizations.mfa.checking', { defaultValue: 'Checking two-factor policy…' })}
      />
    );
  }

  if (organizationId && mfa.isError) {
    return (
      <ApiErrorSurface
        title="Could not check the two-factor policy"
        error={mfa.error}
        onRetry={() => void mfa.refetch()}
      />
    );
  }

  if (organizationId && mfa.data?.required_by_org && !mfa.data.mfa_enabled) {
    return <MfaRequiredSurface />;
  }

  if (!organizationId) {
    return <SelectOrganisationSurface />;
  }

  return <>{children}</>;
}
