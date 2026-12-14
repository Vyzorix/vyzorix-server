import { useEffect, useState } from 'react';
import { Button, Card, ConfirmModal, Input, useStyles2 } from '@vyzorix/ui';
import { DOCS_MARKETING_FACEBOOK } from '@/lib/docs';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { useVyzorTranslation } from '@/hooks/i18n';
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

const EMPTY_CONNECTION: ConnectionFormState = {
  appId: '',
  appSecret: '',
  pageId: '',
  accessToken: '',
};

export function ConnectionCard({ connection }: { connection?: MarketingConnection }) {
  const styles = useStyles2(marketingStyles);
  const { t } = useVyzorTranslation();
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
        notifySuccess(
          t('marketing.credentials.connectedToast', { defaultValue: 'Facebook Page connected' }),
          form.pageId.trim(),
        );
        setEditing(false);
        setForm((current) => ({ ...current, appSecret: '', accessToken: '' }));
      } catch (error) {
        notifyError(
          t('marketing.credentials.connectFailed', { defaultValue: 'Could not connect the Page' }),
          describeError(error),
        );
      }
    })();
  };

  const check = () => {
    void (async () => {
      try {
        const result = await test.mutateAsync(undefined);
        if (result.ok) {
          notifySuccess(
            t('marketing.credentials.healthy', { defaultValue: 'Connection is healthy' }),
            result.page_name,
          );
        } else {
          notifyError(
            t('marketing.credentials.rejected', { defaultValue: 'Facebook rejected the token' }),
            result.error,
          );
        }
      } catch (error) {
        notifyError(
          t('marketing.credentials.testFailed', {
            defaultValue: 'Could not test the connection',
          }),
          describeError(error),
        );
      }
    })();
  };

  return (
    <Card heading={t('marketing.credentials.heading', { defaultValue: 'Meta app & Page credentials' })}>
      {connected && !editing ? (
        <div className={styles.connection}>
          <div className={styles.connectionMain}>
            <span className={styles.connectionName}>
              {connection?.page_name ||
                t('marketing.credentials.connectedPage', { defaultValue: 'Connected Page' })}
            </span>
            <span className={styles.connectionMeta}>
              {t('marketing.credentials.page', { defaultValue: 'Page' })} {connection?.page_id}
              {connection?.page_link ? (
                <>
                  {' · '}
                  <a
                    className={styles.link}
                    href={connection.page_link}
                    target="_blank"
                    rel="noreferrer"
                  >
                    {t('marketing.credentials.open', { defaultValue: 'Open on Facebook' })}
                  </a>
                </>
              ) : null}
            </span>
            <span className={styles.connectionMeta}>
              {t('marketing.credentials.lastChecked', {
                when: formatWhen(connection?.last_checked_at),
                status: connection?.status,
                defaultValue: 'Last checked {{when}} · status {{status}}',
              })}
            </span>
            {connection?.last_error ? (
              <span className={styles.error}>{connection.last_error}</span>
            ) : null}
          </div>
          <div className={styles.connectionActions}>
            <Button
              variant="secondary"
              size="sm"
              icon="refresh-cw"
              loading={test.isPending}
              onClick={check}
            >
              {t('marketing.credentials.test', { defaultValue: 'Test' })}
            </Button>
            <Button variant="secondary" size="sm" onClick={() => setEditing(true)}>
              {t('marketing.credentials.update', { defaultValue: 'Update credentials' })}
            </Button>
            <Button variant="destructive" size="sm" onClick={() => setConfirmOpen(true)}>
              {t('marketing.credentials.disconnect', { defaultValue: 'Disconnect' })}
            </Button>
          </div>
        </div>
      ) : null}

      {showForm ? (
        <div className={styles.form}>
          <p className={styles.hint}>
            {connected
              ? t('marketing.credentials.updateHint', {
                  defaultValue:
                    'Update the credentials only when the token or app changes. The publishing guide covers rotation and troubleshooting.',
                })
              : t('marketing.credentials.connectHint', {
                  defaultValue:
                    'Connect any Facebook Page you manage. Create a Meta app, assign the Page to a system user, then drop the credentials here. The token is stored encrypted for this organisation and is never returned by the API. Your role needs the marketing permission to change it.',
                })}
          </p>

          <div className={styles.credentialSteps}>
            <span>
              <strong>1</strong>{' '}
              {t('marketing.credentials.stepApp', { defaultValue: 'Meta app' })}
            </span>
            <span>
              <strong>2</strong>{' '}
              {t('marketing.credentials.stepPage', { defaultValue: 'Page asset' })}
            </span>
            <span>
              <strong>3</strong>{' '}
              {t('marketing.credentials.stepToken', { defaultValue: 'Page token' })}
            </span>
          </div>

          <div className={styles.formGrid}>
            <label className={styles.field}>
              <span>{t('marketing.credentials.appId', { defaultValue: 'App ID' })}</span>
              <Input
                value={form.appId}
                onChange={(event) => setForm({ ...form, appId: event.target.value })}
                placeholder={t('marketing.credentials.appIdPlaceholder', {
                  defaultValue: 'Your Meta app ID',
                })}
                inputMode="numeric"
              />
            </label>
            <label className={styles.field}>
              <span>{t('marketing.credentials.pageId', { defaultValue: 'Page ID' })}</span>
              <Input
                value={form.pageId}
                onChange={(event) => setForm({ ...form, pageId: event.target.value })}
                placeholder={t('marketing.credentials.pageIdPlaceholder', {
                  defaultValue: 'The Facebook Page ID',
                })}
                inputMode="numeric"
              />
            </label>
            <label className={styles.field}>
              <span>
                {connected
                  ? t('marketing.credentials.appSecretKeep', {
                      defaultValue: 'App secret (leave blank to keep)',
                    })
                  : t('marketing.credentials.appSecret', { defaultValue: 'App secret' })}
              </span>
              <Input
                type="password"
                value={form.appSecret}
                onChange={(event) => setForm({ ...form, appSecret: event.target.value })}
                autoComplete="off"
              />
            </label>
            <label className={styles.field}>
              <span>
                {connected
                  ? t('marketing.credentials.pageTokenKeep', {
                      defaultValue: 'Page access token (leave blank to keep)',
                    })
                  : t('marketing.credentials.pageToken', { defaultValue: 'Page access token' })}
              </span>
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
              {connected
                ? t('marketing.credentials.save', { defaultValue: 'Save credentials' })
                : t('marketing.credentials.connect', { defaultValue: 'Connect and verify' })}
            </Button>
            {connected ? (
              <Button variant="secondary" size="sm" onClick={() => setEditing(false)}>
                {t('marketing.credentials.cancel', { defaultValue: 'Cancel' })}
              </Button>
            ) : null}
          </div>

          <details className={styles.guide}>
            <summary className={styles.guideSummary}>
              {t('marketing.credentials.guideSummary', {
                defaultValue: 'Setup guide — requirements and steps',
              })}
            </summary>
            <div className={styles.guideBody}>
              <p className={styles.guideLead}>
                {t('marketing.credentials.guideLead', { defaultValue: 'Full public guide:' })}{' '}
                <a
                  className={styles.link}
                  href={DOCS_MARKETING_FACEBOOK}
                  target="_blank"
                  rel="noreferrer"
                >
                  {t('marketing.credentials.guideLink', {
                    defaultValue: 'Publishing to a Facebook Page',
                  })}
                </a>
                .
              </p>
              <h3 className={styles.guideHeading}>
                {t('marketing.credentials.guideRequirements', { defaultValue: 'Requirements' })}
              </h3>
              <ul className={styles.guideList}>
                <li>
                  A Meta app of type <strong>Business</strong> with the “Manage everything on your
                  Page” use case.
                </li>
                <li>A business portfolio that owns the Page (claim the Page into the portfolio first).</li>
                <li>
                  A system user with the Page assigned as <strong>Manage Page</strong> (full control).
                </li>
                <li>
                  A system-user token with <code>pages_show_list</code>,{' '}
                  <code>pages_read_engagement</code>, <code>pages_manage_posts</code> and{' '}
                  <code>pages_manage_metadata</code>.
                </li>
                <li>
                  The token must be generated <em>after</em> the Page is assigned, or it cannot
                  publish.
                </li>
              </ul>
              <h3 className={styles.guideHeading}>
                {t('marketing.credentials.guideSteps', { defaultValue: 'Steps' })}
              </h3>
              <ol className={styles.guideList}>
                <li>
                  <a
                    className={styles.link}
                    href="https://developers.facebook.com/apps"
                    target="_blank"
                    rel="noreferrer"
                  >
                    developers.facebook.com/apps
                  </a>{' '}
                  → Create app → Business → “Manage everything on your Page”. Copy the App ID.
                </li>
                <li>Link the business portfolio that owns the Page to the app (Settings → Basic).</li>
                <li>Business Settings → Accounts → Pages → Add, and claim your Page.</li>
                <li>
                  Business Settings → Users → System users → add a publisher (Admin) → Assign assets
                  → Pages → your Page → enable <strong>Manage Page</strong> → Save.
                </li>
                <li>
                  On the system user → Generate new token → select the app → tick the four scopes
                  above → copy the token once.
                </li>
                <li>
                  Paste the App ID, Page ID and token above. The Page ID may be the global id or the
                  assigned id; the server resolves the id that accepts writes.
                </li>
                <li>
                  Save, then press <strong>Test</strong> to confirm Graph accepts the token.
                </li>
              </ol>
              <h3 className={styles.guideHeading}>
                {t('marketing.credentials.guideTroubleshooting', {
                  defaultValue: 'Troubleshooting',
                })}
              </h3>
              <ul className={styles.guideList}>
                <li>
                  <code>(#100) The global id … is not allowed for this call</code> — the token is not
                  the Page token, or the Page is not assigned. Re-check the Page asset and regenerate
                  the token.
                </li>
                <li>
                  <code>me/assigned_pages</code> is empty — the system user has no Page asset. Assign
                  it before generating the token.
                </li>
                <li>
                  <code>this token cannot publish to the Page</code> — the app secret/token was
                  rotated, or the Page assignment changed. Reconnect with a fresh token.
                </li>
              </ul>
            </div>
          </details>
        </div>
      ) : null}

      <ConfirmModal
        isOpen={confirmOpen}
        title={t('marketing.credentials.disconnectTitle', { defaultValue: 'Disconnect this Page?' })}
        destructive
        body={
          <p style={{ margin: 0 }}>
            {t('marketing.credentials.disconnectBody', {
              defaultValue:
                'Stored credentials and unpublished posts are removed. Published posts stay on Facebook.',
            })}
          </p>
        }
        confirmText={t('marketing.credentials.disconnectConfirm', { defaultValue: 'Disconnect' })}
        isConfirming={disconnect.isPending}
        onConfirm={() => {
          void (async () => {
            try {
              await disconnect.mutateAsync(undefined);
              notifySuccess(
                t('marketing.credentials.disconnected', { defaultValue: 'Facebook disconnected' }),
              );
              setConfirmOpen(false);
              setEditing(false);
            } catch (error) {
              notifyError(
                t('marketing.credentials.disconnectFailed', {
                  defaultValue: 'Could not disconnect',
                }),
                describeError(error),
              );
            }
          })();
        }}
        onDismiss={() => setConfirmOpen(false)}
      />
    </Card>
  );
}
