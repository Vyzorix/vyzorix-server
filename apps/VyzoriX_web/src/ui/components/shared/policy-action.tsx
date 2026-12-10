import type { ComponentProps, ReactNode } from 'react';
import { Button } from '@vyzorix/ui';
import { useGetAuthMfaStatus } from '@/generated-rq/mfa/mfa-management';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import { useOrganization } from '@/hooks/organization';
import { useAuthStore } from '@/stores';

export type PolicyName = 'mfa' | 'paused';

export type PolicyActionMode = 'hide' | 'disable';

export interface PolicyActionState {
  enforced: boolean;
  isLoading: boolean;
  reason: string;
}

const MFA_REASON = 'Two-factor authentication must be enrolled for this organisation.';
const PAUSED_REASON = 'This organisation is paused. Resume it before making changes.';

export function usePolicyAction(policy: PolicyName | undefined): PolicyActionState {
  const organizationId = useCurrentOrganizationId();
  const blockedOrg = useAuthStore((s) => s.mfaPolicyBlockedOrg);
  const mfa = useGetAuthMfaStatus({
    query: {
      enabled: Boolean(policy === 'mfa' && organizationId),
      staleTime: 0,
      refetchOnMount: 'always',
      refetchOnReconnect: true,
    },
  });

  const organization = useOrganization(policy === 'paused' ? organizationId ?? undefined : undefined);

  if (policy === 'paused') {
    return {
      enforced: organization.data?.lifecycle === 'inactive',
      isLoading: Boolean(organizationId) && organization.isLoading && !organization.data,
      reason: PAUSED_REASON,
    };
  }

  if (policy !== 'mfa') {
    return { enforced: false, isLoading: false, reason: '' };
  }

  const enforced = organizationId
    ? Boolean(mfa.data?.required_by_org && !mfa.data.mfa_enabled)
    : Boolean(blockedOrg);

  return {
    enforced,
    isLoading: Boolean(organizationId) && mfa.isLoading && !mfa.data,
    reason: MFA_REASON,
  };
}

export interface PolicyActionProps {
  policy: PolicyName;
  children: ReactNode;
  fallback?: ReactNode;
}

export function PolicyAction({ policy, children, fallback = null }: PolicyActionProps) {
  const { enforced, isLoading } = usePolicyAction(policy);

  if (isLoading) return null;
  if (!enforced) return <>{children}</>;
  return <>{fallback}</>;
}

export type PolicyButtonProps = ComponentProps<typeof Button> & {
  policy: PolicyName;
  mode?: PolicyActionMode;
  blockedReason?: string;
};

export function PolicyButton({
  policy,
  mode = 'hide',
  blockedReason,
  ...props
}: PolicyButtonProps) {
  const { enforced, isLoading, reason } = usePolicyAction(policy);

  if (isLoading) return null;
  if (!enforced) return <Button {...props} />;
  if (mode === 'hide') return null;

  return (
    <span title={blockedReason ?? reason}>
      <Button {...props} disabled />
    </span>
  );
}
