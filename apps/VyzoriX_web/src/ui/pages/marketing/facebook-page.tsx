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
import { useEffect, useState } from 'react';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { Page } from '@/ui/components/layout';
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
}

const EMPTY_CONNECTION: ConnectionFormState = { appId: '', appSecret: '', pageId: '', accessToken: '' };
const EMPTY_COMPOSER: ComposerState = { body: '', link: '', image: '', when: '' };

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
  const remove = useDeleteFacebookPost();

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
      }
    >
      <div className={styles.stack}>
        <ConnectionCard connection={connection.data} />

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
                <EmptyState message="No posts yet. Write one on the left." icon="globe" />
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
                            post.status === 'failed' ? (
                              <Button variant="secondary" size="sm" onClick={() => setEditing(post)}>
                                Edit
                              </Button>
                            ) : null}
                            <PostNowButton post={post} />
                            {post.status !== 'posting' ? (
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
      </div>

      <ConfirmModal
        isOpen={deleteTarget !== null}
        title="Delete this post?"
        destructive
        body={<p style={{ margin: 0 }}>The post is removed from the queue. Published posts stay on Facebook.</p>}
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
            Create the app in Meta for Developers, then generate a system-user token in Business Settings
            with <code>pages_manage_posts</code>. The token is stored encrypted and never returned.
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
  const [state, setState] = useState<ComposerState>(EMPTY_COMPOSER);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (editing) {
      setState({
        body: editing.body ?? '',
        link: editing.link_url ?? '',
        image: editing.image_url ?? '',
        when: toLocalInput(editing.scheduled_at),
      });
    } else {
      setState(EMPTY_COMPOSER);
    }
  }, [editing]);

  const scheduledAt = fromLocalInput(state.when);
  const pending = saving || create.isPending || update.isPending || publish.isPending;
  const tooLong = state.body.trim().length > 5000;

  const persist = async (mode: 'draft' | 'schedule') => {
    const data = {
      body: state.body.trim(),
      link_url: state.link.trim() || undefined,
      image_url: state.image.trim() || undefined,
      scheduled_at: mode === 'schedule' ? scheduledAt : undefined,
    };
    if (editing?.id) return update.mutateAsync({ id: editing.id, data });
    return create.mutateAsync({ data });
  };

  const run = (mode: 'draft' | 'schedule' | 'now') => {
    void (async () => {
      setSaving(true);
      try {
        if (mode === 'now') {
          const post = editing ?? (await persist('draft'));
          if (!post.id) throw new Error('the post was not created');
          await publish.mutateAsync({ id: post.id });
          notifySuccess('Published to Facebook');
        } else {
          await persist(mode);
          notifySuccess(mode === 'schedule' ? 'Post scheduled' : 'Draft saved');
        }
        setState(EMPTY_COMPOSER);
        onDone();
      } catch (error) {
        notifyError('Could not save the post', describeError(error));
      } finally {
        setSaving(false);
      }
    })();
  };

  return (
    <Card heading={editing ? 'Edit post' : 'New post'}>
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
        <label className={styles.field}>
          <span>Schedule (optional)</span>
          <Input
            type="datetime-local"
            value={state.when}
            onChange={(event) => setState({ ...state, when: event.target.value })}
          />
        </label>
        <div className={styles.formActions}>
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
  if (post.status === 'posted' || post.status === 'posting' || !postId) return null;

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
  }),
  attempts: css({ display: 'block', marginTop: 2, color: theme.colors.text.disabled, fontSize: theme.typography.sm.fontSize }),
  actions: css({ display: 'flex', gap: 4, flexWrap: 'wrap', justifyContent: 'flex-end' }),
  link: css({ color: theme.colors.text.link, textDecoration: 'underline' }),
});
