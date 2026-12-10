import { describe, it, expect, beforeEach, vi } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { QueryClientProvider } from '@tanstack/react-query';
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from '@tanstack/react-router';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { LoginPage } from '@/ui/pages/login/login-page';
import { useAuthStore } from '@/stores';
import { useOnboardingStore } from '@/stores/onboarding-store';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';

const { server } = setupIntegrationTest();

const theme = getThemeById('dark');

function buildRouter() {
  const rootRoute = createRootRoute({ component: () => <Outlet /> });
  const tree = rootRoute.addChildren([
    createRoute({ getParentRoute: () => rootRoute, path: '/', component: () => <div>home page</div> }),
    createRoute({ getParentRoute: () => rootRoute, path: '/login', component: () => <LoginPage /> }),
    createRoute({ getParentRoute: () => rootRoute, path: '/welcome', component: () => <div>welcome flow</div> }),
    createRoute({ getParentRoute: () => rootRoute, path: '/app', component: () => <div>app home</div> }),
    createRoute({ getParentRoute: () => rootRoute, path: '/app/devices', component: () => <div>devices</div> }),
  ]);
  return createRouter({ routeTree: tree, history: createMemoryHistory({ initialEntries: ['/login'] }) });
}

function renderLogin() {
  const router = buildRouter();
  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={theme}>
        <RouterProvider router={router} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
  return router;
}

beforeEach(() => {
  server.use(
    http.get(/\/auth\/methods$/, () => HttpResponse.json({ password: true, passkey: false })),
    http.get(/\/auth\/sso\/[^/]+$/, () => HttpResponse.json({ enabled: true, button_label: 'Continue with SSO' })),
  );
  window.localStorage.clear();
  useOnboardingStore.setState({ status: 'unknown', userId: null, step: 0 });
  useAuthStore.setState({
    isAuthenticated: false,
    user: null,
    accessToken: null,
    refreshToken: null,
    organizationId: null,
    mfaChallenge: null,
  } as never);
});

describe('LoginPage', () => {
  it('renders the email and password fields and a sign-in button', async () => {
    renderLogin();
    expect(await screen.findByLabelText("Email")).toBeInTheDocument();
    expect(screen.getByLabelText("Password")).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Sign in' })).toBeInTheDocument();
  });

  it('reports the console version on the sign-in screen', async () => {
    renderLogin();
    expect(await screen.findByTestId('app-version')).toHaveTextContent(/^console (dev|v\d)/i);
  });

  it('disables sign-in until both fields are filled', async () => {
    renderLogin();
    const button = await screen.findByRole('button', { name: 'Sign in' });
    expect(button).toBeDisabled();

    fireEvent.change(screen.getByLabelText("Email"), { target: { value: 'dev@vyzorix.local' } });
    expect(button).toBeDisabled();

    fireEvent.change(screen.getByLabelText("Password"), { target: { value: 'DevPassword123!' } });
    expect(button).toBeEnabled();
  });

  it('signs in with valid credentials and authenticates the store', async () => {
    renderLogin();
    fireEvent.change(await screen.findByLabelText("Email"), { target: { value: 'dev@vyzorix.local' } });
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: 'DevPassword123!' } });
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));

    await waitFor(() => expect(useAuthStore.getState().isAuthenticated).toBe(true));

    expect(useAuthStore.getState().user?.email).toBe('test@vyzorix.com');
  });

  it('opens the welcome flow when the user has not finished onboarding', async () => {
    const router = renderLogin();
    fireEvent.change(await screen.findByLabelText('Email'), { target: { value: 'dev@vyzorix.local' } });
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'DevPassword123!' } });
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));

    await waitFor(() => expect(router.state.location.pathname).toBe('/welcome'));
  });

  it('skips the welcome flow once onboarding is complete for this browser', async () => {
    window.localStorage.setItem(
      'vyzorix.onboarding',
      JSON.stringify({ 'user-test-1': { step: 4, updatedAt: Date.now(), completedAt: Date.now() } }),
    );
    const router = renderLogin();
    fireEvent.change(await screen.findByLabelText('Email'), { target: { value: 'dev@vyzorix.local' } });
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'DevPassword123!' } });
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));

    await waitFor(() => expect(router.state.location.pathname).toBe('/app'));
  });

  it('shows an error when the credentials are rejected', async () => {

    server.use(
      http.post('/v1/auth/login', () =>
        HttpResponse.json({ error: 'invalid_credentials', message: 'Invalid email or password' }, { status: 401 }),
      ),
    );

    renderLogin();
    fireEvent.change(await screen.findByLabelText("Email"), { target: { value: 'dev@vyzorix.local' } });
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: 'wrong-password' } });
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));

    expect(await screen.findByText(/invalid email or password/i)).toBeInTheDocument();
    expect(useAuthStore.getState().isAuthenticated).toBe(false);
  });

  it('offers passkey sign-in and hides the password form when passwords are off', async () => {
    server.use(http.get(/\/auth\/methods$/, () => HttpResponse.json({ password: false, passkey: true })));
    Object.defineProperty(window, 'PublicKeyCredential', { value: class {}, configurable: true });
    Object.defineProperty(navigator, 'credentials', { value: { get: vi.fn() }, configurable: true });

    try {
      renderLogin();

      expect(await screen.findByRole('button', { name: 'Sign in with a passkey' })).toBeInTheDocument();
      await waitFor(() => expect(screen.queryByLabelText('Email')).not.toBeInTheDocument());
      expect(screen.getByText(/password sign-in is turned off/i)).toBeInTheDocument();
    } finally {
      Object.defineProperty(window, 'PublicKeyCredential', { value: undefined, configurable: true });
      Object.defineProperty(navigator, 'credentials', { value: undefined, configurable: true });
    }
  });

  it('links to the public terms and privacy page', async () => {
    renderLogin();

    const link = await screen.findByRole('link', { name: 'Terms & privacy' });
    expect(link).toHaveAttribute('href', '/legal');
  });

  it('offers organisation SSO by organisation id', async () => {
    renderLogin();

    const input = await screen.findByLabelText('Organisation ID for SSO');
    fireEvent.change(input, { target: { value: 'org-1' } });

    expect(screen.getByRole('button', { name: 'Continue with SSO' })).not.toBeDisabled();
  });
});
