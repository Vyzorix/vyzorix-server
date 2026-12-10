import { describe, it, expect } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { LegalDocumentsSection } from '@/ui/pages/admin-sign-in-policy/legal-documents-section';

const { server } = setupIntegrationTest();

const current = {
  kind: 'terms',
  version: '2',
  title: 'Terms of service',
  body_md: 'Version two text',
  effective_at: 1_700_000_000_000,
  updated_at: 1_700_000_000_000,
  published_at: 1_700_000_000_000,
  accepted_accounts: 3,
  total_accounts: 5,
  scheduled: false,
};

function history() {
  return [
    current,
    {
      ...current,
      version: '1',
      body_md: 'Version one text',
      accepted_accounts: 2,
      scheduled: false,
    },
  ];
}

const instanceAdmin = {
  name: 'Acme Devices Ltd',
  contact_email: 'legal@acme.example',
  jurisdiction: 'England and Wales',
  dpa_link: 'https://acme.example/dpa',
  updated_at: 1,
};

function documents() {
  return http.get(/\/instance\/legal$/, () =>
    HttpResponse.json({ documents: [current], history: history(), instance_admin: instanceAdmin }),
  );
}

function renderSection(readOnly = false) {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <LegalDocumentsSection readOnly={readOnly} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

describe('LegalDocumentsSection', () => {
  it('shows the current version and every published version with acceptance counts', async () => {
    server.use(documents());

    renderSection();

    expect(await screen.findByText('Current version 2')).toBeInTheDocument();
    expect(screen.getByText('3 / 5 accepted')).toBeInTheDocument();
    expect(screen.getByText('v1')).toBeInTheDocument();
    expect(screen.getByText('2 / 5 accepted')).toBeInTheDocument();
  });

  it('refuses to reuse a version for new text', async () => {
    server.use(documents());

    renderSection();

    const terms = (await screen.findByRole('heading', { name: 'Terms of service' })).closest('section')!;
    fireEvent.change(within(terms).getByLabelText('HTML document'), {
      target: { value: 'Completely different wording' },
    });

    expect(await within(terms).findByText('Version already published')).toBeInTheDocument();
    expect(within(terms).getByRole('button', { name: 'Publish' })).toBeDisabled();
  });

  it('publishes a new version with an effective date after confirmation', async () => {
    let body: unknown = null;
    server.use(
      documents(),
      http.put(/\/instance\/legal\/terms$/, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json({ ...current, version: '3', body_html: 'Version three text' });
      }),
    );

    renderSection();

    const terms = (await screen.findByRole('heading', { name: 'Terms of service' })).closest('section')!;
    fireEvent.change(within(terms).getByLabelText('Version'), { target: { value: '3' } });
    fireEvent.change(within(terms).getByLabelText('HTML document'), { target: { value: 'Version three text' } });
    fireEvent.click(within(terms).getByRole('button', { name: 'Publish' }));

    const dialog = await screen.findByRole('dialog');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Publish version' }));

    await waitFor(() =>
      expect(body).toMatchObject({ version: '3', body_html: 'Version three text' }),
    );
    expect((body as { effective_at: number }).effective_at).toBeGreaterThan(0);
  });

  it('previews the text exactly as the consent page shows it', async () => {
    server.use(documents());

    renderSection();

    const terms = (await screen.findByRole('heading', { name: 'Terms of service' })).closest('section')!;
    fireEvent.click(within(terms).getByRole('button', { name: 'Preview as users see it' }));

    expect(within(terms).getAllByText('Version two text').length).toBeGreaterThan(0);
  });

  it('does not offer publish controls to a read-only viewer', async () => {
    server.use(documents());

    renderSection(true);

    const terms = (await screen.findByRole('heading', { name: 'Terms of service' })).closest('section')!;
    expect(within(terms).getByRole('button', { name: 'Publish' })).toBeDisabled();
    expect(within(terms).getByLabelText('Version')).toBeDisabled();
  });

  it('inserts a template with the device-access sections after confirmation', async () => {
    server.use(documents());

    renderSection();

    const terms = (await screen.findByRole('heading', { name: 'Terms of service' })).closest('section')!;
    fireEvent.click(within(terms).getByRole('button', { name: 'Insert template' }));

    const dialog = await screen.findByRole('dialog');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Insert template' }));

    const body = within(terms).getByLabelText('HTML document') as HTMLTextAreaElement;
    expect(body.value).toContain('Authorized device access');
    expect(body.value).toContain('&lt;instance admin name&gt;');
  });

  it('saves the instance admin details shown on the public page', async () => {
    let body: unknown = null;
    server.use(
      documents(),
      http.put(/\/instance\/legal-admin$/, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json({ ...instanceAdmin, contact_email: 'privacy@acme.example' });
      }),
    );

    renderSection();

    fireEvent.change(await screen.findByLabelText('Contact email'), {
      target: { value: 'privacy@acme.example' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save instance admin details' }));

    await waitFor(() =>
      expect(body).toMatchObject({
        name: 'Acme Devices Ltd',
        contact_email: 'privacy@acme.example',
        jurisdiction: 'England and Wales',
        dpa_link: 'https://acme.example/dpa',
      }),
    );
  });

  it('rejects an invalid instance admin contact email', async () => {
    server.use(documents());

    renderSection();

    fireEvent.change(await screen.findByLabelText('Contact email'), {
      target: { value: 'not-an-email' },
    });

    expect(await screen.findByText('Enter a valid email address.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save instance admin details' })).toBeDisabled();
  });
});
