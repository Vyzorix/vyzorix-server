import { Icon, LoadingPlaceholder, useStyles2, type IconName } from '@vyzorix/ui';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { TopicArt } from '@/lib/art';
import { useVyzorTranslation } from '@/hooks/i18n';
import {
  useFacebookConnection,
  useFacebookFeed,
  useFacebookOverview,
  type MarketingFeedPost,
} from '@/hooks/marketing/use-marketing';
import { ConnectPrompt } from './connect-prompt';
import { marketingStyles } from './styles';

export function StatsTab({ onConnect }: { onConnect: () => void }) {
  const styles = useStyles2(marketingStyles);
  const { t } = useVyzorTranslation();
  const connection = useFacebookConnection();
  const overview = useFacebookOverview();
  const feed = useFacebookFeed();

  if (!connection.data?.connected) {
    return (
      <ConnectPrompt
        onConnect={onConnect}
        title={t('marketing.stats.connectTitle', { defaultValue: 'Connect a Page to see stats' })}
        body={t('marketing.stats.connectBody', {
          defaultValue:
            'Add your Meta app and Page credentials to see followers, likes and engagement for your Page.',
        })}
      />
    );
  }
  if (overview.isLoading || feed.isLoading) {
    return (
      <LoadingPlaceholder
        text={t('marketing.stats.loading', { defaultValue: 'Loading Page stats…' })}
      />
    );
  }
  if (overview.isError || feed.isError) {
    return (
      <ApiErrorSurface
        title={t('marketing.stats.error', { defaultValue: 'Could not load Page stats' })}
        error={overview.error ?? feed.error}
        onRetry={() => {
          void overview.refetch();
          void feed.refetch();
        }}
      />
    );
  }

  const posts = feed.data?.posts ?? [];
  const totals = posts.reduce<{ likes: number; comments: number; shares: number }>(
    (acc, post) => ({
      likes: acc.likes + (post.likes ?? 0),
      comments: acc.comments + (post.comments ?? 0),
      shares: acc.shares + (post.shares ?? 0),
    }),
    { likes: 0, comments: 0, shares: 0 },
  );
  const engagement = totals.likes + totals.comments + totals.shares;
  const average = posts.length > 0 ? Math.round(engagement / posts.length) : 0;
  const top = [...posts].sort((a, b) => (b.likes ?? 0) - (a.likes ?? 0)).slice(0, 3);

  return (
    <div className={styles.statsTab}>
      <div className={styles.statsGrid}>
        <StatCard
          label={t('marketing.stats.followers', { defaultValue: 'Followers' })}
          value={overview.data?.followers_count}
          icon="users"
        />
        <StatCard
          label={t('marketing.stats.pageLikes', { defaultValue: 'Page likes' })}
          value={overview.data?.likes_count}
          icon="heart"
        />
        <StatCard
          label={t('marketing.stats.posts', { defaultValue: 'Posts' })}
          value={overview.data?.post_count}
          icon="scroll-text"
        />
        <StatCard
          label={t('marketing.stats.avg', { defaultValue: 'Avg. engagement' })}
          value={average}
          icon="trending-up"
        />
      </div>

      <section className={styles.railCard}>
        <h3 className={styles.railHeading}>
          {t('marketing.stats.engagement', { defaultValue: 'Engagement across the feed' })}
        </h3>
        <div className={styles.engagementBars}>
          <EngagementBar
            label={t('marketing.stats.reactions', { defaultValue: 'Reactions' })}
            value={totals.likes}
            total={engagement}
          />
          <EngagementBar
            label={t('marketing.stats.comments', { defaultValue: 'Comments' })}
            value={totals.comments}
            total={engagement}
          />
          <EngagementBar
            label={t('marketing.stats.shares', { defaultValue: 'Shares' })}
            value={totals.shares}
            total={engagement}
          />
        </div>
      </section>

      <section className={styles.railCard}>
        <h3 className={styles.railHeading}>
          {t('marketing.stats.topPosts', { defaultValue: 'Top posts' })}
        </h3>
        {top.length === 0 ? (
          <div className={styles.statsEmpty}>
            <TopicArt topic="telemetry" size={120} />
            <p className={styles.muted}>
              {t('marketing.stats.noPosts', {
                defaultValue: 'No posts yet. Publish one to see engagement here.',
              })}
            </p>
          </div>
        ) : (
          <ul className={styles.topPosts}>
            {top.map((post) => (
              <TopPost key={post.id} post={post} />
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}

function StatCard({ label, value, icon }: { label: string; value?: number; icon: IconName }) {
  const styles = useStyles2(marketingStyles);

  return (
    <div className={styles.statCard}>
      <span className={styles.statIcon} aria-hidden>
        <Icon name={icon} size="md" />
      </span>
      <div>
        <span className={styles.statValue}>{(value ?? 0).toLocaleString()}</span>
        <span className={styles.statLabel}>{label}</span>
      </div>
    </div>
  );
}

function EngagementBar({ label, value, total }: { label: string; value: number; total: number }) {
  const styles = useStyles2(marketingStyles);
  const percent = total > 0 ? Math.round((value / total) * 100) : 0;

  return (
    <div className={styles.engagementBarRow}>
      <span className={styles.engagementBarLabel}>{label}</span>
      <span className={styles.engagementBarTrack}>
        <span className={styles.engagementBarFill} style={{ width: `${percent}%` }} />
      </span>
      <span className={styles.engagementBarValue}>{value.toLocaleString()}</span>
    </div>
  );
}

function TopPost({ post }: { post: MarketingFeedPost }) {
  const styles = useStyles2(marketingStyles);
  const { t } = useVyzorTranslation();
  const label = post.message?.trim() ? post.message.slice(0, 90) : 'Untitled post';

  return (
    <li className={styles.topPost}>
      {post.permalink_url ? (
        <a className={styles.topPostLink} href={post.permalink_url} target="_blank" rel="noreferrer">
          {label}
        </a>
      ) : (
        <span className={styles.topPostLink}>{label}</span>
      )}
      <span className={styles.topPostMeta}>
        {t('marketing.stats.postMeta', {
          likes: post.likes ?? 0,
          comments: post.comments ?? 0,
          defaultValue: '{{likes}} reactions · {{comments}} comments',
        })}
      </span>
    </li>
  );
}
