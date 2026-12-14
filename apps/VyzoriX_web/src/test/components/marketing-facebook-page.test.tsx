import { beforeEach, describe, expect, it } from 'vitest';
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
  page_name: 'Acme Page',
  page_link: 'https://www.facebook.com/1533984456463972',
  status: 'connected',
  has_app_secret: true,
  has_token: true,
  last_checked_at: Date.now(),
};

function overview(overrides: Record<string, unknown> = {}) {
  return {
    page_id: '1533984456463972',
    name: 'Acme Page',
    link: 'https://www.facebook.com/1533984456463972',
    about: 'We build things',
    followers_count: 42,
    likes_count: 7,
    post_count: 3,
    ...overrides,
  };
}

function feedPost(overrides: Record<string, unknown> = {}) {
  return {
    id: 'fb-1',
    message: 'From Facebook',
    permalink_url: 'https://facebook.com/p/1',
    picture: '',
    created_time: Date.now(),
    shares: 1,
    likes: 5,
    comments: 2,
    my_reaction: 'LIKE',
    ...overrides,
  };
}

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

function stub(
  connection: Record<string, unknown>,
  {
    posts = [] as Record<string, unknown>[],
    feed = [] as Record<string, unknown>[],
    page = overview(),
  } = {},
) {
  server.use(
    http.get('/v1/marketing/facebook', () => HttpResponse.json(connection)),
    http.get('/v1/marketing/facebook/overview', () => HttpResponse.json(page)),
    http.get('/v1/marketing/facebook/feed', () => HttpResponse.json({ posts: feed, next_cursor: '' })),
    http.get('/v1/marketing/facebook/stories', () => HttpResponse.json({ stories: [] })),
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

beforeEach(() => {
  window.history.replaceState({}, '', '/');
});

describe('FacebookMarketingPage', () => {
  it('shows the page tabs and the connect prompt when disconnected', async () => {
    stub(DISCONNECTED);
    renderPage();

    expect(await screen.findByRole('heading', { name: 'Facebook' })).toBeInTheDocument();
    expect(screen.getByText('No Page connected')).toBeInTheDocument();
    expect(screen.getByText('Connect your Facebook Page')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Add credentials' })).toBeInTheDocument();

    for (const label of ['Feed', 'Post', 'Credentials', 'Stats']) {
      expect(screen.getByRole('tab', { name: label })).toBeInTheDocument();
    }
  });

  it('shows the Meta app and Page credential form under Credentials', async () => {
    stub(DISCONNECTED);
    renderPage();

    await userEvent.click(await screen.findByRole('tab', { name: 'Credentials' }));

    expect(await screen.findByText('Meta app & Page credentials')).toBeInTheDocument();
    expect(screen.getByText('App ID')).toBeInTheDocument();
    expect(screen.getByText('Page ID')).toBeInTheDocument();
    expect(screen.getByText(/App secret/)).toBeInTheDocument();
    expect(screen.getByText(/Page access token/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Connect and verify' })).toBeInTheDocument();
  });

  it('renders the Facebook Pages feed layout when connected', async () => {
    stub(CONNECTED, { feed: [feedPost()] });
    renderPage();

    expect(await screen.findByText('From Facebook')).toBeInTheDocument();
    expect(screen.getByText('Acme Page', { selector: 'h2' })).toBeInTheDocument();
    expect(screen.getAllByText('42').length).toBeGreaterThan(0);
    expect(screen.getByText('5 reactions')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Liked/ })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Comment/ })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Share/ })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Publish now' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'View stats' })).toBeInTheDocument();
  });

  it('shows the composer and queue under Post', async () => {
    stub(CONNECTED, { posts: [post()] });
    renderPage();

    await userEvent.click(await screen.findByRole('tab', { name: 'Post' }));

    expect(await screen.findByText('New post')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Attach image' })).toBeInTheDocument();
    expect(screen.getByText('Hello from the queue')).toBeInTheDocument();
    expect(screen.getByText('scheduled')).toBeInTheDocument();
  });

  it('edits a published post from the queue', async () => {
    stub(CONNECTED, {
      posts: [
        post({
          status: 'posted',
          facebook_post_id: 'fb-1',
          permalink_url: 'https://facebook.com/p/1',
          posted_at: Date.now(),
        }),
      ],
    });
    renderPage();

    await userEvent.click(await screen.findByRole('tab', { name: 'Post' }));
    await userEvent.click(await screen.findByRole('button', { name: 'Edit' }));

    expect(await screen.findByText('Edit published post')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save changes' })).toBeInTheDocument();
  });

  it('shows Page stats under Stats', async () => {
    stub(CONNECTED, { feed: [feedPost()] });
    renderPage();

    await userEvent.click(await screen.findByRole('tab', { name: 'Stats' }));

    expect(await screen.findByText('Avg. engagement')).toBeInTheDocument();
    expect(screen.getByText('Engagement across the feed')).toBeInTheDocument();
    expect(screen.getByText('Top posts')).toBeInTheDocument();
  });
});
