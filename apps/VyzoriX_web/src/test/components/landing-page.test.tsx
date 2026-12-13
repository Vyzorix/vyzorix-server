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
  it('renders the public hero and the primary call to action', async () => {
    renderLanding();
    expect(
      await screen.findByRole('heading', { level: 1, name: /Your old phones\.\s*Your own server\./ }),
    ).toBeInTheDocument();
    expect(screen.getAllByRole('link', { name: 'Get started free' })[0]).toHaveAttribute('href', '/get-started');
    expect(screen.getByRole('link', { name: 'Sign in' })).toHaveAttribute('href', '/login');
  });

  it('lists the product pillars', async () => {
    renderLanding();
    await screen.findByRole('heading', { level: 1 });
    expect(screen.getByRole('heading', { name: 'From the drawer to the datacenter.' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Plays well with your stack.' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'One console. The whole estate.' })).toBeInTheDocument();
  });

  it('offers the console to an authenticated visitor', async () => {
    useAuthStore.setState({ isAuthenticated: true, sessionChecked: true } as never);
    renderLanding();
    const links = await screen.findAllByRole('link', { name: 'Open the console' });
    expect(links.length).toBeGreaterThan(0);
    for (const link of links) {
      expect(link).toHaveAttribute('href', '/app');
    }
  });

  it('reports the console version in the footer', async () => {
    renderLanding();
    await screen.findByRole('heading', { level: 1 });
    expect(screen.getByTestId('app-version')).toHaveTextContent(/^console (dev|v\d)/i);
  });

  it('links to the Vyzorix Facebook page from the footer', async () => {
    renderLanding();
    const link = await screen.findByRole('link', { name: 'Follow Vyzorix on Facebook' });
    expect(link).toHaveAttribute('href', 'https://www.facebook.com/1533984456463972');
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noreferrer');
  });
});
