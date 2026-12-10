import { describe, it, expect, beforeEach } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { SignInPolicyPage } from '@/ui/pages/admin-sign-in-policy/sign-in-policy-page';

const { server } = setupIntegrationTest();

function mfaStatus(overrides?: Record<string, unknown>) {
  return http.get(/\/auth\/mfa\/status$/, () =>
    HttpResponse.json({
      mfa_enabled: false,
      required_by_org: false,
      required_for_instance_admin: false,
      backup_codes_remaining: 0,
      ...overrides,
    }),
  );
}

beforeEach(() => {
  server.use(
    mfaStatus(),
    http.get(/\/auth\/methods$/, () =>
      HttpResponse.json({ password: true, passkey: true, google: false, github: false }),
    ),
  );
});

function capabilities(instanceRole: string, instance: string[] = []) {
  return http.get(/me\/capabilities/, () =>
    HttpResponse.json({ personal: [], instance, org: [], instance_role: instanceRole }),
  );
}

function policy(overrides?: Record<string, unknown>) {
  return {
    registration_mode: 'open',
    allowed_registration_domains: ['example.com'],
    google_allowed_hd: [],
    github_allowed_orgs: [],
    password_sign_in: true,
    updated_at: 1,
    ...overrides,
  };
}

function usage() {
  return {
    total_accounts: 4,
    mfa_accounts: 2,
    password_only_accounts: 1,
    providers: [
      { id: 'google', label: 'Google', configured: false },
      { id: 'github', label: 'GitHub', configured: false },
    ],
    methods: [
      { id: 'password', label: 'Password', accounts: 4 },
      { id: 'github', label: 'GitHub', accounts: 1 },
      { id: 'google', label: 'Google', accounts: 0 },
      { id: 'passkey', label: 'Passkey', accounts: 1 },
    ],
  };
}

function renderPage() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <SignInPolicyPage />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

