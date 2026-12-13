import { css } from '@emotion/css';
import {
  Button,
  Card,
  ConfirmModal,
  EmptyState,
  Input,
  LoadingPlaceholder,
  TextArea,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useState } from 'react';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import {
  useMarketingCommentsLocalSync,
  useMarketingLocalSync,
} from '@/hooks/marketing/use-marketing-local-sync';
import {
  useCreateFacebookComment,
  useDeleteFacebookComment,
  useDeleteFacebookFeedPost,
  useFacebookComments,
  useFacebookFeed,
  useFacebookOverview,
  useLikeFacebookComment,
  useReactFacebookPost,
  useShareFacebookPost,
  useUpdateFacebookFeedPost,
  type MarketingComment,
} from '@/hooks/marketing/use-marketing';

const REACTIONS = ['LIKE', 'LOVE', 'WOW', 'HAHA', 'SAD', 'ANGRY'] as const;

function when(ms: number): string {
  if (!ms) return '—';

  return new Date(ms).toLocaleString([], {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function PageActivity() {
  const styles = useStyles2(getStyles);
  const overview = useFacebookOverview();
  const feed = useFacebookFeed();
  const react = useReactFacebookPost();
  const share = useShareFacebookPost();
  const update = useUpdateFacebookFeedPost();
  const remove = useDeleteFacebookFeedPost();
  const [commentsFor, setCommentsFor] = useState<string>();
  const [editing, setEditing] = useState<{ id: string; message: string }>();
  const [sharing, setSharing] = useState<{ id: string; message: string }>();
  const [deleting, setDeleting] = useState<string>();
  const [reaction, setReaction] = useState<string>('LIKE');

  useMarketingLocalSync({ overview: overview.data, feed: feed.data?.posts });

  if (overview.isLoading || feed.isLoading) return <LoadingPlaceholder text="Loading the Page…" />;
  if (overview.isError || feed.isError) {
    return (
      <ApiErrorSurface
        title="Could not load the Page"
        error={overview.error ?? feed.error}
        onRetry={() => {
          void overview.refetch();
          void feed.refetch();
        }}
      />
    );
  }

  const stats = overview.data;
  const posts = feed.data?.posts ?? [];

  const run = (action: () => Promise<unknown>, success: string) => {
    void (async () => {
      try {
        await action();
        notifySuccess(success);
      } catch (error) {
        notifyError('Facebook action failed', describeError(error));
      }
    })();
  };

  return (
    <div className={styles.stack}>
      <div className={styles.stats}>
        <Stat label="Followers" value={stats?.followers_count ?? 0} />
        <Stat label="Page likes" value={stats?.likes_count ?? 0} />
        <Stat label="Posts" value={stats?.post_count ?? 0} />
        {stats?.link ? (
          <a className={styles.pageLink} href={stats.link} target="_blank" rel="noreferrer">
            Open the Page on Facebook
          </a>
        ) : null}
      </div>

      <Card heading="Page feed">
        {posts.length === 0 ? (
          <EmptyState message="No posts on the Page yet." icon="globe" />
        ) : (
          <div className={styles.feed}>
            {posts.map((post) => (
              <article key={post.id} className={styles.post}>
                <header className={styles.postHead}>
                  <span className={styles.when}>{when(post.created_time ?? 0)}</span>
                  {post.permalink_url ? (
                    <a className={styles.link} href={post.permalink_url} target="_blank" rel="noreferrer">
                      Open on Facebook
                    </a>
                  ) : null}
                </header>

                {editing && editing.id === post.id ? (
                  <div className={styles.form}>
                    <TextArea
                      value={editing.message}
                      rows={4}
                      onChange={(event) =>
                        setEditing((current) =>
                          current ? { ...current, message: event.target.value } : current,
                        )
                      }
                    />
                    <div className={styles.row}>
                      <Button
                        variant="primary"
                        size="sm"
                        loading={update.isPending}
                        onClick={() => {
                          const id = post.id;
                          const draft = editing;
                          if (!id || !draft) return;
                          run(async () => {
                            await update.mutateAsync({ postId: id, data: { message: draft.message } });
                            setEditing(undefined);
                          }, 'Post updated');
                        }}
                      >
                        Save
                      </Button>
                      <Button variant="secondary" size="sm" onClick={() => setEditing(undefined)}>
                        Cancel
                      </Button>
                    </div>
                  </div>
                ) : (
                  <p className={styles.message}>{post.message || <em>No text</em>}</p>
                )}

                {post.picture ? <img className={styles.picture} src={post.picture} alt="" /> : null}

                <div className={styles.counts}>
                  <span>{post.likes ?? 0} likes</span>
                  <span>{post.comments ?? 0} comments</span>
                  <span>{post.shares ?? 0} shares</span>
                </div>

                <div className={styles.actions}>
                  <select
                    className={styles.select}
                    value={reaction}
                    onChange={(event) => setReaction(event.target.value)}
                    aria-label="Reaction"
                  >
                    {REACTIONS.map((value) => (
                      <option key={value} value={value}>
                        {value}
                      </option>
                    ))}
                  </select>
                  <Button
                    variant="secondary"
                    size="sm"
                    loading={react.isPending}
                    onClick={() => {
                      const id = post.id;
                      if (!id) return;
                      run(() => react.mutateAsync({ postId: id, data: { type: reaction } }), 'Reaction added');
                    }}
                  >
                    React
                  </Button>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => setCommentsFor(commentsFor === post.id ? undefined : post.id)}
                  >
                    Comments
                  </Button>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() =>
                      setSharing(sharing?.id === post.id ? undefined : { id: post.id ?? '', message: '' })
                    }
                  >
                    Share
                  </Button>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => setEditing({ id: post.id ?? '', message: post.message ?? '' })}
                  >
                    Edit
                  </Button>
                  <Button variant="secondary" size="sm" icon="trash" onClick={() => setDeleting(post.id)}>
                    Delete
                  </Button>
                </div>

                {sharing && sharing.id === post.id ? (
                  <div className={styles.form}>
                    <Input
                      value={sharing.message}
                      onChange={(event) =>
                        setSharing((current) =>
                          current ? { ...current, message: event.target.value } : current,
                        )
                      }
                      placeholder="Add a message to the share (optional)"
                    />
                    <div className={styles.row}>
                      <Button
                        variant="primary"
                        size="sm"
                        loading={share.isPending}
                        onClick={() => {
                          const id = post.id;
                          const draft = sharing;
                          if (!id || !draft) return;
                          run(async () => {
                            await share.mutateAsync({ postId: id, data: { message: draft.message } });
                            setSharing(undefined);
                          }, 'Shared to the Page');
                        }}
                      >
                        Share now
                      </Button>
                      <Button variant="secondary" size="sm" onClick={() => setSharing(undefined)}>
                        Cancel
                      </Button>
                    </div>
                  </div>
                ) : null}

                {commentsFor === post.id ? <CommentsPanel postId={post.id ?? ''} /> : null}
              </article>
            ))}
          </div>
        )}
      </Card>

      <ConfirmModal
        isOpen={Boolean(deleting)}
        title="Delete this post from Facebook?"
        destructive
        body={<p style={{ margin: 0 }}>The post is removed from the Page. This cannot be undone.</p>}
        confirmText="Delete post"
        isConfirming={remove.isPending}
        onConfirm={() => {
          const id = deleting;
          if (!id) return;
          run(async () => {
            await remove.mutateAsync({ postId: id });
            setDeleting(undefined);
          }, 'Post deleted from Facebook');
        }}
        onDismiss={() => setDeleting(undefined)}
      />
    </div>
  );
}

