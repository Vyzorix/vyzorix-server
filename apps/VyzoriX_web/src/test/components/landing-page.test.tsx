import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from '@tanstack/react-router';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { LandingPage } from '@/ui/pages/landing/landing-page';
import { useAuthStore } from '@/stores';

function buildRouter() {
  const rootRoute = createRootRoute({ component: () => <Outlet /> });
  const indexRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/',
    component: LandingPage,
  });
  const loginRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/login',
    component: () => <div>login page</div>,
  });
  const devicesRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/app/devices',
    component: () => <div>devices page</div>,
  });
  return createRouter({
    routeTree: rootRoute.addChildren([indexRoute, loginRoute, devicesRoute]),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  });
}

function renderLanding() {
  render(
    <ThemeContext.Provider value={getThemeById('dark')}>
      <RouterProvider router={buildRouter()} />
    </ThemeContext.Provider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({ isAuthenticated: false, sessionChecked: true } as never);
});

describe('LandingPage', () => {
  it('renders the public hero and sign-in call to action', async () => {
    renderLanding();
    expect(
      await screen.findByRole('heading', { level: 1, name: 'Turn an old Android phone into your own server.' }),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Sign in to the console' })).toHaveAttribute('href', '/login');
    expect(screen.getByText(/January 2027/)).toBeInTheDocument();
  });

  it('lists the product pillars', async () => {
    renderLanding();
    await screen.findByRole('heading', { level: 1 });
    expect(screen.getByRole('heading', { name: 'Estate enrolment' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'A real deploy pipeline' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Self-hosted' })).toBeInTheDocument();
  });

  it('offers the console to an authenticated visitor', async () => {
    useAuthStore.setState({ isAuthenticated: true, sessionChecked: true } as never);
    renderLanding();
    expect(await screen.findByRole('link', { name: 'Open the console' })).toHaveAttribute('href', '/app/devices');
  });
});