describe('SignInPolicyPage', () => {
  it('shows the server refusal to a caller without instance authority', async () => {
    server.use(
      capabilities('none', []),
      http.get(/\/instance\/authentication$/, () =>
        HttpResponse.json(
          {
            error: {
              code: 'AUTHZ_INSUFFICIENT_PERMISSIONS',
              message: 'insufficient instance authority',
            },
          },
          { status: 403 },
        ),
      ),
      http.get(/\/instance\/authentication\/usage$/, () => HttpResponse.json(usage())),
      http.get(/\/instance\/legal$/, () => HttpResponse.json({ documents: [] })),
    );

    renderPage();

    expect(await screen.findByText('Not permitted')).toBeInTheDocument();
    expect(screen.getByText(/insufficient instance authority/i)).toBeInTheDocument();
  });

  it('loads the policy and usage', async () => {
    server.use(
      capabilities('instance_admin', ['instance.read:instance:*', 'instance.write:instance:*']),
      http.get(/\/instance\/authentication$/, () => HttpResponse.json(policy())),
      http.get(/\/instance\/authentication\/usage$/, () => HttpResponse.json(usage())),
      http.get(/\/instance\/legal$/, () => HttpResponse.json({ documents: [] })),
    );

    renderPage();

    expect(await screen.findByRole('heading', { name: 'Registration' })).toBeInTheDocument();
    expect(screen.getByLabelText('Allowed email domains')).toHaveValue('example.com');
    expect(await screen.findByRole('heading', { name: 'Sign-in usage' })).toBeInTheDocument();
    expect(screen.getAllByText('4').length).toBeGreaterThan(0);
    expect(screen.getByText('Passkey')).toBeInTheDocument();
  });

  it('saves normalized list entries', async () => {
    let body: unknown = null;
    server.use(
      capabilities('instance_admin', ['instance.read:instance:*', 'instance.write:instance:*']),
      http.get(/\/instance\/authentication$/, () => HttpResponse.json(policy())),
      http.get(/\/instance\/authentication\/usage$/, () => HttpResponse.json(usage())),
      http.get(/\/instance\/legal$/, () => HttpResponse.json({ documents: [] })),
      http.put(/\/instance\/authentication$/, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(policy());
      }),
    );

    renderPage();

    fireEvent.change(await screen.findByLabelText('Allowed email domains'), {
      target: { value: 'example.com\nsub.example.org, other.test' },
    });
    fireEvent.change(screen.getByLabelText('Allowed GitHub organisations'), {
      target: { value: 'Acme\nother' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }));

    await waitFor(() =>
      expect(body).toMatchObject({
        allowed_registration_domains: ['example.com', 'sub.example.org', 'other.test'],
        github_allowed_orgs: ['acme', 'other'],
        expected_updated_at: 1,
      }),
    );
  });

  it('is read-only without instance write authority', async () => {
    server.use(
      capabilities('instance_viewer', ['instance.read:instance:*']),
      http.get(/\/instance\/authentication$/, () => HttpResponse.json(policy())),
      http.get(/\/instance\/authentication\/usage$/, () => HttpResponse.json(usage())),
      http.get(/\/instance\/legal$/, () => HttpResponse.json({ documents: [] })),
    );

    renderPage();

    expect(await screen.findByText('Read only')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled();
    expect(screen.getByLabelText('Allowed email domains')).toBeDisabled();
  });

  it('is readable but read-only for an instance admin without MFA', async () => {
    server.use(
      capabilities('instance_admin', ['instance.read:instance:*', 'instance.write:instance:*']),
      http.get(/\/instance\/authentication$/, () => HttpResponse.json(policy())),
      http.get(/\/instance\/authentication\/usage$/, () => HttpResponse.json(usage())),
      http.get(/\/instance\/legal$/, () => HttpResponse.json({ documents: [] })),
      mfaStatus({ required_for_instance_admin: true, mfa_enabled: false }),
    );

    renderPage();

    expect(await screen.findByRole('heading', { name: 'Registration' })).toBeInTheDocument();
    expect(screen.getByLabelText('Allowed email domains')).toHaveValue('example.com');
    expect(screen.getByLabelText('Allowed email domains')).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled();
    expect(
      screen.getByText(/instance administration requires two-factor authentication before changes/i),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Set up two-factor authentication' })).toBeInTheDocument();
  });

  it('keeps Save disabled until something changes', async () => {
    server.use(
      capabilities('instance_admin', ['instance.read:instance:*', 'instance.write:instance:*']),
      http.get(/\/instance\/authentication$/, () => HttpResponse.json(policy())),
      http.get(/\/instance\/authentication\/usage$/, () => HttpResponse.json(usage())),
      http.get(/\/instance\/legal$/, () => HttpResponse.json({ documents: [], history: [] })),
    );

    renderPage();

    const save = await screen.findByRole('button', { name: 'Save changes' });
    expect(save).toBeDisabled();
  });

  it('rejects an invalid domain before it reaches the server', async () => {
    server.use(
      capabilities('instance_admin', ['instance.read:instance:*', 'instance.write:instance:*']),
      http.get(/\/instance\/authentication$/, () => HttpResponse.json(policy())),
      http.get(/\/instance\/authentication\/usage$/, () => HttpResponse.json(usage())),
      http.get(/\/instance\/legal$/, () => HttpResponse.json({ documents: [], history: [] })),
    );

    renderPage();

    fireEvent.change(await screen.findByLabelText('Allowed email domains'), {
      target: { value: 'https://not-a-host' },
    });

    expect(await screen.findByText(/Not a hostname/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled();
  });

  it('requires a typed confirmation before turning passwords off', async () => {
    let body: unknown = null;
    server.use(
      capabilities('instance_admin', ['instance.read:instance:*', 'instance.write:instance:*']),
      http.get(/\/instance\/authentication$/, () => HttpResponse.json(policy())),
      http.get(/\/instance\/authentication\/usage$/, () => HttpResponse.json(usage())),
      http.get(/\/instance\/legal$/, () => HttpResponse.json({ documents: [], history: [] })),
      http.put(/\/instance\/authentication$/, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(policy({ password_sign_in: false }));
      }),
    );

    renderPage();

    fireEvent.click(await screen.findByLabelText('Allow password sign-in'));
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }));

    const dialog = await screen.findByRole('dialog');
    const confirm = within(dialog).getByRole('button', { name: 'Save changes' });
    expect(confirm).toBeDisabled();

    fireEvent.change(within(dialog).getByLabelText('Type the confirmation phrase'), {
      target: { value: 'disable passwords' },
    });
    expect(confirm).not.toBeDisabled();

    fireEvent.click(confirm);

    await waitFor(() => expect(body).toMatchObject({ password_sign_in: false }));
  });

  it('surfaces a concurrent save instead of overwriting it', async () => {
    server.use(
      capabilities('instance_admin', ['instance.read:instance:*', 'instance.write:instance:*']),
      http.get(/\/instance\/authentication$/, () => HttpResponse.json(policy())),
      http.get(/\/instance\/authentication\/usage$/, () => HttpResponse.json(usage())),
      http.get(/\/instance\/legal$/, () => HttpResponse.json({ documents: [], history: [] })),
      http.put(/\/instance\/authentication$/, () =>
        HttpResponse.json({ error: { message: 'the sign-in policy changed' } }, { status: 409 }),
      ),
    );

    renderPage();

    fireEvent.change(await screen.findByLabelText('Allowed email domains'), {
      target: { value: 'example.com\nnew.test' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }));

    expect(
      await screen.findByText(/The policy changed while you were editing/i),
    ).toBeInTheDocument();
  });

  it('warns when a provider is not configured', async () => {
    server.use(
      capabilities('instance_admin', ['instance.read:instance:*', 'instance.write:instance:*']),
      http.get(/\/instance\/authentication$/, () => HttpResponse.json(policy())),
      http.get(/\/instance\/authentication\/usage$/, () => HttpResponse.json(usage())),
      http.get(/\/instance\/legal$/, () => HttpResponse.json({ documents: [], history: [] })),
    );

    renderPage();

    expect(
      await screen.findByText('Google is not configured on this server'),
    ).toBeInTheDocument();
    expect(screen.getByText('GitHub is not configured on this server')).toBeInTheDocument();
  });
});
