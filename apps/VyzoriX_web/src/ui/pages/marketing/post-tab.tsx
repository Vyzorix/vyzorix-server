import { ConfirmModal, LoadingPlaceholder, useStyles2 } from '@vyzorix/ui';
import { useState } from 'react';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { useVyzorTranslation } from '@/hooks/i18n';
import {
  useDeleteFacebookPost,
  useFacebookConnection,
  useFacebookPosts,
  type MarketingPost,
} from '@/hooks/marketing/use-marketing';
import { useMarketingLocalSync } from '@/hooks/marketing/use-marketing-local-sync';
import { ConnectPrompt } from './connect-prompt';
import { Composer } from './composer';
import { QueueCard } from './queue-card';
import { marketingStyles } from './styles';

export function PostTab({ onConnect }: { onConnect: () => void }) {
  const styles = useStyles2(marketingStyles);
  const { t } = useVyzorTranslation();
  const connection = useFacebookConnection();
  const posts = useFacebookPosts();
  const [editing, setEditing] = useState<MarketingPost | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<MarketingPost | null>(null);
  const remove = useDeleteFacebookPost();

  useMarketingLocalSync({ connection: connection.data, posts: posts.data?.posts });

  if (connection.isLoading) {
    return (
      <LoadingPlaceholder
        text={t('marketing.postTab.loadingPage', { defaultValue: 'Loading your Page…' })}
      />
    );
  }
  if (!connection.data?.connected) {
    return (
      <ConnectPrompt
        onConnect={onConnect}
        title={t('marketing.postTab.connectTitle', {
          defaultValue: 'Connect a Page to start posting',
        })}
        body={t('marketing.postTab.connectBody', {
          defaultValue:
            'Add your Meta app and Page credentials, then write, schedule and publish posts here.',
        })}
      />
    );
  }

  const items = posts.data?.posts ?? [];

  return (
    <>
      <div className={styles.grid}>
        <div className={styles.composer}>
          <Composer editing={editing} onDone={() => setEditing(null)} />
        </div>
        <div className={styles.queue}>
          <QueueCard
            items={items}
            isLoading={posts.isLoading}
            isError={posts.isError}
            error={posts.error}
            onRetry={() => void posts.refetch()}
            onEdit={setEditing}
            onDelete={setDeleteTarget}
          />
        </div>
      </div>

      <ConfirmModal
        isOpen={deleteTarget !== null}
        title={t('marketing.postTab.deleteTitle', { defaultValue: 'Delete this post?' })}
        destructive
        body={
          <p style={{ margin: 0 }}>
            {deleteTarget?.status === 'posted'
              ? t('marketing.postTab.deletePublished', {
                  defaultValue:
                    'This also deletes the post from Facebook. The action cannot be undone.',
                })
              : t('marketing.postTab.deleteQueued', {
                  defaultValue: 'The post is removed from the queue.',
                })}
          </p>
        }
        confirmText={t('marketing.postTab.deleteConfirm', { defaultValue: 'Delete post' })}
        isConfirming={remove.isPending}
        onConfirm={() => {
          const targetId = deleteTarget?.id;
          if (!targetId) return;
          void (async () => {
            try {
              await remove.mutateAsync({ id: targetId });
              notifySuccess(t('marketing.postTab.deleted', { defaultValue: 'Post deleted' }));
              setDeleteTarget(null);
              if (editing?.id === targetId) setEditing(null);
            } catch (error) {
              notifyError(
                t('marketing.postTab.deleteFailed', {
                  defaultValue: 'Could not delete the post',
                }),
                describeError(error),
              );
            }
          })();
        }}
        onDismiss={() => setDeleteTarget(null)}
      />
    </>
  );
}
