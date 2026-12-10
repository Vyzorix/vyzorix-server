import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider, createRouter, createRootRoute, createMemoryHistory } from '@tanstack/react-router';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { OrganisationGate } from '@/ui/components/layout/organisation-gate';

const { server } = setupIntegrationTest();

function renderGate(pathname = '/app/devices') {
  const rootRoute = createRootRoute({
    component: () => (
      <OrganisationGate>
        <div>Organisation content</div>
      </OrganisationGate>
    ),
  });
  const router = createRouter({
    routeTree: rootRoute,
    history: createMemoryHistory({ initialEntries: [pathname] }),
  });

  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <RouterProvider router={router} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({
    isAuthenticated: true,
    organizationId: 'org-1',
    mfaPolicyBlockedOrg: null,
    user: {
      id: 'u1',
      name: 'User One',
      email: 'u1@example.test',
      needs_organization: false,
      organizations: [{ id: 'org-1', name: 'Acme', role: 'operator' }],
    },
  } as never);
});

describe('OrganisationGate MFA policy', () => {
  it('replaces organisation content with the MFA policy surface', async () => {
    server.use(
      http.get(/\/organizations$/, () =>
        HttpResponse.json({ organizations: [{ id: 'org-1', name: 'Acme', role: 'operator' }] }),
      ),
      http.get('/v1/auth/mfa/status', () =>
        HttpResponse.json({
          mfa_enabled: false,
          required_by_org: true,
          required_for_instance_admin: false,
          backup_codes_remaining: 0,
        }),
      ),
    );

    renderGate();

    expect(await screen.findByText('Two-factor authentication required')).toBeInTheDocument();
    expect(screen.queryByText('Organisation content')).not.toBeInTheDocument();
  });

  it('still renders the app home when the organisation is closed by MFA', async () => {
    server.use(
      http.get(/\/organizations$/, () =>
        HttpResponse.json({ organizations: [{ id: 'org-1', name: 'Acme', role: 'operator' }] }),
      ),
      http.get('/v1/auth/mfa/status', () =>
        HttpResponse.json({
          mfa_enabled: false,
          required_by_org: true,
          required_for_instance_admin: false,
          backup_codes_remaining: 0,
        }),
      ),
    );

    renderGate('/app');

    expect(await screen.findByText('Organisation content')).toBeInTheDocument();
    expect(screen.queryByText('Two-factor authentication required')).not.toBeInTheDocument();
  });

  it('lets organisation content through when the policy is off', async () => {
    server.use(
      http.get(/\/organizations$/, () =>
        HttpResponse.json({ organizations: [{ id: 'org-1', name: 'Acme', role: 'operator' }] }),
      ),
      http.get('/v1/auth/mfa/status', () =>
        HttpResponse.json({
          mfa_enabled: false,
          required_by_org: false,
          required_for_instance_admin: false,
          backup_codes_remaining: 0,
        }),
      ),
    );

    renderGate();

    expect(await screen.findByText('Organisation content')).toBeInTheDocument();
  });

  it('ignores a stale login block once the live policy is off', async () => {
    useAuthStore.setState({
      isAuthenticated: true,
      organizationId: 'org-1',
      mfaPolicyBlockedOrg: 'org-1',
    } as never);
    server.use(
      http.get(/\/organizations$/, () =>
        HttpResponse.json({ organizations: [{ id: 'org-1', name: 'Acme', role: 'operator' }] }),
      ),
      http.get('/v1/auth/mfa/status', () =>
        HttpResponse.json({
          mfa_enabled: false,
          required_by_org: false,
          required_for_instance_admin: false,
          backup_codes_remaining: 0,
        }),
      ),
    );

    renderGate();

    expect(await screen.findByText('Organisation content')).toBeInTheDocument();
    expect(screen.queryByText('Two-factor authentication required')).not.toBeInTheDocument();
  });

  it('shows the MFA surface when login withheld the organisation for policy', async () => {
    useAuthStore.setState({
      isAuthenticated: true,
      organizationId: null,
      mfaPolicyBlockedOrg: 'org-1',
    } as never);
    server.use(
      http.get(/\/organizations$/, () =>
        HttpResponse.json({ organizations: [{ id: 'org-1', name: 'Acme', role: 'operator' }] }),
      ),
    );

    renderGate();

    expect(await screen.findByText('Two-factor authentication required')).toBeInTheDocument();
    expect(screen.queryByText('Organisation content')).not.toBeInTheDocument();
  });

  it('asks for an organisation instead of spinning when none is selected', async () => {
    useAuthStore.setState({
      isAuthenticated: true,
      organizationId: null,
      mfaPolicyBlockedOrg: null,
    } as never);
    server.use(
      http.get(/\/organizations$/, () =>
        HttpResponse.json({ organizations: [{ id: 'org-1', name: 'Acme', role: 'operator' }] }),
      ),
    );

    renderGate();

    expect(await screen.findByText('Choose an organisation')).toBeInTheDocument();
    expect(screen.queryByText('Organisation content')).not.toBeInTheDocument();
  });
});
