import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { OverlayProvider, ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { PasskeySection } from '@/ui/pages/profile/passkey-section';

const { server } = setupIntegrationTest();

function installPlatformAuthenticator(credentials: {
  create?: ReturnType<typeof vi.fn>;
  get?: ReturnType<typeof vi.fn>;
}) {
  (window as unknown as { PublicKeyCredential?: unknown }).PublicKeyCredential = function PublicKeyCredential() {};
  Object.defineProperty(navigator, 'credentials', {
    configurable: true,
    value: { create: vi.fn(), get: vi.fn(), ...credentials },
  });
}

function renderSection() {
  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <OverlayProvider mode="auto">
          <PasskeySection />
        </OverlayProvider>
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  installPlatformAuthenticator({});
  server.use(
    http.get(/\/auth\/webauthn\/credentials$/, () =>
      HttpResponse.json({
        credentials: [
          {
            id: 'cred-1',
            label: 'Pixel 8 · Android',
            created_at: Date.now() - 86_400_000,
            last_used_at: null,
          },
        ],
      }),
    ),
    http.delete(/\/auth\/webauthn\/credentials\/cred-1$/, () => new HttpResponse(null, { status: 204 })),
  );
});

afterEach(() => {
  delete (window as unknown as { PublicKeyCredential?: unknown }).PublicKeyCredential;
  Object.defineProperty(navigator, 'credentials', { configurable: true, value: undefined });
});

describe('PasskeySection', () => {
  it('lists the registered passkeys', async () => {
    renderSection();

    expect(await screen.findByRole('heading', { name: 'Passkeys' })).toBeInTheDocument();
    expect(await screen.findByText('Pixel 8 · Android')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Remove' })).toBeInTheDocument();
  });

  it('asks for confirmation before removing a passkey', async () => {
    let deleted = false;
    server.use(
      http.delete(/\/auth\/webauthn\/credentials\/cred-1$/, () => {
        deleted = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );

    renderSection();
    fireEvent.click(await screen.findByRole('button', { name: 'Remove' }));
    expect(await screen.findByText('Remove this passkey?')).toBeInTheDocument();

    fireEvent.click(screen.getAllByRole('button', { name: 'Remove' }).at(-1)!);
    await waitFor(() => expect(deleted).toBe(true));
  });

  it('registers a new passkey with the platform authenticator', async () => {
    const create = vi.fn().mockResolvedValue({
      id: 'cred-new',
      rawId: new Uint8Array([1]).buffer,
      type: 'public-key',
      getClientExtensionResults: () => ({}),
      response: {
        clientDataJSON: new Uint8Array([1]).buffer,
        attestationObject: new Uint8Array([1]).buffer,
      },
    });
    installPlatformAuthenticator({ create });

    let finished = false;
    server.use(
      http.post(/\/auth\/webauthn\/register\/begin$/, () =>
        HttpResponse.json({
          session_id: 'session-1',
          public_key: {
            challenge: 'AA',
            user: { id: 'AA', name: 'user@example.test', displayName: 'User' },
            excludeCredentials: [],
          },
        }),
      ),
      http.post(/\/auth\/webauthn\/register\/finish/, () => {
        finished = true;
        return HttpResponse.json({
          id: 'cred-new',
          label: 'Chrome · Android',
          created_at: Date.now(),
        });
      }),
    );

    renderSection();
    fireEvent.click(await screen.findByRole('button', { name: 'Add a passkey' }));

    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(finished).toBe(true));
  });
});
