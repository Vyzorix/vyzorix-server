import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { PolicyButton, usePolicyAction } from '@/ui/components/shared/policy-action';

const { server } = setupIntegrationTest();

function mfaStatus(requiredByOrg: boolean) {
  return http.get(/\/auth\/mfa\/status$/, () =>
    HttpResponse.json({
      mfa_enabled: false,
      required_by_org: requiredByOrg,
      required_for_instance_admin: false,
      backup_codes_remaining: 0,
    }),
  );
}

function organization(lifecycle: 'active' | 'inactive') {
  return http.get(/\/organizations\/org-1$/, () =>
    HttpResponse.json({ id: 'org-1', name: 'Acme', lifecycle }),
  );
}

function Probe() {
  const state = usePolicyAction('mfa');
  if (state.isLoading) return <span>loading</span>;
  return <span>{state.enforced ? 'enforced' : 'clear'}</span>;
}

function PausedProbe() {
  const state = usePolicyAction('paused');
  if (state.isLoading) return <span>loading</span>;
  return <span>{state.enforced ? 'paused' : 'active'}</span>;
}

function renderButton(mode: 'hide' | 'disable') {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <PolicyButton policy="mfa" mode={mode}>
          Add service account
        </PolicyButton>
        <Probe />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

function renderPausedButton() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <PolicyButton policy="paused">Add service account</PolicyButton>
        <PausedProbe />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({
    isAuthenticated: true,
    organizationId: 'org-1',
    mfaPolicyBlockedOrg: null,
  } as never);
});

describe('PolicyButton', () => {
  it('hides the action while the MFA policy applies', async () => {
    server.use(mfaStatus(true));
    renderButton('hide');

    expect(await screen.findByText('enforced')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add service account' })).not.toBeInTheDocument();
  });

  it('greys out the action while the MFA policy applies', async () => {
    server.use(mfaStatus(true));
    renderButton('disable');

    const button = await screen.findByRole('button', { name: 'Add service account' });
    expect(button).toBeDisabled();
    expect(button.closest('span')).toHaveAttribute('title');
  });

  it('leaves the action available when the policy does not apply', async () => {
    server.use(mfaStatus(false));
    renderButton('hide');

    expect(await screen.findByRole('button', { name: 'Add service account' })).toBeEnabled();
  });

  it('hides the action while the organisation is paused', async () => {
    server.use(organization('inactive'));
    renderPausedButton();

    expect(await screen.findByText('paused')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add service account' })).not.toBeInTheDocument();
  });

  it('leaves the action available when the organisation is active', async () => {
    server.use(organization('active'));
    renderPausedButton();

    expect(await screen.findByText('active')).toBeInTheDocument();
    expect(await screen.findByRole('button', { name: 'Add service account' })).toBeEnabled();
  });
});
