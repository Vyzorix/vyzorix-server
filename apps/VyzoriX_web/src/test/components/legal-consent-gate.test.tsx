import { describe, it, expect, beforeEach } from 'vitest';
import { act, render, screen, fireEvent, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { LegalConsentGate } from '@/ui/components/layout/legal-consent-gate';
import { notifyConsentRequired } from '@/lib/legal/consent-signal';

const { server } = setupIntegrationTest();

const terms = {
  kind: 'terms',
  version: '1',
  title: 'Terms of service',
  body_md: 'Be kind to the devices.',
  effective_at: 1,
  updated_at: 1,
};

function renderGate() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <LegalConsentGate>
          <div>console content</div>
        </LegalConsentGate>
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({ isAuthenticated: true, user: null } as never);
});

describe('LegalConsentGate', () => {
  it('renders the console when nothing is pending', async () => {
    server.use(http.get(/\/auth\/me\/consents$/, () => HttpResponse.json({ documents: [] })));

    renderGate();

    expect(await screen.findByText('console content')).toBeInTheDocument();
  });

  it('blocks the console and records acceptance', async () => {
    let pending = true;
    let accepted: unknown = null;

    server.use(
      http.get(/\/auth\/me\/consents$/, () =>
        HttpResponse.json({
          documents: pending ? [terms] : [],
          instance_admin: { name: 'Acme Devices Ltd', contact_email: 'legal@acme.example', jurisdiction: '', updated_at: 1 },
        }),
      ),
      http.post(/\/auth\/me\/consents$/, async ({ request }) => {
        accepted = await request.json();
        pending = false;
        return HttpResponse.json({ message: 'accepted' });
      }),
    );

    renderGate();

    expect(await screen.findByText('Terms of service')).toBeInTheDocument();
    expect(screen.getByText('Be kind to the devices.')).toBeInTheDocument();
    expect(screen.getByText('Acme Devices Ltd')).toBeInTheDocument();
    expect(screen.queryByText('console content')).not.toBeInTheDocument();

    const acceptButton = screen.getByRole('button', { name: 'Accept and continue' });
    expect(acceptButton).toBeDisabled();

    fireEvent.click(screen.getByRole('checkbox', { name: /I have read and agree to Terms of service/ }));
    expect(acceptButton).not.toBeDisabled();
    fireEvent.click(acceptButton);

    await waitFor(() => expect(accepted).toEqual({ kind: 'terms', version: '1' }));
    expect(await screen.findByText('console content')).toBeInTheDocument();
  });

  it('re-checks when the server reports a new version mid-session', async () => {
    let pending = false;
    server.use(
      http.get(/\/auth\/me\/consents$/, () =>
        HttpResponse.json({
          documents: pending ? [terms] : [],
          instance_admin: { name: 'Acme Devices Ltd', contact_email: 'legal@acme.example', jurisdiction: '', updated_at: 1 },
        }),
      ),
    );

    renderGate();

    expect(await screen.findByText('console content')).toBeInTheDocument();

    pending = true;
    await act(async () => {
      notifyConsentRequired();
    });

    expect(await screen.findByText('Terms of service')).toBeInTheDocument();
    expect(screen.queryByText('console content')).not.toBeInTheDocument();
  });

  it('requires every document to be checked before accepting', async () => {
    const privacy = {
      ...terms,
      kind: 'privacy',
      title: 'Privacy policy',
      body_md: 'We keep device data to run the service.',
    };
    let pending = [terms, privacy];
    const accepted: string[] = [];

    server.use(
      http.get(/\/auth\/me\/consents$/, () => HttpResponse.json({ documents: pending })),
      http.post(/\/auth\/me\/consents$/, async ({ request }) => {
        const body = (await request.json()) as { kind: string };
        accepted.push(body.kind);
        pending = pending.filter((doc) => doc.kind !== body.kind);
        return HttpResponse.json({ message: 'accepted' });
      }),
    );

    renderGate();

    const acceptButton = await screen.findByRole('button', { name: 'Accept and continue' });
    expect(acceptButton).toBeDisabled();

    fireEvent.click(screen.getByRole('checkbox', { name: /I have read and agree to Terms of service/ }));
    expect(acceptButton).toBeDisabled();

    fireEvent.click(screen.getByRole('checkbox', { name: /I have read and agree to Privacy policy/ }));
    expect(acceptButton).not.toBeDisabled();
    fireEvent.click(acceptButton);

    await waitFor(() => expect(accepted.sort()).toEqual(['privacy', 'terms']));
    expect(await screen.findByText('console content')).toBeInTheDocument();
  });

  it('lets a person decline by signing out', async () => {
    let loggedOut = false;
    server.use(
      http.get(/\/auth\/me\/consents$/, () => HttpResponse.json({ documents: [terms] })),
      http.post(/\/auth\/logout$/, () => {
        loggedOut = true;
        return HttpResponse.json({ message: 'logged out' });
      }),
    );
    renderGate();

    fireEvent.click(await screen.findByRole('button', { name: 'Sign out' }));

    await waitFor(() => expect(loggedOut).toBe(true));
  });

  it('requires a fresh check when the document version changes', async () => {
    let version = '1';
    server.use(
      http.get(/\/auth\/me\/consents$/, () =>
        HttpResponse.json({ documents: [{ ...terms, version }] }),
      ),
    );

    renderGate();

    fireEvent.click(
      await screen.findByRole('checkbox', { name: /I have read and agree to Terms of service/ }),
    );
    expect(screen.getByRole('button', { name: 'Accept and continue' })).not.toBeDisabled();

    version = '2';
    await act(async () => {
      notifyConsentRequired();
    });

    expect(await screen.findByText(/Version 2/)).toBeInTheDocument();
    expect(
      screen.getByRole('checkbox', { name: /I have read and agree to Terms of service/ }),
    ).not.toBeChecked();
    expect(screen.getByRole('button', { name: 'Accept and continue' })).toBeDisabled();
  });

  it('shows a friendly error and retries in place when the check cannot reach the server', async () => {
    let calls = 0;
    server.use(
      http.get(/\/auth\/me\/consents$/, () => {
        calls += 1;
        return HttpResponse.error();
      }),
    );

    renderGate();

    expect(await screen.findByText('Could not reach the server')).toBeInTheDocument();
    expect(screen.queryByText(/Circuit OPEN/)).not.toBeInTheDocument();

    const before = calls;
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    await waitFor(() => expect(calls).toBeGreaterThan(before));
  });

  it('offers a login action when the consent check says the session ended', async () => {
    server.use(
      http.get(/\/auth\/me\/consents$/, () =>
        HttpResponse.json(
          { error: { code: 'AUTH_SESSION_EXPIRED', message: 'session expired' } },
          { status: 401 },
        ),
      ),
    );

    renderGate();

    expect(await screen.findByText('Your session has ended')).toBeInTheDocument();
    expect(
      await screen.findByRole('button', { name: 'Log in to get another session' }),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Try again' })).not.toBeInTheDocument();
  });
});
