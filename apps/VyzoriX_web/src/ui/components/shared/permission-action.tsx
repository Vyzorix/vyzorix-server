import type { ComponentProps, ReactNode } from 'react';
import { Button } from '@vyzorix/ui';
import {
  useCapabilities,
  type DeviceSurfaceLevel,
} from '@/hooks/_shared/use-capabilities';
import {
  usePolicyAction,
  type PolicyActionMode,
  type PolicyName,
} from '@/ui/components/shared/policy-action';

export interface PermissionActionState {
  allowed: boolean;
  isLoading: boolean;
}

export function usePermissionAction(action: string, scope = 'org:*'): PermissionActionState {
  const capabilities = useCapabilities();

  return {
    allowed: capabilities.can(action, scope),
    isLoading: capabilities.isLoading,
  };
}

export interface PermissionActionProps {
  action: string;
  scope?: string;

  policy?: PolicyName;

  allowWhenPaused?: boolean;
  children: ReactNode;
  fallback?: ReactNode;
}

export function PermissionAction({
  action,
  scope,
  policy,
  allowWhenPaused = false,
  children,
  fallback = null,
}: PermissionActionProps) {
  const { allowed, isLoading } = usePermissionAction(action, scope);
  const policyState = usePolicyAction(policy);
  const pausedState = usePolicyAction(allowWhenPaused ? undefined : 'paused');

  if (isLoading || policyState.isLoading || pausedState.isLoading) return null;
  if (!allowed || policyState.enforced || pausedState.enforced) return <>{fallback}</>;
  return <>{children}</>;
}

export type PermissionButtonProps = ComponentProps<typeof Button> & {
  action: string;
  scope?: string;

  policy?: PolicyName;
  policyMode?: PolicyActionMode;
  blockedReason?: string;

  allowWhenPaused?: boolean;
};

export function PermissionButton({
  action,
  scope = 'org:*',
  policy,
  policyMode = 'hide',
  blockedReason,
  allowWhenPaused = false,
  ...props
}: PermissionButtonProps) {
  const { allowed, isLoading } = usePermissionAction(action, scope);
  const policyState = usePolicyAction(policy);
  const pausedState = usePolicyAction(allowWhenPaused ? undefined : 'paused');

  if (isLoading || policyState.isLoading || pausedState.isLoading || !allowed) return null;
  if (pausedState.enforced) return null;
  if (policyState.enforced) {
    if (policyMode === 'hide') return null;
    return (
      <span title={blockedReason ?? policyState.reason}>
        <Button {...props} disabled />
      </span>
    );
  }
  return <Button {...props} />;
}

// --- Device surfaces -------------------------------------------------------
//
// A device tab (overview, commands, logs, telemetry, diagnostics, apps,
// settings, terminal) is a resource row on the server. The server resolves the
// caller's read/write/delete levels for each surface and returns them from
// /me/capabilities; these helpers only render that answer. The console never
// derives a surface from a role name.

export function useDeviceSurface(surface: string): PermissionActionState & {
  write: boolean;
  delete: boolean;
} {
  const capabilities = useCapabilities();
  const access = capabilities.surface(surface);

  return {
    allowed: access.read,
    write: access.write,
    delete: access.delete,
    isLoading: capabilities.isLoading,
  };
}

export interface DeviceSurfaceActionProps {
  surface: string;
  level?: DeviceSurfaceLevel;
  allowWhenPaused?: boolean;
  children: ReactNode;
  fallback?: ReactNode;
}

export function DeviceSurfaceAction({
  surface,
  level = 'read',
  allowWhenPaused = false,
  children,
  fallback = null,
}: DeviceSurfaceActionProps) {
  const { isLoading } = usePermissionAction('devices.read');
  const capabilities = useCapabilities();
  const pausedState = usePolicyAction(allowWhenPaused ? undefined : 'paused');

  if (isLoading || capabilities.isLoading || pausedState.isLoading) return null;
  if (!capabilities.canSurface(surface, level) || pausedState.enforced) return <>{fallback}</>;
  return <>{children}</>;
}

export type DeviceSurfaceButtonProps = ComponentProps<typeof Button> & {
  surface: string;
  level?: DeviceSurfaceLevel;
  allowWhenPaused?: boolean;
};

export function DeviceSurfaceButton({
  surface,
  level = 'write',
  allowWhenPaused = false,
  ...props
}: DeviceSurfaceButtonProps) {
  const capabilities = useCapabilities();
  const pausedState = usePolicyAction(allowWhenPaused ? undefined : 'paused');

  if (capabilities.isLoading || pausedState.isLoading || !capabilities.canSurface(surface, level)) {
    return null;
  }
  if (pausedState.enforced) return null;
  return <Button {...props} />;
}
