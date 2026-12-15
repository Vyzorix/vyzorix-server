import { beforeEach, describe, expect, it } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { PrivacyPolicyTab } from '@/ui/pages/organization-settings/privacy-policy-tab';

const { server } = setupIntegrationTest();

const DEFAULTS = {
  member_privacy_overrides: true,
  presence_visibility: 'everyone',
  redact_member_ips: true,
  redact_member_emails: true,
  redact_member_locations: true,
  redact_member_terminal: true,
  redact_member_apps: true,
  honour_audit_hiding: true,
  org_quiet_hours: '',
  org_quiet_days: [],
};

function capabilitiesHandler(org: string[]) {
  return http.get(/me\/capabilities/, () =>
    HttpResponse.json({ personal: [], instance: [], org, instance_role: 'none' }),
  );
}

function policyHandler(onPatch?: (body: unknown) => void) {
  return [
    http.get(/\/organizations\/org-1\/policy$/, () =>
      HttpResponse.json({ policy: {}, defaults: DEFAULTS }),
    ),
    http.patch(/\/organizations\/org-1\/policy$/, async ({ request }) => {
      const body = await request.json();
      onPatch?.(body);
      return HttpResponse.json({ policy: {}, defaults: DEFAULTS });
    }),
  ];
}

function renderTab() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <PrivacyPolicyTab />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({ isAuthenticated: true, organizationId: 'org-1' } as never);
});

describe('PrivacyPolicyTab', () => {
  it('saves the privacy policy keys', async () => {
    let patchBody: unknown;
    server.use(capabilitiesHandler(['settings.write:org:*']), ...policyHandler((body) => {
      patchBody = body;
    }));

    renderTab();

    const redact = await screen.findByRole('checkbox', { name: 'Redact member IP addresses' });
    fireEvent.click(redact);
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }));

    await waitFor(() =>
      expect(patchBody).toMatchObject({
        policy: {
          member_privacy_overrides: true,
          presence_visibility: 'everyone',
          redact_member_ips: false,
          redact_member_emails: true,
          redact_member_locations: true,
          redact_member_terminal: true,
          redact_member_apps: true,
          honour_audit_hiding: true,
          org_quiet_hours: '',
          org_quiet_days: [],
        },
      }),
    );
  });

  it('saves the terminal and app redaction switches', async () => {
    let patchBody: unknown;
    server.use(capabilitiesHandler(['settings.write:org:*']), ...policyHandler((body) => {
      patchBody = body;
    }));

    renderTab();

    const redactTerminal = await screen.findByRole('checkbox', {
      name: 'Redact member terminal data',
    });
    fireEvent.click(redactTerminal);
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }));

    await waitFor(() =>
      expect(patchBody).toMatchObject({
        policy: {
          redact_member_terminal: false,
          redact_member_apps: true,
        },
      }),
    );
  });

  it('is read only without settings.write', async () => {
    server.use(capabilitiesHandler([]), ...policyHandler());

    renderTab();

    expect(
      await screen.findByText('You can see the rules this organisation applies to its members.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('checkbox', { name: 'Redact member IP addresses' })).toBeDisabled();
    expect(screen.queryByRole('button', { name: 'Save changes' })).not.toBeInTheDocument();
  });

  it('rejects an invalid quiet-hours window before saving', async () => {
    server.use(capabilitiesHandler(['settings.write:org:*']), ...policyHandler());

    renderTab();

    const quietHours = await screen.findByLabelText('Quiet window');
    fireEvent.change(quietHours, { target: { value: '25:00-06:00' } });

    expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled();
    expect(
      screen.getByText('Use a 24-hour window such as 22:00-06:00, or leave it empty.'),
    ).toBeInTheDocument();
  });
});
