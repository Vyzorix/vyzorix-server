import { cx } from '@emotion/css';
import {
  Button,
  ConfirmModal,
  Icon,
  Input,
  LoadingPlaceholder,
  TextArea,
  useStyles2,
} from '@vyzorix/ui';
import { useState } from 'react';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { PageAvatar } from './page-avatar';
import { PhotoViewer } from './photo-viewer';
import { RichText } from './rich-text';
import { useVyzorTranslation } from '@/hooks/i18n';
import { usePreferencesFormat } from '@/hooks/preferences/use-display-preference';
import {
  useCreateFacebookComment,
  useDeleteFacebookComment,
  useDeleteFacebookFeedPost,
  useFacebookComments,
  useLikeFacebookComment,
  useReactFacebookPost,
  useShareFacebookPost,
  useUnreactFacebookPost,
  useUpdateFacebookFeedPost,
  type MarketingComment,
  type MarketingFeedPost,
} from '@/hooks/marketing/use-marketing';
import { useMarketingCommentsLocalSync } from '@/hooks/marketing/use-marketing-local-sync';
import { marketingStyles } from './styles';

export function PostCard({
  post,
  pageName,
  profilePicture,
}: {
  post: MarketingFeedPost;
  pageName: string;
  profilePicture?: string;
}) {
  const styles = useStyles2(marketingStyles);
  const { t } = useVyzorTranslation();
  const { formatTimestamp } = usePreferencesFormat();
  const react = useReactFacebookPost();
  const unreact = useUnreactFacebookPost();
  const update = useUpdateFacebookFeedPost();
  const remove = useDeleteFacebookFeedPost();
  const [commentsOpen, setCommentsOpen] = useState(false);
  const [editing, setEditing] = useState<string>();
  const [sharing, setSharing] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [expanded, setExpanded] = useState(false);
  const [viewer, setViewer] = useState<number | null>(null);

  const postId = post.id ?? '';
  const liked = Boolean(post.my_reaction);
  const message = post.message ?? '';
  const isLong = message.length > 420 || message.split('\n').length > 8;
  const visibleMessage = !expanded && isLong ? `${message.slice(0, 420).trimEnd()}…` : message;
  const photos = post.photos?.length ? post.photos : post.picture ? [post.picture] : [];

  const run = (action: () => Promise<unknown>, success: string) => {
    void (async () => {
      try {
        await action();
        notifySuccess(success);
      } catch (error) {
        notifyError(
          t('marketing.post.actionFailed', { defaultValue: 'Facebook action failed' }),
          describeError(error),
        );
      }
    })();
  };

  return (
    <article className={styles.postCard}>
      <header className={styles.postHeader}>
        <PageAvatar src={profilePicture} name={pageName} size={40} />
        <div className={styles.postIdentity}>
          <strong className={styles.postAuthor}>{pageName}</strong>
          <span className={styles.postMeta}>
            <span className={styles.timeBadge}>{formatTimestamp(post.created_time)}</span>{' · '}
            <span className={styles.postPublic}>
              {t('marketing.post.public', { defaultValue: 'Public' })}
            </span>
          </span>
        </div>
        {post.permalink_url ? (
          <a
            className={styles.postOpen}
            href={post.permalink_url}
            target="_blank"
            rel="noreferrer"
          >
            {t('marketing.post.open', { defaultValue: 'Open' })}
          </a>
        ) : null}
      </header>

      {editing !== undefined ? (
        <div className={styles.postForm}>
          <TextArea value={editing} rows={4} onChange={(event) => setEditing(event.target.value)} />
          <div className={styles.postFormActions}>
            <Button
              variant="primary"
              size="sm"
              loading={update.isPending}
              disabled={!editing.trim()}
              onClick={() => {
                const message = editing.trim();
                if (!postId || !message) return;
                run(async () => {
                  await update.mutateAsync({ postId, data: { message } });
                  setEditing(undefined);
                }, t('marketing.post.updated', { defaultValue: 'Post updated' }));
              }}
            >
              {t('marketing.post.save', { defaultValue: 'Save' })}
            </Button>
            <Button variant="secondary" size="sm" onClick={() => setEditing(undefined)}>
              {t('marketing.post.cancel', { defaultValue: 'Cancel' })}
            </Button>
          </div>
        </div>
      ) : post.message ? (
        <div className={styles.postBody}>
          <RichText text={visibleMessage} />
          {isLong ? (
            <button
              type="button"
              className={styles.seeMore}
              onClick={() => setExpanded((value) => !value)}
            >
              {expanded ? 'See less' : 'See more'}
            </button>
          ) : null}
        </div>
      ) : null}

      {photos.length > 0 ? (
        <div className={photos.length > 1 ? styles.photoGrid : styles.photoSingle}>
          {photos.map((photo, index) => (
            <button
              key={`${photo}-${index}`}
              type="button"
              className={styles.photoButton}
              onClick={() => setViewer(index)}
              aria-label="Open photo"
            >
              <img className={styles.photo} src={photo} alt="" loading="lazy" />
            </button>
          ))}
        </div>
      ) : null}
      {viewer !== null ? (
        <PhotoViewer
          photos={photos}
          index={viewer}
          onIndex={setViewer}
          onClose={() => setViewer(null)}
        />
      ) : null}

      <div className={styles.postSummary}>
        <span>
          {t('marketing.post.reactions', {
            count: post.likes ?? 0,
            defaultValue: '{{count}} reactions',
          })}
        </span>
        <span>
          {t('marketing.post.meta', {
            comments: post.comments ?? 0,
            shares: post.shares ?? 0,
            defaultValue: '{{comments}} comments · {{shares}} shares',
          })}
        </span>
      </div>

      <div className={styles.postActions}>
        <button
          type="button"
          className={cx(styles.postAction, liked && styles.postActionActive)}
          onClick={() => {
            if (!postId) return;
            if (liked) {
              run(
                () => unreact.mutateAsync({ postId, params: { type: 'LIKE' } }),
                t('marketing.post.unlikedToast', { defaultValue: 'Like removed' }),
              );
            } else {
              run(
                () => react.mutateAsync({ postId, data: { type: 'LIKE' } }),
                t('marketing.post.likedToast', { defaultValue: 'Liked' }),
              );
            }
          }}
        >
          <Icon name="heart" size="sm" />{' '}
          {liked
            ? t('marketing.post.liked', { defaultValue: 'Liked' })
            : t('marketing.post.like', { defaultValue: 'Like' })}
        </button>
        <button
          type="button"
          className={styles.postAction}
          onClick={() => setCommentsOpen((open) => !open)}
        >
          <Icon name="message-circle" size="sm" />{' '}
          {t('marketing.post.comment', { defaultValue: 'Comment' })}
        </button>
        <button
          type="button"
          className={styles.postAction}
          onClick={() => setSharing((open) => !open)}
        >
          <Icon name="share" size="sm" /> {t('marketing.post.share', { defaultValue: 'Share' })}
        </button>
        <button
          type="button"
          className={styles.postAction}
          onClick={() => setEditing(post.message ?? '')}
        >
          <Icon name="pencil" size="sm" /> {t('marketing.post.edit', { defaultValue: 'Edit' })}
        </button>
        <button
          type="button"
          className={cx(styles.postAction, styles.postActionDanger)}
          onClick={() => setDeleting(true)}
        >
          <Icon name="trash" size="sm" /> {t('marketing.post.delete', { defaultValue: 'Delete' })}
        </button>
      </div>

      {sharing ? <ShareForm postId={postId} onDone={() => setSharing(false)} /> : null}

      {commentsOpen ? <CommentsPanel postId={postId} /> : null}

      <ConfirmModal
        isOpen={deleting}
        title={t('marketing.post.deleteTitle', {
          defaultValue: 'Delete this post from Facebook?',
        })}
        destructive
        body={
          <p style={{ margin: 0 }}>
            {t('marketing.post.deleteBody', {
              defaultValue: 'The post is removed from the Page. This cannot be undone.',
            })}
          </p>
        }
        confirmText={t('marketing.post.deleteConfirm', { defaultValue: 'Delete post' })}
        isConfirming={remove.isPending}
        onConfirm={() => {
          if (!postId) return;
          run(async () => {
            await remove.mutateAsync({ postId });
            setDeleting(false);
          }, t('marketing.post.deleted', { defaultValue: 'Post deleted from Facebook' }));
        }}
        onDismiss={() => setDeleting(false)}
      />
    </article>
  );
}

