import { useState } from 'react';
import { css } from '@emotion/css';
import {
  Button,
  Combobox,
  EmptyState,
  LoadingPlaceholder,
  Switch,
  useStyles2,
  type ComboboxOption,
  type VyzorixTheme,
} from '@vyzorix/ui';
import {
  useBlockBrowser,
  useForgetBrowser,
  useKnownBrowsers,
  useReportBrowser,
  useTrustBrowser,
  useUnblockBrowser,
  useUntrustBrowser,
  type KnownBrowser,
} from '@/hooks/security/use-known-devices';
import { useAuthStore } from '@/stores';
import { usePreferencesStore } from '@/stores/preferences-store';
import { usePreferencesSync } from '@/hooks/preferences/use-preferences-sync';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';
import { formatDateTime } from './profile-page';

const TRUST_WINDOW_OPTIONS: ComboboxOption[] = [
  { value: '7', label: '7 days' },
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
  { value: '365', label: '1 year' },
];

export function KnownBrowsersSection() {
  const styles = useStyles2(getStyles);
  const table = useStyles2(getTableStyles);
  const browsers = useKnownBrowsers();
  const forget = useForgetBrowser();
  const trust = useTrustBrowser();
  const untrust = useUntrustBrowser();
  const block = useBlockBrowser();
  const unblock = useUnblockBrowser();
  const report = useReportBrowser();
  const preferences = usePreferencesStore();
  const { setPreference } = usePreferencesSync();
  const [confirming, setConfirming] = useState<string | null>(null);
  const [blocking, setBlocking] = useState<string | null>(null);
  const [reporting, setReporting] = useState<string | null>(null);

  const rows = browsers.data?.devices ?? [];

  const onForget = (browser: KnownBrowser) => {
    if (confirming !== browser.id) {
      setConfirming(browser.id);
      return;
    }
    forget.mutate(browser.id, {
      onSuccess: () => {
        setConfirming(null);
        if (browser.current) {

          useAuthStore.getState().clear();
          return;
        }
        notifySuccess('Browser forgotten', 'It will be treated as a new browser next time.');
      },
      onError: (error) => notifyError('Could not forget browser', describeError(error)),
    });
  };

  const onTrust = (browser: KnownBrowser) => {
    trust.mutate(browser.id, {
      onSuccess: () => notifySuccess('Browser trusted', 'It will not be flagged as a new sign-in.'),
      onError: (error) => notifyError('Could not trust browser', describeError(error)),
    });
  };

  const onUntrust = (browser: KnownBrowser) => {
    untrust.mutate(browser.id, {
      onSuccess: () => notifySuccess('Trust withdrawn'),
      onError: (error) => notifyError('Could not withdraw trust', describeError(error)),
    });
  };

  const onBlock = (browser: KnownBrowser) => {
    if (blocking !== browser.id) {
      setBlocking(browser.id);
      return;
    }
    block.mutate(browser.id, {
      onSuccess: () => {
        setBlocking(null);
        notifySuccess('Browser blocked', 'Sign-in from this browser key is refused.');
      },
      onError: (error) => notifyError('Could not block browser', describeError(error)),
    });
  };

  const onUnblock = (browser: KnownBrowser) => {
    unblock.mutate(browser.id, {
      onSuccess: () => notifySuccess('Browser unblocked'),
      onError: (error) => notifyError('Could not unblock browser', describeError(error)),
    });
  };

  const onReport = (browser: KnownBrowser) => {
    if (reporting !== browser.id) {
      setReporting(browser.id);
      return;
    }
    report.mutate(browser.id, {
      onSuccess: () => {
        notifySuccess('Every session was signed out', 'Change your password now.');
        useAuthStore.getState().clear();
      },
      onError: (error) => notifyError('Could not secure the account', describeError(error)),
    });
  };

  return (
    <section className={styles.group}>
      <h3 className={styles.groupTitle}>Known browsers</h3>

      <div className={styles.controls}>
        <div className={styles.controlRow}>
          <span className={styles.controlLabel}>Trusted browsers expire after</span>
          <Combobox
            options={TRUST_WINDOW_OPTIONS}
            value={String(preferences.trustedBrowserDays)}
            onChange={(next) => {
              if (next) setPreference('trustedBrowserDays', Number(next));
            }}
            aria-label="Trusted browsers expire after"
          />
        </div>
        <div className={styles.controlRow}>
          <span className={styles.controlLabel}>Email me about new browsers</span>
          <Switch
            role="switch"
            aria-label="Email me about new browsers"
            checked={preferences.notifyEmail}
            onChange={(event) => setPreference('notifyEmail', event.target.checked)}
          />
        </div>
        <div className={styles.controlRow}>
          <span className={styles.controlLabel}>Show new browsers in notification history</span>
          <Switch
            role="switch"
            aria-label="Show new browsers in notification history"
            checked={preferences.notifyInApp}
            onChange={(event) => setPreference('notifyInApp', event.target.checked)}
          />
        </div>
      </div>

      {browsers.isLoading ? <LoadingPlaceholder text="Loading browsers…" /> : null}

      {!browsers.isLoading && rows.length === 0 ? (
        <EmptyState icon="shield" message="No known browsers yet." />
      ) : null}

      {rows.length > 0 ? (
        <div className={table.wrapper}>
          <table className={table.table}>
            <thead>
              <tr>
                <th className={table.headCell}>Browser</th>
                <th className={table.headCell}>First seen</th>
                <th className={table.headCell}>Last seen</th>
                <th className={table.headCell}>Last IP</th>
                <th className={table.headCell}>Trust</th>
                <th className={table.headCell} />
              </tr>
            </thead>
            <tbody>
              {rows.map((browser) => (
                <tr key={browser.id}>
                  <td className={table.cell}>
                    {browser.label || browser.browser || 'Unknown browser'}
                    {browser.os ? <span className={table.subLine}>{browser.os}</span> : null}
                    {browser.current ? <span className={table.subLine}>this browser</span> : null}
                  </td>
                  <td className={table.cell}>{formatDateTime(browser.first_seen_at)}</td>
                  <td className={table.cell}>{formatDateTime(browser.last_seen_at)}</td>
                  <td className={table.cell}>{browser.last_ip || '—'}</td>
                  <td className={table.cell}>
                    {browser.blocked ? (
                      <>
                        Blocked
                        <span className={table.subLine}>sign-in refused</span>
                      </>
                    ) : browser.trusted ? (
                      <>
                        Trusted
                        {browser.trusted_until ? (
                          <span className={table.subLine}>until {formatDateTime(browser.trusted_until)}</span>
                        ) : null}
                      </>
                    ) : (
                      'Not trusted'
                    )}
                  </td>
                  <td className={table.cell}>
                    <div className={styles.actions}>
                      {browser.blocked ? (
                        <Button
                          variant="secondary"
                          size="sm"
                          loading={unblock.isPending}
                          onClick={() => onUnblock(browser)}
                        >
                          Unblock
                        </Button>
                      ) : (
                        <>
                          {browser.trusted ? (
                            <Button
                              variant="secondary"
                              size="sm"
                              loading={untrust.isPending}
                              onClick={() => onUntrust(browser)}
                            >
                              Withdraw trust
                            </Button>
                          ) : (
                            <Button
                              variant="secondary"
                              size="sm"
                              loading={trust.isPending}
                              onClick={() => onTrust(browser)}
                            >
                              Trust
                            </Button>
                          )}
                          <Button
                            variant="secondary"
                            size="sm"
                            loading={forget.isPending}
                            onClick={() => onForget(browser)}
                          >
                            {confirming === browser.id ? 'Confirm forget' : 'Forget'}
                          </Button>
                          {confirming === browser.id ? (
                            <Button variant="secondary" size="sm" onClick={() => setConfirming(null)}>
                              Cancel
                            </Button>
                          ) : null}
                          <Button
                            variant="secondary"
                            size="sm"
                            loading={block.isPending}
                            onClick={() => onBlock(browser)}
                          >
                            {blocking === browser.id ? 'Confirm block' : 'Block'}
                          </Button>
                          {blocking === browser.id ? (
                            <Button variant="secondary" size="sm" onClick={() => setBlocking(null)}>
                              Cancel
                            </Button>
                          ) : null}
                        </>
                      )}
                      <Button
                        variant="secondary"
                        size="sm"
                        loading={report.isPending}
                        onClick={() => onReport(browser)}
                      >
                        {reporting === browser.id ? 'Confirm: sign out everywhere' : "This wasn't me"}
                      </Button>
                      {reporting === browser.id ? (
                        <Button variant="secondary" size="sm" onClick={() => setReporting(null)}>
                          Cancel
                        </Button>
                      ) : null}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}

      <p className={styles.hint}>
        A browser is a signal, not a credential. Trusting one only suppresses new-browser notices. Forgetting removes
        trust and signs it out, but signing in again adds it back as a new browser. Blocking refuses sign-in from this
        browser key (best-effort: clearing browser storage creates a new key).
      </p>
    </section>
  );
}

const getTableStyles = (theme: VyzorixTheme) => ({
  wrapper: css({ width: '100%', overflowX: 'auto' }),
  table: css({
    width: '100%',
    borderCollapse: 'separate',
    'tbody tr:nth-of-type(odd)': {
      background: theme.colors.emphasize(theme.colors.background.primary, 0.02),
    },
  }),
  headCell: css({
    padding: `${theme.spacing(0.5)} ${theme.spacing(1)}`,
    textAlign: 'left',
    color: theme.colors.text.secondary,
    fontWeight: theme.typography.fontWeightMedium,
    fontSize: theme.typography.sm.fontSize,
    whiteSpace: 'nowrap',
  }),
  cell: css({
    padding: `${theme.spacing(0.5)} ${theme.spacing(1)}`,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.primary,
    verticalAlign: 'middle',
    whiteSpace: 'nowrap',
  }),
  subLine: css({ display: 'block', color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});

const getStyles = (theme: VyzorixTheme) => ({
  group: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    padding: theme.spacing(2.5),
    background: theme.colors.background.primary,
    borderRadius: theme.shape.radius.lg,
  }),
  groupTitle: css({
    margin: 0,
    fontSize: theme.typography.h6.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  controls: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
  controlRow: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
  }),
  controlLabel: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.primary }),
  actions: css({ display: 'flex', gap: theme.spacing(1) }),
  hint: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
