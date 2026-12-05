import { describe, it, expect } from 'vitest';
import { http, HttpResponse } from 'msw';
import { waitFor } from '@testing-library/react';
import { renderHookWithQueryClient } from '../helpers/render-hook';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { authContext } from '@vyzorix/api-client';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';

const { server } = setupIntegrationTest();

function capabilitiesHandler(
  org: string[],
  instance: string[] = [],
  instanceRole?: string,
  orgRole?: string,
  deviceSurfaces?: { key: string; read?: boolean; write?: boolean; delete?: boolean }[],
) {
  return http.get(/me\/capabilities/, () =>
    HttpResponse.json({
      personal: [],
      instance,
      org,
      ...(instanceRole ? { instance_role: instanceRole } : {}),
      ...(orgRole ? { org_role: orgRole } : {}),
      ...(deviceSurfaces ? { device_surfaces: deviceSurfaces } : {}),
    }),
  );
}

describe('useCapabilities', () => {
  it('admits members.write when the server reports it, and refuses it when it does not', async () => {
    server.use(capabilitiesHandler(['members.read:org:*', 'members.write:org:*']));

    const { result } = renderHookWithQueryClient(() => useCapabilities());
    await waitFor(() => expect(result.current.isLoading).toBe(false));

    expect(result.current.can('members.write')).toBe(true);
    expect(result.current.can('members.delete')).toBe(false);
  });

  it('never reads authority from a role name: no grants means no permission', async () => {
    server.use(capabilitiesHandler([]));
    authContext.setFromMeResponse({
      id: 'u1',
      email: 'admin@acme.io',
      name: 'Admin',
      organizations: [{ id: 'org-a', name: 'Acme', role: 'super_admin' }],
      selected_organization: { id: 'org-a', name: 'Acme', role: 'super_admin' },
    });

    const { result } = renderHookWithQueryClient(() => useCapabilities());
    await waitFor(() => expect(result.current.isLoading).toBe(false));

    expect(result.current.myRole).toBe('super_admin');
    expect(result.current.can('members.write')).toBe(false);
    expect(result.current.canManageMember('viewer')).toBe(false);
  });

  it('uses the server-resolved org role when the auth snapshot has no organizations', async () => {
    server.use(capabilitiesHandler([], [], 'none', 'super_admin'));
    authContext.setFromMeResponse({
      id: 'u1',
      email: 'owner@acme.io',
      name: 'Owner',
      organizations: [],
      selected_organization: { id: 'org-a', name: 'Acme' },
    });

    const { result } = renderHookWithQueryClient(() => useCapabilities());
    await waitFor(() => expect(result.current.isLoading).toBe(false));

    expect(result.current.myRole).toBe('super_admin');
  });

  it('requires a strictly higher role to manage a member', async () => {
    server.use(capabilitiesHandler(['members.write:org:*']));
    authContext.setFromMeResponse({
      id: 'u1',
      email: 'admin@acme.io',
      name: 'Admin',
      organizations: [{ id: 'org-a', name: 'Acme', role: 'admin' }],
      selected_organization: { id: 'org-a', name: 'Acme', role: 'admin' },
    });

    const { result } = renderHookWithQueryClient(() => useCapabilities());
    await waitFor(() => expect(result.current.can('members.write')).toBe(true));

    expect(result.current.canManageMember('viewer')).toBe(true);
    expect(result.current.canManageMember('operator')).toBe(true);
    expect(result.current.canManageMember('admin')).toBe(false);
    expect(result.current.canManageMember('super_admin')).toBe(false);
  });

  it('reports instance authority from the server role', async () => {
    server.use(capabilitiesHandler([], ['admin.users:instance:*'], 'instance_admin'));

    const { result } = renderHookWithQueryClient(() => useCapabilities());
    await waitFor(() => expect(result.current.isLoading).toBe(false));

    expect(result.current.isInstanceAdmin).toBe(true);
    expect(result.current.instanceRole).toBe('instance_admin');
  });

  it('does not claim instance authority for a plain member who still holds org.list', async () => {

    server.use(
      capabilitiesHandler(['device.read:devices:*'], ['org.list:instance:*', 'org.create:instance:*'], 'none'),
    );

    const { result } = renderHookWithQueryClient(() => useCapabilities());
    await waitFor(() => expect(result.current.isLoading).toBe(false));

    expect(result.current.isInstanceAdmin).toBe(false);
    expect(result.current.can('device.read', 'devices:*')).toBe(true);
  });
})
  it('renders device surfaces from the server and never invents one', async () => {
    server.use(
      capabilitiesHandler([], [], 'none', 'operator', [
        { key: 'overview', read: true, write: false, delete: false },
        { key: 'commands', read: false, write: false, delete: false },
        { key: 'settings', read: false, write: true, delete: false },
      ]),
    );

    const { result } = renderHookWithQueryClient(() => useCapabilities());
    await waitFor(() => expect(result.current.isLoading).toBe(false));

    expect(result.current.canSurface('overview', 'read')).toBe(true);
    expect(result.current.canSurface('overview', 'write')).toBe(false);
    expect(result.current.canSurface('commands', 'read')).toBe(false);
    expect(result.current.canSurface('settings', 'write')).toBe(true);
    expect(result.current.canSurface('settings', 'delete')).toBe(false);
    expect(result.current.surface('logs')).toEqual({ read: false, write: false, delete: false });
  });
;
