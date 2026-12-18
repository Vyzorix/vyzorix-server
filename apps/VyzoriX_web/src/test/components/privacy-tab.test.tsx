import { beforeEach, describe, expect, it } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { PrivacyTab } from '@/ui/pages/profile/privacy-tab';

const { server } = setupIntegrationTest();

function accessHandler(events: unknown[] = []) {
  return http.get(/\/me\/privacy\/access$/, () => HttpResponse.json({ events }));
}

const SETTINGS = {
  hide_ip: false,
  hide_last_seen: false,
  hide_from_audit: false,
  dnd: { enabled: false, start_minute: 0, end_minute: 0, days: [], timezone: 'UTC' },
};

const POLICY = {
  member_privacy_overrides: true,
  presence_visibility: 'everyone',
  redact_member_ips: true,
  honour_audit_hiding: true,
};

beforeEach(() => {
  server.use(accessHandler());
});

function renderTab() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <PrivacyTab />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

describe('PrivacyTab', () => {
  it('shows the policy and saves only the changed field', async () => {
    let patchBody: unknown;
    server.use(
      http.get(/\/me\/privacy$/, () =>
        HttpResponse.json({ settings: SETTINGS, policy: POLICY, dnd_active: false }),
      ),
      http.patch(/\/me\/privacy$/, async ({ request }) => {
        patchBody = await request.json();
        return HttpResponse.json({
          settings: { ...SETTINGS, hide_ip: true },
          policy: POLICY,
          dnd_active: false,
        });
      }),
    );

    renderTab();

    const hideIp = await screen.findByRole('checkbox', { name: 'Hide my IP address' });
    expect(screen.getByText('Follows member settings')).toBeInTheDocument();

    fireEvent.click(hideIp);
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }));

    await waitFor(() => expect(patchBody).toEqual({ settings: { hide_ip: true } }));
  });

  it('sends terminal and app visibility when the member hides them', async () => {
    let patchBody: unknown;
    server.use(
      http.get(/\/me\/privacy$/, () =>
        HttpResponse.json({ settings: SETTINGS, policy: POLICY, dnd_active: false }),
      ),
      http.patch(/\/me\/privacy$/, async ({ request }) => {
        patchBody = await request.json();
        return HttpResponse.json({
          settings: { ...SETTINGS, hide_terminal: true, hide_apps: true },
          policy: POLICY,
          dnd_active: false,
        });
      }),
    );

    renderTab();

    fireEvent.click(await screen.findByRole('checkbox', { name: 'Hide my terminal activity' }));
    fireEvent.click(screen.getByRole('checkbox', { name: 'Hide my apps and app logs' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }));

    await waitFor(() =>
      expect(patchBody).toEqual({ settings: { hide_terminal: true, hide_apps: true } }),
    );
  });

  it('shows what the organisation enforces for terminal and app data', async () => {
    server.use(
      http.get(/\/me\/privacy$/, () =>
        HttpResponse.json({
          settings: SETTINGS,
          policy: { ...POLICY, redact_member_terminal: true, redact_member_apps: true },
          dnd_active: false,
        }),
      ),
    );

    renderTab();

    expect(await screen.findByText('Terminal and app data')).toBeInTheDocument();
    // The IP, email, location and terminal/app rows all report redaction.
    expect(screen.getAllByText('Redacted from other members').length).toBeGreaterThanOrEqual(4);
  });

  it('locks visibility controls when the organisation manages them', async () => {
    server.use(
      http.get(/\/me\/privacy$/, () =>
        HttpResponse.json({
          settings: SETTINGS,
          policy: { ...POLICY, member_privacy_overrides: false },
          dnd_active: false,
        }),
      ),
    );

    renderTab();

    expect(
      await screen.findByText('Visibility is managed by your organisation'),
    ).toBeInTheDocument();
    expect(screen.getByRole('checkbox', { name: 'Hide my IP address' })).toBeDisabled();
    expect(screen.getByRole('checkbox', { name: 'Enable do not disturb' })).toBeEnabled();
  });

  it('shows the active do-not-disturb state', async () => {
    server.use(
      http.get(/\/me\/privacy$/, () =>
        HttpResponse.json({
          settings: { ...SETTINGS, dnd: { ...SETTINGS.dnd, enabled: true } },
          policy: POLICY,
          dnd_active: true,
        }),
      ),
    );

    renderTab();

    expect(await screen.findByText('Active now')).toBeInTheDocument();
  });
});

describe('PrivacyTab profile fields', () => {
  it('saves a profile-field change', async () => {
    let patchBody: unknown;
    server.use(
      http.get(/\/me\/privacy$/, () =>
        HttpResponse.json({ settings: SETTINGS, policy: POLICY, dnd_active: false }),
      ),
      http.patch(/\/me\/privacy$/, async ({ request }) => {
        patchBody = await request.json();
        return HttpResponse.json({
          settings: { ...SETTINGS, hide_email: true },
          policy: POLICY,
          dnd_active: false,
        });
      }),
    );

    renderTab();

    const hideEmail = await screen.findByRole('checkbox', { name: 'Hide my email address' });
    fireEvent.click(hideEmail);
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }));

    await waitFor(() => expect(patchBody).toEqual({ settings: { hide_email: true } }));
  });
});

describe('PrivacyTab access transparency', () => {
  it('shows administrator access events', async () => {
    server.use(
      http.get(/\/me\/privacy$/, () =>
        HttpResponse.json({ settings: SETTINGS, policy: POLICY, dnd_active: false }),
      ),
      accessHandler([
        {
          id: 'event-1',
          actor_user_id: 'admin-1',
          actor_email: 'admin@example.test',
          action: 'view_profile',
          created_at: Date.now(),
        },
      ]),
    );

    renderTab();

    expect(await screen.findByText('Viewed your profile')).toBeInTheDocument();
    expect(screen.getByText(/admin@example.test/)).toBeInTheDocument();
  });
});
