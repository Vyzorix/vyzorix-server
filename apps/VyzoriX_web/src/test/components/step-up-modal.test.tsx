import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider, createMemoryHistory, createRootRoute, createRouter } from '@tanstack/react-router';
import { OverlayProvider, ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { StepUpModal } from '@/ui/components/shared/step-up-modal';

const { server } = setupIntegrationTest();

function renderModal(details: Parameters<typeof StepUpModal>[0]['details']) {
  const onVerified = vi.fn();
  const onCancel = vi.fn();
  const rootRoute = createRootRoute({
    component: () => <StepUpModal details={details} onVerified={onVerified} onCancel={onCancel} />,
  });
  const router = createRouter({
    routeTree: rootRoute,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  });

  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <OverlayProvider mode="auto">
          <RouterProvider router={router} />
        </OverlayProvider>
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );

  return { onVerified, onCancel };
}

beforeEach(() => {
  server.use(
    http.post(/\/auth\/step-up\/verify$/, () =>
      HttpResponse.json({ success: true, action: 'api-keys', expires_at: Date.now() + 300_000 }),
    ),
  );
});

describe('StepUpModal', () => {
  it('verifies an authenticator code and reports success', async () => {
    const { onVerified } = renderModal({
      action: 'api-keys',
      challenge_id: 'challenge-1',
      methods: ['totp', 'backup_code'],
    });

    fireEvent.change(await screen.findByLabelText('Authenticator or backup code'), {
      target: { value: '123456' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Confirm' }));

    await waitFor(() => expect(onVerified).toHaveBeenCalledTimes(1));
  });

  it('shows the email-code variant when email is the only method', async () => {
    renderModal({
      action: 'sessions',
      challenge_id: 'challenge-2',
      methods: ['email', 'mfa_enroll'],
    });

    expect(await screen.findByLabelText('Email code')).toBeInTheDocument();
    expect(screen.getByText('Set up two-factor authentication instead')).toBeInTheDocument();
  });
});

function installPlatformAuthenticator(get: ReturnType<typeof vi.fn>) {
  (window as unknown as { PublicKeyCredential?: unknown }).PublicKeyCredential = function PublicKeyCredential() {};
  Object.defineProperty(navigator, 'credentials', {
    configurable: true,
    value: { get, create: vi.fn() },
  });
}

function fakeAssertion() {
  return {
    id: 'cred-1',
    rawId: new Uint8Array([1, 2]).buffer,
    type: 'public-key',
    getClientExtensionResults: () => ({}),
    response: {
      clientDataJSON: new Uint8Array([1]).buffer,
      authenticatorData: new Uint8Array([1]).buffer,
      signature: new Uint8Array([1]).buffer,
      userHandle: null,
    },
  };
}

afterEach(() => {
  delete (window as unknown as { PublicKeyCredential?: unknown }).PublicKeyCredential;
  Object.defineProperty(navigator, 'credentials', { configurable: true, value: undefined });
});

describe('StepUpModal method choice', () => {
  it('offers the emailed code or the authenticator on a desktop challenge', async () => {
    renderModal({
      action: 'api-keys',
      challenge_id: 'challenge-3',
      methods: ['email', 'totp', 'backup_code'],
    });

    fireEvent.click(await screen.findByRole('button', { name: 'Use authenticator app' }));
    expect(await screen.findByLabelText('Authenticator or backup code')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Use the emailed code instead' }));
    expect(await screen.findByLabelText('Email code')).toBeInTheDocument();
  });

  it('opens the device lock when the server offers webauthn', async () => {
    const get = vi.fn().mockResolvedValue(fakeAssertion());
    installPlatformAuthenticator(get);
    server.use(
      http.post(/\/auth\/step-up\/webauthn\/begin$/, () =>
        HttpResponse.json({ public_key: { challenge: 'AA', allowCredentials: [] } }),
      ),
      http.post(/\/auth\/step-up\/webauthn\/finish/, () => HttpResponse.json({ success: true })),
    );

    const { onVerified } = renderModal({
      action: 'api-keys',
      challenge_id: 'challenge-4',
      methods: ['webauthn', 'totp', 'backup_code'],
    });

    expect(await screen.findByText(/Use your fingerprint/)).toBeInTheDocument();
    await waitFor(() => expect(get).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(onVerified).toHaveBeenCalledTimes(1));
  });

  it('falls back to a typed code when the device lock is cancelled', async () => {
    const get = vi.fn().mockRejectedValue(
      Object.assign(new Error('The operation was cancelled'), { name: 'NotAllowedError' }),
    );
    installPlatformAuthenticator(get);
    server.use(
      http.post(/\/auth\/step-up\/webauthn\/begin$/, () =>
        HttpResponse.json({ public_key: { challenge: 'AA', allowCredentials: [] } }),
      ),
    );

    renderModal({
      action: 'api-keys',
      challenge_id: 'challenge-5',
      methods: ['webauthn', 'totp', 'backup_code'],
    });

    expect(await screen.findByLabelText('Authenticator or backup code')).toBeInTheDocument();
  });
});
