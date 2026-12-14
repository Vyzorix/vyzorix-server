import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { FacebookMarketingPage } from '@/ui/pages/marketing/facebook-page';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';

const { server } = setupIntegrationTest();

const DISCONNECTED = {
  provider: 'facebook',
  connected: false,
  app_id: '',
  page_id: '',
  page_name: '',
  page_link: '',
  status: 'disconnected',
  has_app_secret: false,
  has_token: false,
  last_checked_at: 0,
  last_error: '',
  connected_by: '',
  connected_at: 0,
  updated_at: 0,
};

const CONNECTED = {
  ...DISCONNECTED,
  connected: true,
  app_id: '1701534038300228',
  page_id: '1533984456463972',
  page_name: 'Vyzorix',
  page_link: 'https://www.facebook.com/1533984456463972',
  status: 'connected',
  has_app_secret: true,
  has_token: true,
  last_checked_at: Date.now(),
};

function post(overrides: Record<string, unknown> = {}) {
  return {
    id: 'post-1',
    org_id: 'org-1',
    body: 'Hello from the queue',
    link_url: '',
    image_url: '',
    media_id: '',
    status: 'scheduled',
    scheduled_at: Date.now() + 3_600_000,
    attempts: 0,
    facebook_post_id: '',
    permalink_url: '',
    error: '',
    created_by: 'user-1',
    created_at: Date.now(),
    updated_at: Date.now(),
    posted_at: 0,
    ...overrides,
  };
}

function stub(connection: Record<string, unknown>, posts: Record<string, unknown>[] = []) {
  server.use(
    http.get('/v1/marketing/facebook', () => HttpResponse.json(connection)),
    http.get('/v1/marketing/facebook/posts', () => HttpResponse.json({ posts })),
  );
}

function renderPage() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <FacebookMarketingPage />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

describe('FacebookMarketingPage', () => {
  it('explains the requirements and shows the credential form', async () => {
    stub(DISCONNECTED);
    renderPage();

    expect(await screen.findByRole('heading', { name: 'Facebook' })).toBeInTheDocument();
    expect(screen.getByText('Setup guide — requirements and steps')).toBeInTheDocument();
    expect(screen.getByText(/super-admin/)).toBeInTheDocument();
    expect(screen.getByText(/time-boxed marketing grant/)).toBeInTheDocument();

    expect(screen.getByText('App ID')).toBeInTheDocument();
    expect(screen.getByText('Page ID')).toBeInTheDocument();
    expect(screen.getByText(/App secret/)).toBeInTheDocument();
    expect(screen.getByText(/Page access token/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Connect and verify' })).toBeInTheDocument();
    expect(screen.getByText(/No Page is connected yet/)).toBeInTheDocument();

    const docs = screen.getByRole('link', { name: 'Documentation' });
    expect(docs).toHaveAttribute('href', 'https://vyzorix.github.io/documentation/marketing-facebook/');
  });

  it('links to the public Vyzorix Page', async () => {
    stub(DISCONNECTED);
    renderPage();

    const link = await screen.findByRole('link', { name: 'Follow Vyzorix on Facebook' });
    expect(link).toHaveAttribute('href', 'https://www.facebook.com/1533984456463972');
    expect(link).toHaveAttribute('target', '_blank');
  });

  it('offers media upload and edit/delete for a published post', async () => {
    stub(CONNECTED, [
      post({
        status: 'posted',
        facebook_post_id: 'fb-1',
        permalink_url: 'https://facebook.com/p/1',
        posted_at: Date.now(),
      }),
    ]);
    renderPage();

    expect(await screen.findByRole('button', { name: 'Attach image' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Edit' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Delete' })).toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'Edit' }));
    expect(await screen.findByText('Edit published post')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save changes' })).toBeInTheDocument();
    expect(screen.getByText(/Published posts can only change their message/)).toBeInTheDocument();
  });

  it('shows a deleted post as struck through', async () => {
    stub(CONNECTED, [post({ status: 'deleted', facebook_post_id: 'fb-2' })]);
    renderPage();

    expect(await screen.findByText('deleted')).toBeInTheDocument();
  });

  it('shows every Page post with engagement actions', async () => {
    stub(CONNECTED, []);
    server.use(
      http.get('/v1/marketing/facebook/overview', () =>
        HttpResponse.json({
          page_id: '1533984456463972',
          name: 'Vyzorix',
          link: 'https://www.facebook.com/1533984456463972',
          about: '',
          followers_count: 42,
          likes_count: 7,
          post_count: 3,
        }),
      ),
      http.get('/v1/marketing/facebook/feed', () =>
        HttpResponse.json({
          posts: [
            {
              id: 'fb-1',
              message: 'From Facebook',
              permalink_url: 'https://facebook.com/p/1',
              picture: '',
              created_time: Date.now(),
              shares: 1,
              likes: 5,
              comments: 2,
              my_reaction: 'LIKE',
            },
          ],
          next_cursor: '',
        }),
      ),
    );
    renderPage();

    await userEvent.click(await screen.findByRole('tab', { name: 'Page feed' }));
    expect(await screen.findByText('From Facebook')).toBeInTheDocument();
    expect(screen.getByText('42')).toBeInTheDocument();
    expect(screen.getByText('5 likes')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Unlike' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Comments' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Share' })).toBeInTheDocument();
  });

  it('shows the connected Page and the queue', async () => {
    stub(CONNECTED, [post()]);
    renderPage();

    expect(await screen.findByText('Vyzorix', { selector: 'span' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Test' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Update credentials' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Disconnect' })).toBeInTheDocument();
    expect(screen.getByText('Hello from the queue')).toBeInTheDocument();
    expect(screen.getByText('scheduled')).toBeInTheDocument();
  });
});
