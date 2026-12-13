import { css, cx } from '@emotion/css';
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
import { useEffect, useRef, useState } from 'react';
import { describeError } from '@/lib/error';
import { DOCS_MARKETING_FACEBOOK } from '@/lib/docs';
import { VYZORIX_FACEBOOK_LABEL, VYZORIX_FACEBOOK_URL } from '@/lib/social';
import { FacebookGlyph } from '@/ui/components/shared/facebook-glyph';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { Page } from '@/ui/components/layout';
import { PageActivity } from './page-activity';
import { useMarketingLocalSync } from '@/hooks/marketing/use-marketing-local-sync';
import {
  useCreateFacebookPost,
  useDeleteFacebookPost,
  useDisconnectFacebook,
  useFacebookConnection,
  useFacebookPosts,
  usePublishFacebookPostNow,
  useSaveFacebookConnection,
  useTestFacebookConnection,
  useUpdateFacebookPost,
  useUploadFacebookMedia,
  type MarketingConnection,
  type MarketingPost,
} from '@/hooks/marketing/use-marketing';

interface ConnectionFormState {
  appId: string;
  appSecret: string;
  pageId: string;
  accessToken: string;
}

interface ComposerState {
  body: string;
  link: string;
  image: string;
  when: string;
  mediaId: string;
  mediaName: string;
}

const EMPTY_CONNECTION: ConnectionFormState = { appId: '', appSecret: '', pageId: '', accessToken: '' };
const EMPTY_COMPOSER: ComposerState = { body: '', link: '', image: '', when: '', mediaId: '', mediaName: '' };

