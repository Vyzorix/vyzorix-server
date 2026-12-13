import { cx } from '@emotion/css';
import {
  Button,
  ConfirmModal,
  LoadingPlaceholder,
  useStyles2,
} from '@vyzorix/ui';
import { useState } from 'react';
import { describeError } from '@/lib/error';
import { DOCS_MARKETING_FACEBOOK } from '@/lib/docs';
import { VYZORIX_FACEBOOK_LABEL, VYZORIX_FACEBOOK_URL } from '@/lib/social';
import { FacebookGlyph } from '@/ui/components/shared/facebook-glyph';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { Page } from '@/ui/components/layout';
import { PageActivity } from './page-activity';
import { ConnectionCard } from './connection-card';
import { Composer } from './composer';
import { QueueCard } from './queue-card';
import { marketingStyles } from './styles';
import { useMarketingLocalSync } from '@/hooks/marketing/use-marketing-local-sync';
import {
  useDeleteFacebookPost,
  useFacebookConnection,
  useFacebookPosts,
  type MarketingPost,
} from '@/hooks/marketing/use-marketing';

export function FacebookMarketingPage() {
  const styles = useStyles2(marketingStyles);
  const connection = useFacebookConnection();
  const posts = useFacebookPosts();
  const [editing, setEditing] = useState<MarketingPost | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<MarketingPost | null>(null);
  const [tab, setTab] = useState<'compose' | 'page'>('compose');
  const remove = useDeleteFacebookPost();

  useMarketingLocalSync({ connection: connection.data, posts: posts.data?.posts });

  const items = posts.data?.posts ?? [];

  if (connection.isLoading) return <LoadingPlaceholder text="Loading the Facebook connection…" />;
  if (connection.isError) {
    return (
      <ApiErrorSurface
        title="Could not load the Facebook connection"
        error={connection.error}
        onRetry={() => void connection.refetch()}
      />
    );
  }

  return (
    <Page
      title="Facebook"
      subTitle="Publish to the Vyzorix Page from this organisation"
      actions={
        <>
          <a
            className={styles.docsButton}
            href={DOCS_MARKETING_FACEBOOK}
            target="_blank"
            rel="noreferrer"
          >
            Documentation
          </a>
          <Button
            variant="secondary"
            size="sm"
            icon="refresh-cw"
            onClick={() => {
              void connection.refetch();
              void posts.refetch();
            }}
          >
            Refresh
          </Button>
        </>
      }
    >
      <div className={styles.stack}>
        <a
          className={styles.followBanner}
          href={VYZORIX_FACEBOOK_URL}
          target="_blank"
          rel="noreferrer"
          aria-label={VYZORIX_FACEBOOK_LABEL}
        >
          <span className={styles.followIcon}>
            <FacebookGlyph size={20} />
          </span>
          <span className={styles.followText}>
            <strong>Vyzorix</strong> on Facebook
            <span className={styles.followSub}>Follow Vyzorix on Facebook</span>
          </span>
          <span className={styles.followCta}>Open Page</span>
        </a>

        <ConnectionCard connection={connection.data} />

        <details className={styles.guide}>
          <summary className={styles.guideSummary}>Setup guide — requirements and steps</summary>
          <div className={styles.guideBody}>
            <p className={styles.guideLead}>
              Full public guide:{' '}
              <a className={styles.link} href={DOCS_MARKETING_FACEBOOK} target="_blank" rel="noreferrer">
                Publishing to a Facebook Page
              </a>
              .
            </p>
            <p className={styles.guideLead}>
              Connecting a Page is a <strong>super-admin</strong> action. Other members can use it only
              while they hold a <strong>time-boxed marketing grant</strong> (1–1440 minutes) issued from
              Permissions.
            </p>

            <h3 className={styles.guideHeading}>Requirements</h3>
            <ul className={styles.guideList}>
              <li>A Meta app of type <strong>Business</strong> with the “Manage everything on your Page” use case.</li>
              <li>A business portfolio that owns the Page (claim the Page into the portfolio first).</li>
              <li>A system user with the Page assigned as <strong>Manage Page</strong> (full control).</li>
              <li>
                A system-user token with <code>pages_show_list</code>, <code>pages_read_engagement</code>,{' '}
                <code>pages_manage_posts</code> and <code>pages_manage_metadata</code>.
              </li>
              <li>The token must be generated <em>after</em> the Page is assigned, or it cannot publish.</li>
            </ul>

            <h3 className={styles.guideHeading}>Steps</h3>
            <ol className={styles.guideList}>
              <li>
                <a className={styles.link} href="https://developers.facebook.com/apps" target="_blank" rel="noreferrer">
                  developers.facebook.com/apps
                </a>{' '}
                → Create app → Business → “Manage everything on your Page”. Copy the App ID.
              </li>
              <li>Link the Vyzorix business portfolio to the app (Settings → Basic).</li>
              <li>
                Business Settings → Accounts → Pages → Add, and claim the Vyzorix Page.
              </li>
              <li>
                Business Settings → Users → System users → add <code>vyzorix-publisher</code> (Admin) →
                Assign assets → Pages → Vyzorix → enable <strong>Manage Page</strong> → Save.
              </li>
              <li>
                On the system user → Generate new token → select the app → tick the four scopes above →
                copy the token once.
              </li>
              <li>
                Paste the App ID, Page ID and token below. The Page ID may be the global id or the
                assigned id; the server resolves the id that accepts writes.
              </li>
              <li>Save, then press <strong>Test</strong> to confirm Graph accepts the token.</li>
            </ol>

            <h3 className={styles.guideHeading}>Troubleshooting</h3>
            <ul className={styles.guideList}>
              <li>
                <code>(#100) The global id … is not allowed for this call</code> — the token is not the
                Page token, or the Page is not assigned. Re-check step 4 and regenerate the token.
              </li>
              <li>
                <code>me/assigned_pages</code> is empty — the system user has no Page asset. Assign it
                before generating the token.
              </li>
              <li>
                <code>this token cannot publish to the Page</code> — the app secret/token was rotated, or
                the Page assignment changed. Reconnect with a fresh token.
              </li>
            </ul>
          </div>
        </details>

        <div className={styles.tabs} role="tablist">
          <button
            type="button"
            role="tab"
            aria-selected={tab === 'compose'}
            className={cx(styles.tab, tab === 'compose' && styles.tabActive)}
            onClick={() => setTab('compose')}
          >
            Compose & queue
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={tab === 'page'}
            className={cx(styles.tab, tab === 'page' && styles.tabActive)}
            onClick={() => setTab('page')}
          >
            Page feed
          </button>
        </div>

        {tab === 'page' ? (
          <PageActivity />
        ) : (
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
        )}
      </div>

      <ConfirmModal
        isOpen={deleteTarget !== null}
        title="Delete this post?"
        destructive
        body={
          <p style={{ margin: 0 }}>
            {deleteTarget?.status === 'posted'
              ? 'This also deletes the post from Facebook. The action cannot be undone.'
              : 'The post is removed from the queue.'}
          </p>
        }
        confirmText="Delete post"
        isConfirming={remove.isPending}
        onConfirm={() => {
          const targetId = deleteTarget?.id;
          if (!targetId) return;
          void (async () => {
            try {
              await remove.mutateAsync({ id: targetId });
              notifySuccess('Post deleted');
              setDeleteTarget(null);
              if (editing?.id === targetId) setEditing(null);
            } catch (error) {
              notifyError('Could not delete the post', describeError(error));
            }
          })();
        }}
        onDismiss={() => setDeleteTarget(null)}
      />
    </Page>
  );
}
