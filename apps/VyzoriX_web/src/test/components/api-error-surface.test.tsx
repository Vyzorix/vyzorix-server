import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import { RouterProvider, createRouter, createRootRoute, createMemoryHistory } from '@tanstack/react-router';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';

function renderSurface(error: unknown, mfaScope?: 'organisation' | 'instance') {
  const rootRoute = createRootRoute({
    component: () => (
      <ApiErrorSurface title="Could not load the resource" error={error} mfaScope={mfaScope} />
    ),
  });
  const router = createRouter({
    routeTree: rootRoute,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  });

  return render(
    <ThemeContext.Provider value={getThemeById('dark')}>
      <RouterProvider router={router} />
    </ThemeContext.Provider>,
  );
}

describe('ApiErrorSurface', () => {
  it('shows the MFA policy surface for AUTH_MFA_REQUIRED', async () => {
    renderSurface({ code: 'AUTH_MFA_REQUIRED', statusCode: 403, message: 'multi-factor authentication must be enrolled for this organisation' });

    expect(await screen.findByText('Two-factor authentication required')).toBeInTheDocument();
    expect(await screen.findByRole('button', { name: 'Set up two-factor authentication' })).toBeInTheDocument();
  });

  it('names the deployment, not the organisation, for an instance MFA requirement', async () => {
    renderSurface(
      {
        code: 'AUTH_MFA_REQUIRED',
        statusCode: 403,
        message: 'instance administration requires multi-factor authentication',
      },
      'instance',
    );

    expect(
      await screen.findByText(/deployment administration requires two-factor authentication/i),
    ).toBeInTheDocument();
    expect(screen.queryByText(/requires two-factor authentication before it opens/i)).not.toBeInTheDocument();
  });

  it('shows the server message for a permission denial', async () => {
    renderSurface({ code: 'AUTHZ_INSUFFICIENT_PERMISSIONS', statusCode: 403, message: 'you need members.read to view the roster' });

    expect(await screen.findByText('Not permitted')).toBeInTheDocument();
    expect(await screen.findByText('you need members.read to view the roster')).toBeInTheDocument();
  });

  it('shows a connection message for a transport failure', async () => {
    renderSurface({ code: 'internal_error', statusCode: 0, message: 'Network Error' });

    expect(await screen.findByText('Could not reach the server')).toBeInTheDocument();
  });

  it('turns a circuit-open error into a friendly connection message', async () => {
    renderSurface({ code: 'CIRCUIT_OPEN', statusCode: 500, message: 'Circuit OPEN: An unexpected error occurred' });

    expect(await screen.findByText('Could not reach the server')).toBeInTheDocument();
    expect(await screen.findByText(/The connection dropped while we checked/)).toBeInTheDocument();
    expect(screen.queryByText(/Circuit OPEN/)).not.toBeInTheDocument();
  });

  it('offers a retry button that does not submit a form', async () => {
    let retries = 0;
    const rootRoute = createRootRoute({
      component: () => (
        <ApiErrorSurface
          title="Could not load the resource"
          error={{ code: 'CIRCUIT_OPEN', statusCode: 500, message: 'Circuit OPEN: boom' }}
          onRetry={() => {
            retries += 1;
          }}
        />
      ),
    });
    const router = createRouter({
      routeTree: rootRoute,
      history: createMemoryHistory({ initialEntries: ['/'] }),
    });

    render(
      <ThemeContext.Provider value={getThemeById('dark')}>
        <RouterProvider router={router} />
      </ThemeContext.Provider>,
    );

    const button = await screen.findByRole('button', { name: 'Try again' });
    expect(button).toHaveAttribute('type', 'button');
    button.click();
    expect(retries).toBe(1);
  });

  it('offers a login action instead of a retry when the session ended', async () => {
    let logins = 0;
    const rootRoute = createRootRoute({
      component: () => (
        <ApiErrorSurface
          title="Could not check your agreements"
          error={{ code: 'AUTH_SESSION_EXPIRED', statusCode: 401, message: 'session expired' }}
          onRetry={() => {}}
          onLogin={() => {
            logins += 1;
          }}
        />
      ),
    });
    const router = createRouter({
      routeTree: rootRoute,
      history: createMemoryHistory({ initialEntries: ['/'] }),
    });

    render(
      <ThemeContext.Provider value={getThemeById('dark')}>
        <RouterProvider router={router} />
      </ThemeContext.Provider>,
    );

    expect(await screen.findByText('Your session has ended')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Try again' })).not.toBeInTheDocument();

    const button = await screen.findByRole('button', { name: 'Log in to get another session' });
    expect(button).toHaveAttribute('type', 'button');
    button.click();
    expect(logins).toBe(1);
  });
});