function ShareForm({ postId, onDone }: { postId: string; onDone: () => void }) {
  const styles = useStyles2(marketingStyles);
  const { t } = useVyzorTranslation();
  const share = useShareFacebookPost();
  const [message, setMessage] = useState('');

  return (
    <div className={styles.postForm}>
      <Input
        value={message}
        onChange={(event) => setMessage(event.target.value)}
        placeholder={t('marketing.post.sharePlaceholder', {
          defaultValue: 'Add a message to the share (optional)',
        })}
      />
      <div className={styles.postFormActions}>
        <Button
          variant="primary"
          size="sm"
          loading={share.isPending}
          onClick={() => {
            void (async () => {
              try {
                await share.mutateAsync({ postId, data: { message } });
                notifySuccess(t('marketing.post.shared', { defaultValue: 'Shared to the Page' }));
                onDone();
              } catch (error) {
                notifyError(
                  t('marketing.post.shareFailed', {
                    defaultValue: 'Could not share the post',
                  }),
                  describeError(error),
                );
              }
            })();
          }}
        >
          {t('marketing.post.shareNow', { defaultValue: 'Share now' })}
        </Button>
        <Button variant="secondary" size="sm" onClick={onDone}>
          {t('marketing.post.cancel', { defaultValue: 'Cancel' })}
        </Button>
      </div>
    </div>
  );
}