function formatWhen(ms?: number): string {
  if (!ms) return '—';

  return new Date(ms).toLocaleString([], {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function toLocalInput(ms?: number): string {
  if (!ms) return '';
  const date = new Date(ms);
  const pad = (value: number) => String(value).padStart(2, '0');

  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

function fromLocalInput(value: string): number | undefined {
  if (!value) return undefined;
  const ms = new Date(value).getTime();

  return Number.isFinite(ms) ? ms : undefined;
}

export function FacebookMarketingPage() {
  const styles = useStyles2(getStyles);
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
            <Card heading="Queue">
              {posts.isLoading ? <LoadingPlaceholder text="Loading posts…" /> : null}
              {posts.isError ? (
                <ApiErrorSurface
                  title="Could not load posts"
                  error={posts.error}
                  onRetry={() => void posts.refetch()}
                />
              ) : null}
              {!posts.isLoading && !posts.isError && items.length === 0 ? (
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
                              <Button variant="secondary" size="sm" onClick={() => setEditing(post)}>
                                Edit
                              </Button>
                            ) : null}
                            <PostNowButton post={post} />
                            {post.status !== 'posting' && post.status !== 'deleted' ? (
                              <Button
                                variant="secondary"
                                size="sm"
                                icon="trash"
                                onClick={() => setDeleteTarget(post)}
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

function ConnectionCard({ connection }: { connection?: MarketingConnection }) {
  const styles = useStyles2(getStyles);
  const save = useSaveFacebookConnection();
  const test = useTestFacebookConnection();
  const disconnect = useDisconnectFacebook();
  const [editing, setEditing] = useState(false);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [form, setForm] = useState<ConnectionFormState>(EMPTY_CONNECTION);

  useEffect(() => {
    if (connection) {
      setForm({
        appId: connection.app_id ?? '',
        appSecret: '',
        pageId: connection.page_id ?? '',
        accessToken: '',
      });
    }
  }, [connection]);

  const connected = Boolean(connection?.connected);
  const showForm = !connected || editing;

  const submit = () => {
    void (async () => {
      try {
        await save.mutateAsync({
          data: {
            app_id: form.appId.trim(),
            page_id: form.pageId.trim(),
            app_secret: form.appSecret.trim() || undefined,
            access_token: form.accessToken.trim() || undefined,
          },
        });
        notifySuccess('Facebook Page connected', form.pageId.trim());
        setEditing(false);
        setForm((current) => ({ ...current, appSecret: '', accessToken: '' }));
      } catch (error) {
        notifyError('Could not connect the Page', describeError(error));
      }
    })();
  };

  const check = () => {
    void (async () => {
      try {
        const result = await test.mutateAsync(undefined);
        if (result.ok) notifySuccess('Connection is healthy', result.page_name);
        else notifyError('Facebook rejected the token', result.error);
      } catch (error) {
        notifyError('Could not test the connection', describeError(error));
      }
    })();
  };

  return (
    <Card heading="Connection">
      {connected && !editing ? (
        <div className={styles.connection}>
          <div className={styles.connectionMain}>
            <span className={styles.connectionName}>{connection?.page_name || 'Connected Page'}</span>
            <span className={styles.connectionMeta}>
              Page {connection?.page_id}
              {connection?.page_link ? (
                <>
                  {' · '}
                  <a className={styles.link} href={connection.page_link} target="_blank" rel="noreferrer">
                    Open on Facebook
                  </a>
                </>
              ) : null}
            </span>
            <span className={styles.connectionMeta}>
              Last checked {formatWhen(connection?.last_checked_at)} · status {connection?.status}
            </span>
            {connection?.last_error ? <span className={styles.error}>{connection.last_error}</span> : null}
          </div>
          <div className={styles.connectionActions}>
            <Button variant="secondary" size="sm" icon="refresh-cw" loading={test.isPending} onClick={check}>
              Test
            </Button>
            <Button variant="secondary" size="sm" onClick={() => setEditing(true)}>
              Update credentials
            </Button>
            <Button variant="destructive" size="sm" onClick={() => setConfirmOpen(true)}>
              Disconnect
            </Button>
          </div>
        </div>
      ) : null}

      {showForm ? (
        <div className={styles.form}>
          <p className={styles.hint}>
            {connected ? (
              <>
                Update the credentials only when the token changes. The{' '}
                <a className={styles.link} href={DOCS_MARKETING_FACEBOOK} target="_blank" rel="noreferrer">
                  public guide
                </a>{' '}
                covers rotation and troubleshooting.
              </>
            ) : (
              <>
                No Page is connected yet. The{' '}
                <a className={styles.link} href={DOCS_MARKETING_FACEBOOK} target="_blank" rel="noreferrer">
                  public guide
                </a>{' '}
                walks through the Meta app, the Page asset and the token steps. The token is stored
                encrypted, scoped to this organisation, and never returned by the API.
              </>
            )}
          </p>
          <div className={styles.formGrid}>
            <label className={styles.field}>
              <span>App ID</span>
              <Input
                value={form.appId}
                onChange={(event) => setForm({ ...form, appId: event.target.value })}
                placeholder="1701534038300228"
                inputMode="numeric"
              />
            </label>
            <label className={styles.field}>
              <span>Page ID</span>
              <Input
                value={form.pageId}
                onChange={(event) => setForm({ ...form, pageId: event.target.value })}
                placeholder="61597390866583"
                inputMode="numeric"
              />
            </label>
            <label className={styles.field}>
              <span>App secret {connected ? '(leave blank to keep)' : ''}</span>
              <Input
                type="password"
                value={form.appSecret}
                onChange={(event) => setForm({ ...form, appSecret: event.target.value })}
                autoComplete="off"
              />
            </label>
            <label className={styles.field}>
              <span>Page access token {connected ? '(leave blank to keep)' : ''}</span>
              <Input
                type="password"
                value={form.accessToken}
                onChange={(event) => setForm({ ...form, accessToken: event.target.value })}
                autoComplete="off"
              />
            </label>
          </div>
          <div className={styles.formActions}>
            <Button
              variant="primary"
              size="sm"
              loading={save.isPending}
              disabled={!form.appId.trim() || !form.pageId.trim()}
              onClick={submit}
            >
              {connected ? 'Save credentials' : 'Connect and verify'}
            </Button>
            {connected ? (
              <Button variant="secondary" size="sm" onClick={() => setEditing(false)}>
                Cancel
              </Button>
            ) : null}
          </div>
        </div>
      ) : null}

      <ConfirmModal
        isOpen={confirmOpen}
        title="Disconnect this Page?"
        destructive
        body={<p style={{ margin: 0 }}>Stored credentials and unpublished posts are removed. Published posts stay on Facebook.</p>}
        confirmText="Disconnect"
        isConfirming={disconnect.isPending}
        onConfirm={() => {
          void (async () => {
            try {
              await disconnect.mutateAsync(undefined);
              notifySuccess('Facebook disconnected');
              setConfirmOpen(false);
              setEditing(false);
            } catch (error) {
              notifyError('Could not disconnect', describeError(error));
            }
          })();
        }}
        onDismiss={() => setConfirmOpen(false)}
      />
    </Card>
  );
}

function Composer({ editing, onDone }: { editing: MarketingPost | null; onDone: () => void }) {
  const styles = useStyles2(getStyles);
  const create = useCreateFacebookPost();
  const update = useUpdateFacebookPost();
  const publish = usePublishFacebookPostNow();
  const upload = useUploadFacebookMedia();
  const fileRef = useRef<HTMLInputElement>(null);
  const [state, setState] = useState<ComposerState>(EMPTY_COMPOSER);
  const [saving, setSaving] = useState(false);
  const [preview, setPreview] = useState('');
  const published = editing?.status === 'posted';

  useEffect(() => {
    if (editing) {
      setState({
        body: editing.body ?? '',
        link: editing.link_url ?? '',
        image: editing.image_url ?? '',
        when: toLocalInput(editing.scheduled_at),
        mediaId: editing.media_id ?? '',
        mediaName: editing.media_id ? 'Image attached' : '',
      });
    } else {
      setState(EMPTY_COMPOSER);
    }
    setPreview('');
  }, [editing]);

  const scheduledAt = fromLocalInput(state.when);
  const pending = saving || create.isPending || update.isPending || publish.isPending || upload.isPending;
  const tooLong = state.body.trim().length > 5000;

  const onFile = (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;
    if (!file.type.startsWith('image/')) {
      notifyError('Only images can be attached');
      return;
    }
    setSaving(true);
    void (async () => {
      try {
        const result = await upload.mutateAsync({ data: { file } });
        setState((current) => ({ ...current, mediaId: result.media_id ?? '', mediaName: file.name }));
        setPreview(URL.createObjectURL(file));
        notifySuccess('Image uploaded', file.name);
      } catch (error) {
        notifyError('Could not upload the image', describeError(error));
      } finally {
        setSaving(false);
      }
    })();
  };

  const clearMedia = () => {
    setState((current) => ({ ...current, mediaId: '', mediaName: '' }));
    setPreview('');
  };

  const persist = async (mode: 'draft' | 'schedule') => {
    const body = state.body.trim();
    if (editing?.id) {
      const data = published
        ? { body }
        : {
            body,
            link_url: state.link.trim() || undefined,
            image_url: state.image.trim() || undefined,
            media_id: state.mediaId || undefined,
            scheduled_at: mode === 'schedule' ? scheduledAt : undefined,
          };

      return update.mutateAsync({ id: editing.id, data });
    }

    return create.mutateAsync({
      data: {
        body,
        link_url: state.link.trim() || undefined,
        image_url: state.image.trim() || undefined,
        media_id: state.mediaId || undefined,
        scheduled_at: mode === 'schedule' ? scheduledAt : undefined,
      },
    });
  };

  const run = (mode: 'draft' | 'schedule' | 'now') => {
    void (async () => {
      setSaving(true);
      try {
        if (published) {
          await persist('draft');
          notifySuccess('Post updated on Facebook');
        } else if (mode === 'now') {
          const post = editing ?? (await persist('draft'));
          if (!post.id) throw new Error('the post was not created');
          await publish.mutateAsync({ id: post.id });
          notifySuccess('Published to Facebook');
        } else {
          await persist(mode);
          notifySuccess(mode === 'schedule' ? 'Post scheduled' : 'Draft saved');
        }
        setState(EMPTY_COMPOSER);
        setPreview('');
        onDone();
      } catch (error) {
        notifyError('Could not save the post', describeError(error));
      } finally {
        setSaving(false);
      }
    })();
  };

  return (
    <Card heading={editing ? (published ? 'Edit published post' : 'Edit post') : 'New post'}>
      <div className={styles.form}>
        <label className={styles.field}>
          <span>Message</span>
          <TextArea
            value={state.body}
            onChange={(event) => setState({ ...state, body: event.target.value })}
            placeholder="What should the Page say?"
            rows={6}
            invalid={tooLong}
          />
          <span className={styles.counter}>{state.body.trim().length}/5000</span>
        </label>

        {published ? (
          <p className={styles.hint}>
            Published posts can only change their message. The link, image and schedule are fixed.
            The edit is applied to Facebook when you save.
          </p>
        ) : (
          <>
            <label className={styles.field}>
              <span>Link (optional)</span>
              <Input
                value={state.link}
                onChange={(event) => setState({ ...state, link: event.target.value })}
                placeholder="https://vyzorix.com"
                inputMode="url"
              />
            </label>
            <label className={styles.field}>
              <span>Image URL (optional)</span>
              <Input
                value={state.image}
                onChange={(event) => setState({ ...state, image: event.target.value })}
                placeholder="https://…/poster.png"
                inputMode="url"
              />
            </label>
            <div className={styles.mediaRow}>
              <input ref={fileRef} type="file" accept="image/*" hidden onChange={onFile} />
              <Button
                variant="secondary"
                size="sm"
                icon="upload"
                loading={upload.isPending}
                onClick={() => fileRef.current?.click()}
              >
                Attach image
              </Button>
              {state.mediaId ? (
                <span className={styles.mediaName}>
                  {state.mediaName || 'Image attached'}
                  <button type="button" className={styles.mediaRemove} onClick={clearMedia}>
                    Remove
                  </button>
                </span>
              ) : (
                <span className={styles.mediaHint}>Uploads as an unpublished photo (max 15 MB).</span>
              )}
            </div>
            {preview ? <img className={styles.preview} src={preview} alt="" /> : null}
            <label className={styles.field}>
              <span>Schedule (optional)</span>
              <Input
                type="datetime-local"
                value={state.when}
                onChange={(event) => setState({ ...state, when: event.target.value })}
              />
            </label>
          </>
        )}

        <div className={styles.formActions}>
          {published ? (
            <Button
              variant="primary"
              size="sm"
              loading={pending}
              disabled={!state.body.trim() || tooLong}
              onClick={() => run('draft')}
            >
              Save changes
            </Button>
          ) : (
            <>
              <Button
                variant="secondary"
                size="sm"
                loading={pending}
                disabled={!state.body.trim() || tooLong}
                onClick={() => run('draft')}
              >
                Save draft
              </Button>
              <Button
                variant="secondary"
                size="sm"
                loading={pending}
                disabled={!state.body.trim() || tooLong || !scheduledAt}
                onClick={() => run('schedule')}
              >
                Schedule
              </Button>
              <Button
                variant="primary"
                size="sm"
                loading={pending}
                disabled={!state.body.trim() || tooLong}
                onClick={() => run('now')}
              >
                Publish now
              </Button>
            </>
          )}
          {editing ? (
            <Button variant="secondary" size="sm" onClick={onDone}>
              Cancel
            </Button>
          ) : null}
        </div>
      </div>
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

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  tabs: css({
    display: 'inline-flex',
    alignSelf: 'flex-start',
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    overflow: 'hidden',
  }),
  tab: css({
    border: 'none',
    borderRight: `1px solid ${theme.colors.border.medium}`,
    background: 'transparent',
    color: theme.colors.text.secondary,
    padding: `${theme.spacing(1)} ${theme.spacing(2)}`,
    fontSize: theme.typography.sm.fontSize,
    cursor: 'pointer',
    '&:last-child': { borderRight: 'none' },
    '&:hover': { background: theme.colors.action.hover },
  }),
  tabActive: css({
    background: theme.colors.primary.main,
    color: theme.colors.primary.contrastText,
    '&:hover': { background: theme.colors.primary.mainEmphasis },
  }),
  docsButton: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: theme.spacing(0.5),
    padding: '4px 10px',
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.medium}`,
    color: theme.colors.text.primary,
    fontSize: theme.typography.sm.fontSize,
    textDecoration: 'none',
    '&:hover': { borderColor: theme.colors.primary.main, color: theme.colors.primary.text },
  }),
  emptyHint: css({
    margin: `${theme.spacing(1)} 0 0`,
    textAlign: 'center',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  mediaRow: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    flexWrap: 'wrap',
  }),
  mediaName: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.primary,
  }),
  mediaRemove: css({
    border: 'none',
    background: 'transparent',
    padding: 0,
    color: theme.colors.text.link,
    fontSize: theme.typography.sm.fontSize,
    cursor: 'pointer',
    textDecoration: 'underline',
  }),
  mediaHint: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.disabled }),
  preview: css({
    maxWidth: '100%',
    maxHeight: 180,
    objectFit: 'contain',
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.weak}`,
    alignSelf: 'flex-start',
  }),
  mediaBadge: css({
    display: 'inline-block',
    marginTop: 2,
    padding: '0 6px',
    borderRadius: 3,
    background: theme.colors.background.secondary,
    border: `1px solid ${theme.colors.border.weak}`,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  followBanner: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    padding: theme.spacing(1.5),
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.medium}`,
    background: theme.colors.background.secondary,
    textDecoration: 'none',
    color: theme.colors.text.primary,
    '&:hover': { borderColor: theme.colors.primary.main },
  }),
  followIcon: css({
    display: 'grid',
    placeItems: 'center',
    width: 38,
    height: 38,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.primary,
    color: '#1877f2',
    border: `1px solid ${theme.colors.border.weak}`,
    flexShrink: 0,
  }),
  followText: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 2,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.primary,
    minWidth: 0,
  }),
  followSub: css({ color: theme.colors.text.secondary }),
  followCta: css({
    marginLeft: 'auto',
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.link,
    whiteSpace: 'nowrap',
  }),
  guide: css({
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.primary,
    '&[open]': { paddingBottom: theme.spacing(2) },
  }),
  guideSummary: css({
    cursor: 'pointer',
    padding: theme.spacing(1.5),
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  guideBody: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1),
    padding: `0 ${theme.spacing(2)}`,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
    '& code': {
      padding: '1px 4px',
      borderRadius: 3,
      background: theme.colors.background.secondary,
      color: theme.colors.text.primary,
      fontSize: theme.typography.sm.fontSize,
    },
  }),
  guideLead: css({ margin: 0, lineHeight: 1.6 }),
  guideHeading: css({
    margin: `${theme.spacing(1)} 0 0`,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  guideList: css({
    margin: 0,
    paddingLeft: theme.spacing(2.5),
    display: 'flex',
    flexDirection: 'column',
    gap: 4,
    lineHeight: 1.55,
  }),
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(12, minmax(0, 1fr))',
    gap: theme.spacing(2),
    alignItems: 'start',
    '@media (max-width: 1100px)': { gridTemplateColumns: '1fr' },
  }),
  composer: css({ gridColumn: 'span 5', '@media (max-width: 1100px)': { gridColumn: 'span 1' } }),
  queue: css({ gridColumn: 'span 7', '@media (max-width: 1100px)': { gridColumn: 'span 1' } }),
  connection: css({
    display: 'flex',
    alignItems: 'flex-start',
    gap: theme.spacing(2),
    flexWrap: 'wrap',
  }),
  connectionMain: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 0, flex: 1 }),
  connectionName: css({
    fontSize: theme.typography.lg.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  connectionMeta: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  connectionActions: css({ display: 'flex', gap: theme.spacing(1), flexWrap: 'wrap' }),
  form: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
  formGrid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(2, minmax(0, 1fr))',
    gap: theme.spacing(1.5),
    '@media (max-width: 720px)': { gridTemplateColumns: '1fr' },
  }),
  field: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 4,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
    minWidth: 0,
  }),
  counter: css({
    alignSelf: 'flex-end',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.disabled,
    fontVariantNumeric: 'tabular-nums',
  }),
  formActions: css({ display: 'flex', gap: theme.spacing(1), flexWrap: 'wrap' }),
  hint: css({
    margin: 0,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.disabled,
    lineHeight: 1.5,
  }),
  tableWrap: css({ overflowX: 'auto' }),
  table: css({
    width: '100%',
    borderCollapse: 'collapse',
    fontSize: theme.typography.sm.fontSize,
    'th': {
      textAlign: 'left',
      padding: `${theme.spacing(0.5)} ${theme.spacing(1)}`,
      color: theme.colors.text.secondary,
      fontWeight: theme.typography.fontWeightMedium,
      borderBottom: `1px solid ${theme.colors.border.weak}`,
      whiteSpace: 'nowrap',
    },
    'td': {
      padding: `${theme.spacing(1)} ${theme.spacing(1)}`,
      borderBottom: `1px solid ${theme.colors.border.weak}`,
      verticalAlign: 'top',
    },
    'tr:last-child td': { borderBottom: 'none' },
  }),
  when: css({ whiteSpace: 'nowrap', color: theme.colors.text.secondary }),
  body: css({
    display: 'block',
    maxWidth: 320,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
    color: theme.colors.text.primary,
  }),
  error: css({ display: 'block', marginTop: 2, color: theme.colors.error.text, fontSize: theme.typography.sm.fontSize }),
  chip: css({
    display: 'inline-block',
    padding: '1px 6px',
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.weak}`,
    textTransform: 'capitalize',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
    '&[data-status="posted"]': { color: theme.colors.success.text },
    '&[data-status="scheduled"]': { color: theme.colors.info.text },
    '&[data-status="posting"]': { color: theme.colors.warning.text },
    '&[data-status="failed"]': { color: theme.colors.error.text },
    '&[data-status="deleted"]': { color: theme.colors.text.disabled, textDecoration: 'line-through' },
  }),
  attempts: css({ display: 'block', marginTop: 2, color: theme.colors.text.disabled, fontSize: theme.typography.sm.fontSize }),
  actions: css({ display: 'flex', gap: 4, flexWrap: 'wrap', justifyContent: 'flex-end' }),
  link: css({ color: theme.colors.text.link, textDecoration: 'underline' }),
});
