import type { LocalStoreRepository } from '@/lib/local-store';

export interface MarketingConnectionSnapshot {
  connected?: boolean;
  page_id?: string;
  page_name?: string;
  status?: string;
}

export interface MarketingOverviewSnapshot {
  followers_count?: number;
  likes_count?: number;
  post_count?: number;
}

export interface MarketingPostSnapshot {
  id?: string;
  status?: string;
  scheduled_at?: number;
  facebook_post_id?: string;
}

export interface MarketingFeedSnapshot {
  id?: string;
  created_time?: number;
  likes?: number;
  comments?: number;
  shares?: number;
}

export interface MarketingCommentSnapshot {
  id?: string;
  message?: string;
  author?: string;
  created_time?: number;
  like_count?: number;
}

export interface MarketingSnapshot {
  connection?: MarketingConnectionSnapshot;
  overview?: MarketingOverviewSnapshot;
  posts?: MarketingPostSnapshot[];
  feed?: MarketingFeedSnapshot[];
}

export async function writeMarketingSnapshot(
  store: LocalStoreRepository | null,
  organizationId: string | null,
  snapshot: MarketingSnapshot,
): Promise<void> {
  if (!store || !organizationId) return;

  const now = Date.now();
  const writes: Promise<void>[] = [];

  if (snapshot.connection) {
    writes.push(
      store.upsert('marketing_connection', [
        {
          organization_id: organizationId,
          page_id: snapshot.connection.page_id ?? '',
          page_name: snapshot.connection.page_name ?? '',
          status: snapshot.connection.status ?? '',
          connected: snapshot.connection.connected ? 1 : 0,
          fetched_at: now,
        },
      ]),
    );
  }

  if (snapshot.overview) {
    writes.push(
      store.upsert('marketing_overview', [
        {
          organization_id: organizationId,
          followers_count: snapshot.overview.followers_count ?? 0,
          likes_count: snapshot.overview.likes_count ?? 0,
          post_count: snapshot.overview.post_count ?? 0,
          fetched_at: now,
        },
      ]),
    );
  }

  const posts = (snapshot.posts ?? []).filter((post) => post.id);
  if (posts.length > 0) {
    writes.push(
      store.upsert(
        'marketing_posts',
        posts.map((post) => ({
          id: post.id,
          organization_id: organizationId,
          status: post.status ?? '',
          scheduled_at: post.scheduled_at ?? 0,
          facebook_post_id: post.facebook_post_id ?? '',
          fetched_at: now,
        })),
      ),
    );
  }

  const feed = (snapshot.feed ?? []).filter((post) => post.id);
  if (feed.length > 0) {
    writes.push(
      store.upsert(
        'marketing_feed',
        feed.map((post) => ({
          id: post.id,
          organization_id: organizationId,
          created_time: post.created_time ?? 0,
          likes: post.likes ?? 0,
          comments: post.comments ?? 0,
          shares: post.shares ?? 0,
          fetched_at: now,
        })),
      ),
    );
  }

  await Promise.all(writes);
}

export async function writeMarketingComments(
  store: LocalStoreRepository | null,
  organizationId: string | null,
  postId: string,
  comments: MarketingCommentSnapshot[] | undefined,
): Promise<void> {
  if (!store || !organizationId || !postId) return;

  const rows = (comments ?? []).filter((comment) => comment.id);
  if (rows.length === 0) return;

  const now = Date.now();
  await store.upsert(
    'marketing_comments',
    rows.map((comment) => ({
      id: comment.id,
      organization_id: organizationId,
      post_id: postId,
      created_time: comment.created_time ?? 0,
      like_count: comment.like_count ?? 0,
      fetched_at: now,
    })),
  );
}
