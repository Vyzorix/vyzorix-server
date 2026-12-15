import { beforeEach, describe, expect, it } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { DevicePrivacyForm } from '@/ui/pages/devices/device-detail/settings/device-privacy-form';

const { server } = setupIntegrationTest();

function deviceHandler(isOwner: boolean, personal = false, onResolve?: () => void) {
  return http.get(/\/devices\/live-device$/, () => {
    onResolve?.();
    return HttpResponse.json({
      id: 'live-device',
      imei: 'live-device',
      status: 'online',
      is_owner: isOwner,
      personal,
    });
  });
}

function renderForm() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <DevicePrivacyForm imei="live-device" />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({ isAuthenticated: true, organizationId: 'org-1' } as never);
});

describe('DevicePrivacyForm', () => {
  it('marks an owned device personal', async () => {
    let posted = false;
    server.use(
      deviceHandler(true),
      http.post(/\/me\/privacy\/devices\/live-device$/, () => {
        posted = true;
        return HttpResponse.json({ success: true });
      }),
    );

    renderForm();

    const toggle = await screen.findByRole('checkbox', { name: 'Personal device' });
    fireEvent.click(toggle);

    await waitFor(() => expect(posted).toBe(true));
  });

  it('hides the control from a non-owner', async () => {
    let resolved = false;
    server.use(deviceHandler(false, false, () => { resolved = true; }));

    renderForm();

    await waitFor(() => expect(resolved).toBe(true));
    expect(screen.queryByRole('checkbox', { name: 'Personal device' })).not.toBeInTheDocument();
  });
});
