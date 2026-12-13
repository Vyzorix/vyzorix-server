import { useEffect, useState } from 'react';
import { Button, Card, ConfirmModal, Input, useStyles2 } from '@vyzorix/ui';
import { DOCS_MARKETING_FACEBOOK } from '@/lib/docs';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import {
  useDisconnectFacebook,
  useSaveFacebookConnection,
  useTestFacebookConnection,
  type MarketingConnection,
} from '@/hooks/marketing/use-marketing';
import { formatWhen } from './format';
import { marketingStyles } from './styles';

interface ConnectionFormState {
  appId: string;
  appSecret: string;
  pageId: string;
  accessToken: string;
}

const EMPTY_CONNECTION: ConnectionFormState = { appId: '', appSecret: '', pageId: '', accessToken: '' };

export function ConnectionCard({ connection }: { connection?: MarketingConnection }) {
  const styles = useStyles2(marketingStyles);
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
