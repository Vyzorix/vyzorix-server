import { Button, useStyles2 } from '@vyzorix/ui';
import { PageAvatar } from './page-avatar';
import { useVyzorTranslation } from '@/hooks/i18n';
import type { MarketingConnection, MarketingOverview } from '@/hooks/marketing/use-marketing';
import { marketingStyles } from './styles';

function formatCount(value?: number): string {
  return (value ?? 0).toLocaleString();
}

export function PageCover({
  connection,
  overview,
  onConnect,
}: {
  connection?: MarketingConnection;
  overview?: MarketingOverview;
  onConnect: () => void;
}) {
  const styles = useStyles2(marketingStyles);
  const { t } = useVyzorTranslation();
  const connected = Boolean(connection?.connected);
  const name =
    overview?.name ||
    connection?.page_name ||
    t('marketing.cover.yourPage', { defaultValue: 'Your Page' });
  const about =
    overview?.about ||
    (connected
      ? t('marketing.cover.facebookPage', { defaultValue: 'Facebook Page' })
      : t('marketing.cover.noneHint', {
          defaultValue: 'Add your Meta app and Page credentials to start managing a Page.',
        }));
  const link = overview?.link || connection?.page_link;

  return (
    <section
      className={styles.cover}
      aria-label={t('marketing.cover.label', { defaultValue: 'Page overview' })}
    >
      <div
        className={styles.coverBanner}
        style={
          overview?.cover_picture_url
            ? {
                backgroundImage: `url(${overview.cover_picture_url})`,
                backgroundSize: 'cover',
                backgroundPosition: 'center',
              }
            : undefined
        }
        aria-hidden
      />
      <div className={styles.coverBody}>
        <div className={styles.coverAvatar} aria-hidden>
          <PageAvatar
            src={overview?.profile_picture_url}
            name={connected ? name : 'Page'}
            size={104}
          />
        </div>
        <div className={styles.coverIdentity}>
          <h2 className={styles.coverName}>
            {connected ? name : t('marketing.cover.none', { defaultValue: 'No Page connected' })}
          </h2>
          <p className={styles.coverAbout}>{about}</p>
          {connected ? (
            <div className={styles.coverStats}>
              <span className={styles.coverStat}>
                <strong>{formatCount(overview?.followers_count)}</strong>{' '}
                {t('marketing.cover.followers', { defaultValue: 'followers' })}
              </span>
              <span className={styles.coverStat}>
                <strong>{formatCount(overview?.likes_count)}</strong>{' '}
                {t('marketing.cover.likes', { defaultValue: 'likes' })}
              </span>
              <span className={styles.coverStat}>
                <strong>{formatCount(overview?.post_count)}</strong>{' '}
                {t('marketing.cover.posts', { defaultValue: 'posts' })}
              </span>
            </div>
          ) : null}
        </div>
        <div className={styles.coverActions}>
          {connected && link ? (
            <a className={styles.coverLink} href={link} target="_blank" rel="noreferrer">
              {t('marketing.cover.open', { defaultValue: 'Open on Facebook' })}
            </a>
          ) : null}
          {!connected ? (
            <Button variant="primary" size="sm" icon="key" onClick={onConnect}>
              {t('marketing.cover.connect', { defaultValue: 'Connect Page' })}
            </Button>
          ) : null}
        </div>
      </div>
    </section>
  );
}
