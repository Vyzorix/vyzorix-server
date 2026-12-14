import { Button, Card, LoadingPlaceholder, useStyles2 } from '@vyzorix/ui';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { ArtSurface } from '@/ui/components/shared/surface-state';
import { DOCS_MARKETING_FACEBOOK } from '@/lib/docs';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { useVyzorTranslation } from '@/hooks/i18n';
import { usePublishFacebookPostNow, type MarketingPost } from '@/hooks/marketing/use-marketing';
import { formatWhen } from './format';
import { marketingStyles } from './styles';

interface QueueCardProps {
  items: MarketingPost[];
  isLoading: boolean;
  isError: boolean;
  error: unknown;
  onRetry: () => void;
  onEdit: (post: MarketingPost) => void;
  onDelete: (post: MarketingPost) => void;
}

export function QueueCard({
  items,
  isLoading,
  isError,
  error,
  onRetry,
  onEdit,
  onDelete,
}: QueueCardProps) {
  const styles = useStyles2(marketingStyles);
  const { t } = useVyzorTranslation();

  return (
    <Card heading={t('marketing.queue.heading', { defaultValue: 'Queue' })}>
      {isLoading ? (
        <LoadingPlaceholder
          text={t('marketing.queue.loading', { defaultValue: 'Loading posts…' })}
        />
      ) : null}
      {isError ? (
        <ApiErrorSurface
          title={t('marketing.queue.error', { defaultValue: 'Could not load posts' })}
          error={error}
          onRetry={() => void onRetry()}
        />
      ) : null}
      {!isLoading && !isError && items.length === 0 ? (
        <ArtSurface
          topic="scheduler"
          title={t('marketing.queue.emptyTitle', { defaultValue: 'No posts yet' })}
          detail={
            <>
              {t('marketing.queue.emptyBody', {
                defaultValue: 'Scheduled posts publish automatically. New to this?',
              })}{' '}
              <a
                className={styles.link}
                href={DOCS_MARKETING_FACEBOOK}
                target="_blank"
                rel="noreferrer"
              >
                {t('marketing.queue.guide', { defaultValue: 'Read the publishing guide' })}
              </a>
              .
            </>
          }
        />
      ) : null}
      {items.length > 0 ? (
        <div className={styles.tableWrap}>
          <table className={styles.table}>
            <thead>
              <tr>
                <th>{t('marketing.queue.when', { defaultValue: 'When' })}</th>
                <th>{t('marketing.queue.post', { defaultValue: 'Post' })}</th>
                <th>{t('marketing.queue.status', { defaultValue: 'Status' })}</th>
                <th aria-label={t('marketing.queue.actions', { defaultValue: 'Actions' })} />
              </tr>
            </thead>
            <tbody>
              {items.map((post) => (
                <tr key={post.id}>
                  <td className={styles.when}>
                    {post.posted_at
                      ? formatWhen(post.posted_at)
                      : post.scheduled_at
                        ? formatWhen(post.scheduled_at)
                        : formatWhen(post.created_at)}
                  </td>
                  <td>
                    <span className={styles.body} title={post.body}>
                      {post.body}
                    </span>
                    {post.media_id || post.image_url ? (
                      <span className={styles.mediaBadge}>
                        {t('marketing.queue.image', { defaultValue: 'Image' })}
                      </span>
                    ) : null}
                    {post.error ? <span className={styles.error}>{post.error}</span> : null}
                  </td>
                  <td>
                    <span className={styles.chip} data-status={post.status}>
                      {post.status}
                    </span>
                    {(post.attempts ?? 0) > 0 && post.status !== 'posted' ? (
                      <span className={styles.attempts}>
                        {t('marketing.queue.tries', {
                          count: post.attempts,
                          defaultValue: '{{count}} tries',
                        })}
                      </span>
                    ) : null}
                  </td>
                  <td className={styles.actions}>
                    {post.status === 'posted' && post.permalink_url ? (
                      <a
                        className={styles.link}
                        href={post.permalink_url}
                        target="_blank"
                        rel="noreferrer"
                      >
                        {t('marketing.queue.open', { defaultValue: 'Open' })}
                      </a>
                    ) : null}
                    {post.status === 'draft' ||
                    post.status === 'scheduled' ||
                    post.status === 'failed' ||
                    post.status === 'posted' ? (
                      <Button variant="secondary" size="sm" onClick={() => onEdit(post)}>
                        {t('marketing.queue.edit', { defaultValue: 'Edit' })}
                      </Button>
                    ) : null}
                    <PostNowButton post={post} />
                    {post.status !== 'posting' && post.status !== 'deleted' ? (
                      <Button
                        variant="secondary"
                        size="sm"
                        icon="trash"
                        onClick={() => onDelete(post)}
                      >
                        {t('marketing.queue.delete', { defaultValue: 'Delete' })}
                      </Button>
                    ) : null}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}
    </Card>
  );
}

function PostNowButton({ post }: { post: MarketingPost }) {
  const { t } = useVyzorTranslation();
  const publish = usePublishFacebookPostNow();

  const postId = post.id;
  if (post.status === 'posted' || post.status === 'posting' || post.status === 'deleted' || !postId) {
    return null;
  }

  return (
    <Button
      variant="secondary"
      size="sm"
      icon="play"
      loading={publish.isPending}
      onClick={() => {
        void (async () => {
          try {
            await publish.mutateAsync({ id: postId });
            notifySuccess(t('marketing.queue.published', { defaultValue: 'Published to Facebook' }));
          } catch (error) {
            notifyError(
              t('marketing.queue.publishFailed', { defaultValue: 'Could not publish' }),
              describeError(error),
            );
          }
        })();
      }}
    >
      {t('marketing.queue.postNow', { defaultValue: 'Post now' })}
    </Button>
  );
}
