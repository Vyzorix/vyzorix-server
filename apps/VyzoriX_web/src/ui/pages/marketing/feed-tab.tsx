import { Button, LoadingPlaceholder, TextArea, useStyles2 } from '@vyzorix/ui';
import { useState } from 'react';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { ArtSurface } from '@/ui/components/shared/surface-state';
import { PageAvatar } from './page-avatar';
import { StoriesRail } from './stories-rail';
import { useVyzorTranslation } from '@/hooks/i18n';
import {
  useCreateFacebookPost,
  useFacebookConnection,
  useFacebookFeed,
  useFacebookOverview,
  usePublishFacebookPostNow,
  type MarketingConnection,
  type MarketingFeedPost,
  type MarketingOverview,
} from '@/hooks/marketing/use-marketing';
import { useMarketingLocalSync } from '@/hooks/marketing/use-marketing-local-sync';
import { ConnectPrompt } from './connect-prompt';
import { MarketingHint } from './marketing-hint';
import { PostCard } from './post-card';
import { marketingStyles } from './styles';

export function FeedTab({
  onConnect,
  onCompose,
  onStats,
}: {
  onConnect: () => void;
  onCompose: () => void;
  onStats: () => void;
}) {
  const styles = useStyles2(marketingStyles);
  const { t } = useVyzorTranslation();
  const connection = useFacebookConnection();
  const overview = useFacebookOverview();
  const feed = useFacebookFeed();

  useMarketingLocalSync({
    connection: connection.data,
    overview: overview.data,
    feed: feed.data?.posts,
  });

  if (connection.isLoading) {
    return (
      <LoadingPlaceholder
        text={t('marketing.feed.loadingPage', { defaultValue: 'Loading your Page…' })}
      />
    );
  }
  if (!connection.data?.connected) return <ConnectPrompt onConnect={onConnect} />;
  if (overview.isLoading || feed.isLoading) {
    return (
      <LoadingPlaceholder
        text={t('marketing.feed.loading', { defaultValue: 'Loading the Page feed…' })}
      />
    );
  }
  if (overview.isError || feed.isError) {
    return (
      <ApiErrorSurface
        title={t('marketing.feed.error', { defaultValue: 'Could not load the Page' })}
        error={overview.error ?? feed.error}
        onRetry={() => {
          void overview.refetch();
          void feed.refetch();
        }}
      />
    );
  }

  const pageName =
    overview.data?.name ||
    connection.data?.page_name ||
    t('marketing.cover.yourPage', { defaultValue: 'Your Page' });
  const posts = feed.data?.posts ?? [];

  return (
    <div className={styles.feedLayout}>
      <aside className={styles.leftRail}>
        <PageInfoCard overview={overview.data} connection={connection.data} />
      </aside>

      <div className={styles.feedColumn}>
        <StoriesRail profilePicture={overview.data?.profile_picture_url} pageName={pageName} />
        <FeedComposer onCompose={onCompose} profilePicture={overview.data?.profile_picture_url} pageName={pageName} />
        {posts.length === 0 ? (
          <ArtSurface
            topic="scheduler"
            title={t('marketing.feed.emptyTitle', { defaultValue: 'Nothing on the feed yet' })}
            detail={t('marketing.feed.emptyBody', {
              defaultValue: 'Publish your first post above, or schedule one from the Post tab.',
            })}
            actions={
              <Button variant="secondary" icon="pencil" onClick={onCompose}>
                {t('marketing.feed.schedule', { defaultValue: 'Schedule a post' })}
              </Button>
            }
          >
            <MarketingHint onOpenCredentials={onConnect} />
          </ArtSurface>
        ) : (
          <div className={styles.feedList}>
            {posts.map((post) => (
              <PostCard key={post.id} post={post} pageName={pageName} profilePicture={overview.data?.profile_picture_url} />
            ))}
          </div>
        )}
      </div>

      <aside className={styles.rightRail}>
        <InsightsCard overview={overview.data} posts={posts} onStats={onStats} />
        <MarketingHint onOpenCredentials={onConnect} onCompose={onCompose} />
      </aside>
    </div>
  );
}

