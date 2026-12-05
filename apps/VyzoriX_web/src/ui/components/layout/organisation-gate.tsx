import { LoadingPlaceholder } from '@vyzorix/ui';
import { useRouterState } from '@tanstack/react-router';
import { useCurrentOrganizationId } from '@/hooks/_shared';
import { useOrganizations } from '@/hooks/organization';
import { useGetAuthMfaStatus } from '@/generated-rq/mfa/mfa-management';
import { useAuthStore } from '@/stores';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { MfaRequiredSurface } from '@/ui/components/shared/mfa-required-surface';
import { StatusSurface } from '@/ui/components/shared/surface-state';
import { useVyzorTranslation } from '@/hooks/i18n';
import { CreateOrganizationPage } from '@/ui/pages/organizations/create-organization-page';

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

const ACCOUNT_ROUTE_PREFIXES = ['/app/profile', '/app/notifications', '/app/api-keys', '/app/organizations'];
// Deployment authority is a separate axis from organisations. These routes stay
// reachable without a selected organisation and are not closed by an
// organisation's MFA policy.
const INSTANCE_ROUTE_PREFIXES = ['/app/admin/instance-admins', '/app/admin/authentication'];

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
    query: { enabled: Boolean(organizationId), staleTime: 30_000 },
  });

  const instanceSurface = INSTANCE_ROUTE_PREFIXES.some((prefix) =>
    matchesRoute(pathname, prefix),
  );
  const accountSurface = ACCOUNT_ROUTE_PREFIXES.some((prefix) => matchesRoute(pathname, prefix));

  // The instance axis and the account surface do not depend on an organisation.
  // Render them before any organisation check: an instance admin must be able to
  // reach deployment authority even when the selected organisation is paused or
  // requires MFA, and a user with no organisation must still be able to open
  // their profile.
  if (instanceSurface || accountSurface) {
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

  // A new query (for example after selecting an organisation) has no data yet.
  // Do not fall through to the create surface: that is what made the create page
  // appear again after an organisation had just been created.
  if (!data) {
    return (
      <LoadingPlaceholder
        text={t('organizations.loading', { defaultValue: 'Loading organisations…' })}
      />
    );
  }

  const organizations = data.organizations ?? [];

  if (organizations.length === 0) {
    return <CreateOrganizationPage />;
  }

  if (blockedOrg) {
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
