import { useAuthStore } from '@/stores';
import { useGetMeCapabilities } from '@/generated-rq/me/me';

export const ORG_ROLE_LEVEL: Record<string, number> = {
  guest: 0,
  viewer: 1,
  operator: 2,
  admin: 3,
  super_admin: 4,
};

export interface DeviceSurfaceAccess {
  read: boolean;
  write: boolean;
  delete: boolean;
}

export type DeviceSurfaceLevel = keyof DeviceSurfaceAccess;

export interface Capabilities {
  grants: ReadonlySet<string>;
  myRole: string | undefined;

  instanceRole: string | undefined;

  isInstanceAdmin: boolean;

  hasInstanceAccess: boolean;
  can: (action: string, scope?: string) => boolean;
  canAny: (actions: string[], scope?: string) => boolean;
  canManageMember: (targetRole: string | undefined) => boolean;

  hasOrganization: boolean;
  hasDevices: boolean;

  deviceSurfaces: Readonly<Record<string, DeviceSurfaceAccess>>;
  surface: (key: string) => DeviceSurfaceAccess;
  canSurface: (key: string, level?: DeviceSurfaceLevel) => boolean;
  isLoading: boolean;
  isError: boolean;
  refetch: () => void;
}

function matchesGrant(grant: string, action: string, scope: string): boolean {
  const separator = grant.indexOf(':');
  if (separator < 0) return false;

  const grantAction = grant.slice(0, separator);
  const grantScope = grant.slice(separator + 1);
  if (grantAction !== action || !grantScope) return false;
  if (grantScope === scope) return true;

  return grantScope.endsWith('*') && scope.startsWith(grantScope.slice(0, -1));
}

const NO_SURFACE_ACCESS: DeviceSurfaceAccess = { read: false, write: false, delete: false };

function toSurfaceMap(
  list: { key?: string; read?: boolean; write?: boolean; delete?: boolean }[] | undefined,
): Record<string, DeviceSurfaceAccess> {
  const out: Record<string, DeviceSurfaceAccess> = {};
  for (const item of list ?? []) {
    if (!item.key) continue;
    out[item.key] = {
      read: item.read === true,
      write: item.write === true,
      delete: item.delete === true,
    };
  }
  return out;
}

export function useCapabilities(): Capabilities {
  const query = useGetMeCapabilities({
    query: {

      staleTime: 0,
      refetchOnMount: 'always',
      refetchOnReconnect: true,
    },
  });
  const organizationId = useAuthStore((s) => s.organizationId);
  const storeRole = useAuthStore(
    (s) => s.user?.organizations?.find((org) => org.id === organizationId)?.role,
  );

  const myRole = query.data?.org_role || storeRole;

  const grants = new Set<string>([
    ...(query.data?.personal ?? []),
    ...(query.data?.instance ?? []),
    ...(query.data?.org ?? []),
  ]);

  const deviceSurfaces = toSurfaceMap(query.data?.device_surfaces);
  const hasOrganization = query.data?.has_organization === true;
  const hasDevices = query.data?.has_devices === true;

  const instanceRole = query.data?.instance_role;
  const isInstanceAdmin = instanceRole === 'instance_admin';
  const hasInstanceAccess = instanceRole === 'instance_admin' || instanceRole === 'instance_viewer';

  const can = (action: string, scope = 'org:*') => {
    for (const grant of grants) {
      if (matchesGrant(grant, action, scope)) return true;
    }
    return false;
  };

  const canAny = (actions: string[], scope?: string) => {
    if (scope !== undefined) return actions.some((action) => can(action, scope));

    return actions.some((action) => {
      for (const grant of grants) {
        const separator = grant.indexOf(':');
        if (separator > 0 && grant.slice(0, separator) === action) return true;
      }
      return false;
    });
  };

  const canManageMember = (targetRole: string | undefined) => {
    if (!can('members.write')) return false;
    const mine = ORG_ROLE_LEVEL[myRole ?? ''] ?? 0;
    const theirs = ORG_ROLE_LEVEL[targetRole ?? ''] ?? 0;
    return mine > theirs;
  };

  const surface = (key: string): DeviceSurfaceAccess => deviceSurfaces[key] ?? NO_SURFACE_ACCESS;
  const canSurface = (key: string, level: DeviceSurfaceLevel = 'read') => surface(key)[level];

  return {
    grants,
    myRole,
    instanceRole,
    isInstanceAdmin,
    hasInstanceAccess,
    can,
    canAny,
    canManageMember,
    hasOrganization,
    hasDevices,
    deviceSurfaces,
    surface,
    canSurface,
    isLoading: query.isLoading,
    isError: query.isError,
    refetch: () => {
      void query.refetch();
    },
  };
}