function FeedComposer({ onCompose, profilePicture, pageName }: { onCompose: () => void; profilePicture?: string; pageName: string }) {
  const styles = useStyles2(marketingStyles);
  const { t } = useVyzorTranslation();
  const create = useCreateFacebookPost();
  const publish = usePublishFacebookPostNow();
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);

  const submit = () => {
    const body = message.trim();
    if (!body) return;
    void (async () => {
      setBusy(true);
      try {
        const post = await create.mutateAsync({ data: { body } });
        if (!post.id) throw new Error('the post was not created');
        await publish.mutateAsync({ id: post.id });
        setMessage('');
        notifySuccess(t('marketing.feed.published', { defaultValue: 'Published to your Page' }));
      } catch (error) {
        notifyError(
          t('marketing.feed.publishFailed', { defaultValue: 'Could not publish the post' }),
          describeError(error),
        );
      } finally {
        setBusy(false);
      }
    })();
  };

  return (
    <section className={styles.feedComposer}>
      <div className={styles.feedComposerTop}>
        <PageAvatar src={profilePicture} name={pageName} size={40} />
        <TextArea
          value={message}
          onChange={(event) => setMessage(event.target.value)}
          placeholder={t('marketing.feed.placeholder', {
            defaultValue: 'Write something to your Page…',
          })}
          rows={2}
        />
      </div>
      <div className={styles.feedComposerActions}>
        <Button variant="secondary" size="sm" icon="image" onClick={onCompose}>
          {t('marketing.feed.photo', { defaultValue: 'Photo or schedule' })}
        </Button>
        <Button
          variant="primary"
          size="sm"
          icon="send"
          loading={busy}
          disabled={!message.trim()}
          onClick={submit}
        >
          {t('marketing.feed.publish', { defaultValue: 'Publish now' })}
        </Button>
      </div>
    </section>
  );
}

function PageInfoCard({
  overview,
  connection,
}: {
  overview?: MarketingOverview;
  connection?: MarketingConnection;
}) {
  const styles = useStyles2(marketingStyles);
  const { t } = useVyzorTranslation();

  return (
    <section className={styles.railCard}>
      <h3 className={styles.railHeading}>{t('marketing.rail.page', { defaultValue: 'Page' })}</h3>
      <div className={styles.railIdentity}>
        <PageAvatar src={overview?.profile_picture_url} name={overview?.name || connection?.page_name || 'Page'} size={44} />
        <div className={styles.railIdentityText}>
          <strong>
            {overview?.name ||
              connection?.page_name ||
              t('marketing.cover.yourPage', { defaultValue: 'Your Page' })}
          </strong>
          <span>
            {overview?.about ||
              t('marketing.cover.facebookPage', { defaultValue: 'Facebook Page' })}
          </span>
        </div>
      </div>
      <div className={styles.railStats}>
        <RailStat
          value={overview?.followers_count}
          label={t('marketing.rail.followers', { defaultValue: 'Followers' })}
        />
        <RailStat
          value={overview?.likes_count}
          label={t('marketing.rail.likes', { defaultValue: 'Likes' })}
        />
        <RailStat
          value={overview?.post_count}
          label={t('marketing.rail.posts', { defaultValue: 'Posts' })}
        />
      </div>
      {overview?.link ? (
        <a className={styles.railLink} href={overview.link} target="_blank" rel="noreferrer">
          {t('marketing.cover.open', { defaultValue: 'Open on Facebook' })}
        </a>
      ) : null}
    </section>
  );
}

function InsightsCard({
  overview,
  posts,
  onStats,
}: {
  overview?: MarketingOverview;
  posts: MarketingFeedPost[];
  onStats: () => void;
}) {
  const styles = useStyles2(marketingStyles);
  const { t } = useVyzorTranslation();
  const totals = posts.reduce<{ likes: number; comments: number; shares: number }>(
    (acc, post) => ({
      likes: acc.likes + (post.likes ?? 0),
      comments: acc.comments + (post.comments ?? 0),
      shares: acc.shares + (post.shares ?? 0),
    }),
    { likes: 0, comments: 0, shares: 0 },
  );

  return (
    <section className={styles.railCard}>
      <h3 className={styles.railHeading}>
        {t('marketing.rail.insights', { defaultValue: 'Page insights' })}
      </h3>
      <div className={styles.railStats}>
        <RailStat
          value={overview?.followers_count}
          label={t('marketing.rail.followers', { defaultValue: 'Followers' })}
        />
        <RailStat
          value={overview?.likes_count}
          label={t('marketing.rail.likes', { defaultValue: 'Likes' })}
        />
      </div>
      <div className={styles.engagementList}>
        <span>
          <strong>{totals.likes}</strong>{' '}
          {t('marketing.rail.reactions', { defaultValue: 'reactions' })}
        </span>
        <span>
          <strong>{totals.comments}</strong>{' '}
          {t('marketing.rail.comments', { defaultValue: 'comments' })}
        </span>
        <span>
          <strong>{totals.shares}</strong>{' '}
          {t('marketing.rail.shares', { defaultValue: 'shares' })}
        </span>
      </div>
      <Button variant="secondary" size="sm" icon="trending-up" onClick={onStats}>
        {t('marketing.rail.viewStats', { defaultValue: 'View stats' })}
      </Button>
    </section>
  );
}

function RailStat({ value, label }: { value?: number; label: string }) {
  const styles = useStyles2(marketingStyles);

  return (
    <div className={styles.railStat}>
      <strong>{(value ?? 0).toLocaleString()}</strong>
      <span>{label}</span>
    </div>
  );
}