function CommentsPanel({ postId }: { postId: string }) {
  const styles = useStyles2(marketingStyles);
  const { t } = useVyzorTranslation();
  const { formatTimestamp } = usePreferencesFormat();
  const comments = useFacebookComments(postId);
  const create = useCreateFacebookComment();
  const remove = useDeleteFacebookComment(postId);
  const like = useLikeFacebookComment(postId);
  const [message, setMessage] = useState('');

  useMarketingCommentsLocalSync(postId, comments.data?.comments);

  const items: MarketingComment[] = comments.data?.comments ?? [];

  return (
    <div className={styles.comments}>
      {comments.isLoading ? (
        <LoadingPlaceholder
          text={t('marketing.post.loadingComments', { defaultValue: 'Loading comments…' })}
        />
      ) : null}
      {!comments.isLoading && items.length === 0 ? (
        <p className={styles.muted}>
          {t('marketing.post.noComments', { defaultValue: 'No comments yet.' })}
        </p>
      ) : null}
      {items.map((comment) => (
        <div key={comment.id} className={styles.comment}>
          <PageAvatar name={comment.author || 'Someone'} size={28} />
          <div className={styles.commentBodyWrap}>
            <div className={styles.commentBubble}>
              <strong>{comment.author || 'Someone'}</strong>
              <p>{comment.message}</p>
            </div>
            <div className={styles.commentActions}>
              <span>{formatTimestamp(comment.created_time)}</span>
              <button
                type="button"
                onClick={() => {
                  const commentId = comment.id;
                  if (!commentId) return;
                  void (async () => {
                    try {
                      await like.mutateAsync({ commentId });
                      notifySuccess(
                        t('marketing.post.commentLiked', { defaultValue: 'Comment liked' }),
                      );
                    } catch (error) {
                      notifyError(
                        t('marketing.post.likeCommentFailed', {
                          defaultValue: 'Could not like the comment',
                        }),
                        describeError(error),
                      );
                    }
                  })();
                }}
              >
                {comment.like_count
                  ? t('marketing.post.likeWithCount', {
                      count: comment.like_count,
                      defaultValue: 'Like ({{count}})',
                    })
                  : t('marketing.post.like', { defaultValue: 'Like' })}
              </button>
              <button
                type="button"
                onClick={() => {
                  const commentId = comment.id;
                  if (!commentId) return;
                  void (async () => {
                    try {
                      await remove.mutateAsync({ commentId });
                      notifySuccess(
                        t('marketing.post.commentDeleted', { defaultValue: 'Comment deleted' }),
                      );
                    } catch (error) {
                      notifyError(
                        t('marketing.post.deleteCommentFailed', {
                          defaultValue: 'Could not delete the comment',
                        }),
                        describeError(error),
                      );
                    }
                  })();
                }}
              >
                {t('marketing.post.delete', { defaultValue: 'Delete' })}
              </button>
            </div>
          </div>
        </div>
      ))}
      <div className={styles.commentComposer}>
        <Input
          value={message}
          onChange={(event) => setMessage(event.target.value)}
          placeholder={t('marketing.post.commentPlaceholder', {
            defaultValue: 'Write a comment as the Page',
          })}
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
                notifySuccess(
                  t('marketing.post.commentPosted', { defaultValue: 'Comment posted' }),
                );
              } catch (error) {
                notifyError(
                  t('marketing.post.commentFailed', {
                    defaultValue: 'Could not post the comment',
                  }),
                  describeError(error),
                );
              }
            })();
          }}
        >
          {t('marketing.post.comment', { defaultValue: 'Comment' })}
        </Button>
      </div>
    </div>
  );
}
