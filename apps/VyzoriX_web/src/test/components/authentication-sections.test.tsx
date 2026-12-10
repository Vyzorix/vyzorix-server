import { describe, it, expect } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from '@tanstack/react-router';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { ConnectedAccountsSection } from '@/ui/pages/authentication/connected-accounts-section';
import { PasswordSection } from '@/ui/pages/authentication/password-section';
import { AuthenticationPage } from '@/ui/pages/authentication/authentication-page';
import { createTestQueryClient } from '../helpers/render-hook';
import { setupIntegrationTest } from '../helpers/integration-test-setup';

const { server } = setupIntegrationTest();

function renderSection(section: React.ReactNode) {
  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>{section}</ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

function authenticationResponse(overrides?: { hasPassword?: boolean; githubConnected?: boolean }) {
  return {
    providers: [
      {
        id: 'github',
        label: 'GitHub',
        configured: true,
        connected: overrides?.githubConnected ?? true,
      },
      { id: 'google', label: 'Google', configured: false, connected: false },
    ],
    has_password: overrides?.hasPassword ?? false,
  };
}

describe('ConnectedAccountsSection', () => {
  it('shows each provider state and refuses the last sign-in method', async () => {
    server.use(http.get(/\/auth\/me\/authentication$/, () => HttpResponse.json(authenticationResponse())));

    renderSection(<ConnectedAccountsSection />);

    expect(await screen.findByText('GitHub')).toBeInTheDocument();
    expect(screen.getByText('Connected')).toBeInTheDocument();
    expect(screen.getByText('Not connected')).toBeInTheDocument();
    expect(screen.getByText('Not configured')).toBeInTheDocument();
    expect(screen.getByText('Keep one way in')).toBeInTheDocument();

    expect(screen.getByRole('button', { name: 'Connect' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Disconnect' })).toBeDisabled();
  });

  it('disconnects a provider only after confirmation', async () => {
    let disconnected = false;
    server.use(
      http.get(/\/auth\/me\/authentication$/, () =>
        HttpResponse.json(authenticationResponse({ hasPassword: true })),
      ),
      http.delete(/\/auth\/me\/authentication\/github$/, () => {
        disconnected = true;
        return HttpResponse.json({ message: 'disconnected' });
      }),
    );

    renderSection(<ConnectedAccountsSection />);

    fireEvent.click(await screen.findByRole('button', { name: 'Disconnect' }));
    expect(await screen.findByRole('button', { name: 'Confirm disconnect' })).toBeInTheDocument();
    expect(disconnected).toBe(false);

    fireEvent.click(screen.getByRole('button', { name: 'Confirm disconnect' }));
    await waitFor(() => expect(disconnected).toBe(true));
  });
});

describe('PasswordSection', () => {
  it('offers to set a first password when none exists', async () => {
    server.use(http.get(/\/auth\/me\/authentication$/, () => HttpResponse.json(authenticationResponse())));

    renderSection(<PasswordSection />);

    expect(await screen.findByRole('button', { name: 'Set password' })).toBeInTheDocument();
    expect(screen.queryByLabelText('Current password')).not.toBeInTheDocument();
  });

  it('rejects a password that does not meet the policy before calling the server', async () => {
    let posted = false;
    server.use(
      http.get(/\/auth\/me\/authentication$/, () => HttpResponse.json(authenticationResponse())),
      http.post(/\/auth\/me\/password$/, () => {
        posted = true;
        return HttpResponse.json({ message: 'password saved' });
      }),
    );

    renderSection(<PasswordSection />);

    fireEvent.change(await screen.findByLabelText('Password'), { target: { value: 'short' } });
    fireEvent.change(screen.getByLabelText('Confirm password'), { target: { value: 'short' } });
    fireEvent.click(screen.getByRole('button', { name: 'Set password' }));

    expect(await screen.findByText('Use at least 8 characters.')).toBeInTheDocument();
    expect(posted).toBe(false);
  });

  it('saves a valid password', async () => {
    let body: unknown = null;
    server.use(
      http.get(/\/auth\/me\/authentication$/, () => HttpResponse.json(authenticationResponse())),
      http.post(/\/auth\/me\/password$/, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json({ message: 'password saved' });
      }),
    );

    renderSection(<PasswordSection />);

    fireEvent.change(await screen.findByLabelText('Password'), { target: { value: 'Str0ng!Pass' } });
    fireEvent.change(screen.getByLabelText('Confirm password'), { target: { value: 'Str0ng!Pass' } });
    fireEvent.click(screen.getByRole('button', { name: 'Set password' }));

    await waitFor(() => expect(body).toEqual({ new_password: 'Str0ng!Pass' }));
  });
});

describe('AuthenticationPage', () => {
  it('composes the sign-in sections and links to the existing security surface', async () => {
    server.use(
      http.get(/\/auth\/me\/authentication$/, () =>
        HttpResponse.json(authenticationResponse({ hasPassword: true })),
      ),
      http.get(/\/auth\/mfa\/status$/, () =>
        HttpResponse.json({
          mfa_enabled: true,
          required_by_org: false,
          required_for_instance_admin: false,
          backup_codes_remaining: 5,
        }),
      ),
      http.get(/\/auth\/webauthn\/credentials$/, () => HttpResponse.json({ credentials: [] })),
      http.get(/\/auth\/security\/activity/, () => HttpResponse.json({ entries: [] })),
    );

    const rootRoute = createRootRoute({ component: () => <AuthenticationPage /> });
    const router = createRouter({
      routeTree: rootRoute,
      history: createMemoryHistory({ initialEntries: ['/'] }),
    });

    render(
      <QueryClientProvider client={createTestQueryClient()}>
        <ThemeContext.Provider value={getThemeById('dark')}>
          <RouterProvider router={router} />
        </ThemeContext.Provider>
      </QueryClientProvider>,
    );

    expect(await screen.findByRole('heading', { name: 'Sign-in providers' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Password' })).toBeInTheDocument();
    expect(await screen.findByText('Two-factor authentication')).toBeInTheDocument();
    expect(await screen.findByText('Recent security activity')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'View all security activity' })).toBeInTheDocument();
  });
});