function Stat({ label, value }: { label: string; value: number }) {
  const styles = useStyles2(getStyles);

  return (
    <div className={styles.stat}>
      <span className={styles.statValue}>{value.toLocaleString()}</span>
      <span className={styles.statLabel}>{label}</span>
    </div>
  );
}

function CommentsPanel({ postId }: { postId: string }) {
  const styles = useStyles2(getStyles);
  const comments = useFacebookComments(postId);
  const create = useCreateFacebookComment();
  const remove = useDeleteFacebookComment(postId);
  const like = useLikeFacebookComment(postId);
  const [message, setMessage] = useState('');

  useMarketingCommentsLocalSync(postId, comments.data?.comments);

  const items: MarketingComment[] = comments.data?.comments ?? [];

  return (
    <div className={styles.comments}>
      {comments.isLoading ? <LoadingPlaceholder text="Loading comments…" /> : null}
      {items.length === 0 && !comments.isLoading ? (
        <p className={styles.muted}>No comments yet.</p>
      ) : null}
      {items.map((comment) => (
        <div key={comment.id} className={styles.comment}>
          <div className={styles.commentHead}>
            <strong>{comment.author || 'Someone'}</strong>
            <span className={styles.muted}>{when(comment.created_time ?? 0)}</span>
          </div>
          <p className={styles.commentBody}>{comment.message}</p>
          <div className={styles.row}>
            <Button
              variant="secondary"
              size="sm"
              loading={like.isPending}
              onClick={() => {
                const id = comment.id;
                if (!id) return;
                void (async () => {
                  try {
                    await like.mutateAsync({ commentId: id });
                    notifySuccess('Comment liked');
                  } catch (error) {
                    notifyError('Could not like the comment', describeError(error));
                  }
                })();
              }}
            >
              Like {comment.like_count ? `(${comment.like_count})` : ''}
            </Button>
            <Button
              variant="secondary"
              size="sm"
              icon="trash"
              loading={remove.isPending}
              onClick={() => {
                const id = comment.id;
                if (!id) return;
                void (async () => {
                  try {
                    await remove.mutateAsync({ commentId: id });
                    notifySuccess('Comment deleted');
                  } catch (error) {
                    notifyError('Could not delete the comment', describeError(error));
                  }
                })();
              }}
            >
              Delete
            </Button>
          </div>
        </div>
      ))}

      <div className={styles.form}>
        <Input
          value={message}
          onChange={(event) => setMessage(event.target.value)}
          placeholder="Write a comment as the Page"
        />
        <Button
          variant="primary"
          size="sm"
          loading={create.isPending}
          disabled={!message.trim()}
          onClick={() => {
            void (async () => {
              try {
                await create.mutateAsync({ postId, data: { message } });
                setMessage('');
                notifySuccess('Comment posted');
              } catch (error) {
                notifyError('Could not post the comment', describeError(error));
              }
            })();
          }}
        >
          Comment
        </Button>
      </div>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  stats: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(140px, 1fr))',
    gap: theme.spacing(1.5),
    alignItems: 'center',
  }),
  stat: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 2,
    padding: theme.spacing(1.5),
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
  }),
  statValue: css({
    fontSize: theme.typography.xl.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
    fontVariantNumeric: 'tabular-nums',
  }),
  statLabel: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  pageLink: css({
    justifySelf: 'start',
    color: theme.colors.text.link,
    fontSize: theme.typography.sm.fontSize,
    textDecoration: 'underline',
  }),
  feed: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  post: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1),
    padding: theme.spacing(1.5),
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.secondary,
  }),
  postHead: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    fontSize: theme.typography.sm.fontSize,
  }),
  when: css({ color: theme.colors.text.secondary }),
  link: css({ color: theme.colors.text.link, textDecoration: 'underline', fontSize: theme.typography.sm.fontSize }),
  message: css({ margin: 0, whiteSpace: 'pre-wrap', color: theme.colors.text.primary, lineHeight: 1.55 }),
  picture: css({
    maxWidth: '100%',
    maxHeight: 320,
    objectFit: 'contain',
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.weak}`,
    alignSelf: 'flex-start',
  }),
  counts: css({
    display: 'flex',
    gap: theme.spacing(2),
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  actions: css({ display: 'flex', gap: theme.spacing(0.5), flexWrap: 'wrap', alignItems: 'center' }),
  select: css({
    padding: '4px 6px',
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.medium}`,
    background: theme.colors.background.primary,
    color: theme.colors.text.primary,
    fontSize: theme.typography.sm.fontSize,
  }),
  form: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  row: css({ display: 'flex', gap: theme.spacing(0.5), flexWrap: 'wrap' }),
  comments: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1),
    marginTop: theme.spacing(1),
    paddingTop: theme.spacing(1),
    borderTop: `1px solid ${theme.colors.border.weak}`,
  }),
  comment: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 2,
    padding: theme.spacing(1),
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.weak}`,
  }),
  commentHead: css({
    display: 'flex',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
    fontSize: theme.typography.sm.fontSize,
  }),
  commentBody: css({ margin: 0, color: theme.colors.text.primary, fontSize: theme.typography.sm.fontSize }),
  muted: css({ margin: 0, color: theme.colors.text.disabled, fontSize: theme.typography.sm.fontSize }),
});
