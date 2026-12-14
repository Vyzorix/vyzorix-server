import { Button, Card, EmptyState, LoadingPlaceholder, useStyles2 } from '@vyzorix/ui';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { DOCS_MARKETING_FACEBOOK } from '@/lib/docs';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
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

export function QueueCard({ items, isLoading, isError, error, onRetry, onEdit, onDelete }: QueueCardProps) {
  const styles = useStyles2(marketingStyles);

  return (
                <Card heading="Queue">
                  {isLoading ? <LoadingPlaceholder text="Loading posts…" /> : null}
                  {isError ? (
                    <ApiErrorSurface
                      title="Could not load posts"
                      error={error}
                      onRetry={() => void onRetry()}
                    />
                  ) : null}
                  {!isLoading && !isError && items.length === 0 ? (
                    <>
                      <EmptyState message="No posts yet. Write one on the left." icon="globe" />
                      <p className={styles.emptyHint}>
                        Scheduled posts publish automatically. New to this?{' '}
                        <a className={styles.link} href={DOCS_MARKETING_FACEBOOK} target="_blank" rel="noreferrer">
                          Read the publishing guide
                        </a>
                        .
                      </p>
                    </>
                  ) : null}
                  {items.length > 0 ? (
                    <div className={styles.tableWrap}>
                      <table className={styles.table}>
                        <thead>
                          <tr>
                            <th>When</th>
                            <th>Post</th>
                            <th>Status</th>
                            <th aria-label="Actions" />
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
                                  <span className={styles.mediaBadge}>Image</span>
                                ) : null}
                                {post.error ? <span className={styles.error}>{post.error}</span> : null}
                              </td>
                              <td>
                                <span className={styles.chip} data-status={post.status}>
                                  {post.status}
                                </span>
                                {(post.attempts ?? 0) > 0 && post.status !== 'posted' ? (
                                  <span className={styles.attempts}>{post.attempts} tries</span>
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
                                    Open
                                  </a>
                                ) : null}
                                {post.status === 'draft' ||
                                post.status === 'scheduled' ||
                                post.status === 'failed' ||
                                post.status === 'posted' ? (
                                  <Button variant="secondary" size="sm" onClick={() => onEdit(post)}>
                                    Edit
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
                                    Delete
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
  const publish = usePublishFacebookPostNow();

  const postId = post.id;
  if (post.status === 'posted' || post.status === 'posting' || post.status === 'deleted' || !postId) return null;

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
            notifySuccess('Published to Facebook');
          } catch (error) {
            notifyError('Could not publish', describeError(error));
          }
        })();
      }}
    >
      Post now
    </Button>
  );
}
