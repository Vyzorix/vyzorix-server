import { describe, it, expect, beforeEach } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores/auth-store';
import { SsoPolicyTab } from '@/ui/pages/organization-settings/sso-policy-tab';

const { server } = setupIntegrationTest();

const unconfigured = {
  configured: false,
  issuer: '',
  client_id: '',
  scopes: ['openid', 'email', 'profile'],
  default_role: 'viewer',
  allowed_email_domains: [],
  auto_provision: true,
  enabled: false,
  button_label: 'Continue with SSO',
  has_client_secret: false,
  updated_at: 0,
};

const configured = {
  ...unconfigured,
  configured: true,
  issuer: 'https://idp.example',
  client_id: 'client-1',
  enabled: true,
  has_client_secret: true,
  updated_at: 1,
};

function capabilities(org: string[]) {
  return http.get(/me\/capabilities/, () => HttpResponse.json({ personal: [], instance: [], org }));
}

function configHandler(config: Record<string, unknown>) {
  return http.get(/organizations\/[^/]+\/sso$/, () => HttpResponse.json(config));
}

function renderTab() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <SsoPolicyTab />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({ organizationId: 'org-1' } as never);
  server.use(capabilities(['settings.read:org:*', 'settings.write:org:*']));
});

describe('SsoPolicyTab', () => {
  it('saves the configuration without echoing the secret', async () => {
    let body: unknown = null;
    server.use(
      configHandler(unconfigured),
      http.put(/organizations\/[^/]+\/sso$/, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json({ ...configured, client_secret: undefined });
      }),
    );

    renderTab();

    fireEvent.change(await screen.findByLabelText(/Issuer URL/), {
      target: { value: 'https://idp.example' },
    });
    fireEvent.change(screen.getByLabelText(/Client ID/), { target: { value: 'client-1' } });
    fireEvent.change(screen.getByLabelText(/Client secret/), {
      target: { value: 'super-secret' },
    });
    fireEvent.click(screen.getByLabelText('Enable SSO'));
    fireEvent.click(screen.getByRole('button', { name: 'Save SSO configuration' }));

    await waitFor(() =>
      expect(body).toMatchObject({
        issuer: 'https://idp.example',
        client_id: 'client-1',
        client_secret: 'super-secret',
        enabled: true,
        default_role: 'viewer',
      }),
    );
  });

  it('tests discovery through the server', async () => {
    server.use(
      configHandler(configured),
      http.post(/organizations\/[^/]+\/sso\/test$/, () =>
        HttpResponse.json({
          issuer: 'https://idp.example',
          authorization_endpoint: 'https://idp.example/authorize',
          token_endpoint: 'https://idp.example/token',
          jwks_uri: 'https://idp.example/jwks',
        }),
      ),
    );

    renderTab();

    fireEvent.click(await screen.findByRole('button', { name: 'Test discovery' }));

    expect(await screen.findByText('Discovery succeeded')).toBeInTheDocument();
    expect(screen.getByText(/https:\/\/idp.example\/authorize/)).toBeInTheDocument();
  });

  it('is read-only without settings.write', async () => {
    server.use(
      capabilities(['settings.read:org:*']),
      configHandler(configured),
    );

    renderTab();

    expect(await screen.findByText('Read only')).toBeInTheDocument();
    expect(screen.getByLabelText(/Issuer URL/)).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Save SSO configuration' })).toBeDisabled();
  });

  it('refuses to save an insecure issuer', async () => {
    server.use(configHandler(unconfigured));

    renderTab();

    fireEvent.change(await screen.findByLabelText(/Issuer URL/), {
      target: { value: 'http://idp.example' },
    });

    expect(await screen.findByText('Use https.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save SSO configuration' })).toBeDisabled();
  });
});
