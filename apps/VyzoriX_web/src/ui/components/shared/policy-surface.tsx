import type { ReactNode } from 'react';
import { usePolicyAction, type PolicyName } from '@/ui/components/shared/policy-action';
import { StatusSurface } from '@/ui/components/shared/surface-state';

const COPY: Record<PolicyName, { title: string; detail: string }> = {
  mfa: {
    title: 'Two-factor authentication is required',
    detail:
      'This organisation requires two-factor authentication before its members can use this area. Enrol an authenticator, then come back.',
  },
  paused: {
    title: 'This organisation is paused',
    detail:
      'An organisation administrator paused this organisation. Resume it before opening a terminal or changing files.',
  },
};

export interface PolicySurfaceProps {
  policy: PolicyName;
  actions?: ReactNode;
}

export function PolicySurface({ policy, actions }: PolicySurfaceProps) {
  const { enforced } = usePolicyAction(policy);

  if (!enforced) return null;

  return (
    <StatusSurface
      illustration="access"
      tone="warning"
      title={COPY[policy].title}
      detail={COPY[policy].detail}
      actions={actions}
    />
  );
}
