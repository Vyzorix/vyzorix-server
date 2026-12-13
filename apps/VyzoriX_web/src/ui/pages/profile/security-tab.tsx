import { useState } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import {
  Button,
  Combobox,
  EmptyState,
  InfoBox,
  Input,
  LoadingPlaceholder,
  Switch,
  useStyles2,
  type ComboboxOption,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { usePreferencesStore, type IdleTimeoutMinutes, type StepUpAction } from '@/stores/preferences-store';
import { useAuthStore } from '@/stores';
import { usePreferencesSync } from '@/hooks/preferences/use-preferences-sync';
import { useIdleTimeoutPreference, usePreferenceSources } from '@/hooks/preferences/use-preferences';
import { useCurrentSession, useRevokeAllDevices, useRevokeSession, useSessions } from '@/hooks/session';
import { describeUserAgent } from '@/lib/session/describe-user-agent';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';
import { useVyzorTranslation } from '@/hooks/i18n';
import { formatIdleTimeout, parseIdleTimeout } from '@/lib/session/idle-timeout';
import { formatDateTime } from './profile-page';
import { MfaCard } from './mfa/mfa-card';
import { PasskeySection } from './passkey-section';
import { KnownBrowsersSection } from './known-browsers-section';

const IDLE_TIMEOUT_KEYS: { value: string; labelKey: string }[] = [
  { value: '15', labelKey: 'security.after15m' },
  { value: '30', labelKey: 'security.after30m' },
  { value: '60', labelKey: 'security.after1h' },
  { value: '360', labelKey: 'security.after6h' },
  { value: '1440', labelKey: 'security.after24h' },
  { value: '0', labelKey: 'security.never' },
  { value: 'custom', labelKey: 'security.customTimeout' },
];

const STEP_UP_ACTIONS: { action: StepUpAction; label: string; description: string }[] = [
  { action: 'api-keys', label: 'API keys', description: 'Create, rename, rotate, revoke or delete API keys.' },
  { action: 'sessions', label: 'Sessions', description: 'Sign out another session or every other session.' },
  { action: 'secret-rotate', label: 'Secret rotation', description: 'Rotate a notification webhook secret or deploy credential.' },
  { action: 'password-change', label: 'Password change', description: 'Change the account password.' },
  { action: 'mfa-disable', label: 'Two-factor changes', description: 'Disable MFA or regenerate backup codes.' },
  { action: 'org-delete', label: 'Delete organisation', description: 'Delete this organisation permanently.' },
  { action: 'member-role-change', label: 'Member role changes', description: 'Change a role, transfer ownership, suspend or reinstate a member.' },
  { action: 'terminal', label: 'Terminal sessions', description: 'Require a passkey or code before opening a terminal on a device.' },
];

function SettingRow({
  label,
  description,
  children,
}: {
  label: string;
  description?: string;
  children: React.ReactNode;
}) {
  const styles = useStyles2(getStyles);
  return (
    <div className={styles.row}>
      <div className={styles.rowText}>
        <span className={styles.rowLabel}>{label}</span>
        {description ? <span className={styles.rowDescription}>{description}</span> : null}
      </div>
      <div className={styles.rowControl}>{children}</div>
    </div>
  );
}

function Group({ title, children }: { title: string; children: React.ReactNode }) {
  const styles = useStyles2(getStyles);
  return (
    <section className={styles.group}>
      <h3 className={styles.groupTitle}>{title}</h3>
      <div className={styles.groupBody}>{children}</div>
    </section>
  );
}

function policySourceLabel(source: string, enforced: boolean): string {
  if (enforced) return 'Managed by your organisation';
  switch (source) {
    case 'user':
      return 'Set by you';
    case 'organization':
      return 'Organisation default';
    default:
      return 'Default';
  }
}

function CurrentSessionSummary() {
  const styles = useStyles2(getStyles);
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  const session = useCurrentSession({ query: { enabled: isAuthenticated, staleTime: 30_000 } });
  const idle = useIdleTimeoutPreference();

  if (session.isLoading) return <LoadingPlaceholder text="Loading this session…" />;
  if (!session.data) return null;

  const data = session.data;
  const rows: { label: string; value: string }[] = [
    { label: 'Signed in', value: formatDateTime(data.created_at) },
    { label: 'Last active', value: formatDateTime(data.last_activity_at) },
    { label: 'Absolute expiry', value: formatDateTime(data.expires_at) },
    { label: 'Idle timeout', value: idle.minutes === 0 ? 'Never' : `${idle.minutes} minutes` },
    {
      label: 'Idle expiry',
      value: data.idle_expires_at ? formatDateTime(data.idle_expires_at) : 'No idle limit',
    },
    {
      label: 'Two-factor',
      value: data.mfa_verified_at ? `Verified ${formatDateTime(data.mfa_verified_at)}` : 'Not verified',
    },
  ];

  return (
    <Group title="This session">
      <dl className={styles.summaryGrid}>
        {rows.map((row) => (
          <div key={row.label} className={styles.summaryRow}>
            <dt className={styles.summaryLabel}>{row.label}</dt>
            <dd className={styles.summaryValue}>{row.value}</dd>
          </div>
        ))}
      </dl>
      <span className={styles.sourceBadge}>{policySourceLabel(idle.source, idle.enforced)}</span>
    </Group>
  );
}

export function SecurityTab() {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();
  const preferences = usePreferencesStore();
  const { setPreference } = usePreferencesSync();
  const idle = useIdleTimeoutPreference();
  const { sources } = usePreferenceSources();
  const [customTimeoutOpen, setCustomTimeoutOpen] = useState(false);
  const [customTimeout, setCustomTimeout] = useState('');
  const { t } = useVyzorTranslation();
  const presetIdleValues = IDLE_TIMEOUT_KEYS.filter((option) => option.value !== 'custom').map(
    (option) => option.value,
  );
  const idleOptions: ComboboxOption[] = IDLE_TIMEOUT_KEYS.map((o) => ({
    value: o.value,
    label:
      o.value === 'custom' && !presetIdleValues.includes(String(idle.minutes))
        ? formatIdleTimeout(idle.minutes)
        : t(o.labelKey),
  }));
  const stepUpEnforced = sources['step_up_actions']?.enforced === true;
  const destructiveEnforced = sources['confirm_destructive']?.enforced === true;
  const enforcedStepUp = Array.isArray(sources['step_up_actions']?.value)
    ? (sources['step_up_actions']?.value as string[])
    : null;
  const selectedStepUp = stepUpEnforced && enforcedStepUp ? enforcedStepUp : preferences.stepUpActions;
  const destructiveChecked =
    destructiveEnforced && typeof sources['confirm_destructive']?.value === 'boolean'
      ? (sources['confirm_destructive']?.value as boolean)
      : preferences.confirmDestructive;

  const idleValue = customTimeoutOpen
    ? 'custom'
    : presetIdleValues.includes(String(idle.minutes))
      ? String(idle.minutes)
      : 'custom';

  const applyCustomTimeout = () => {
    const minutes = parseIdleTimeout(customTimeout);
    if (minutes === null) {
      notifyError('Could not set the timeout', 'Use a time like 30 minutes, 2 hrs, 1 day or 3 months.');
      return;
    }
    setPreference('idleTimeoutMinutes', minutes);
    setCustomTimeoutOpen(false);
  };

  const toggleStepUp = (action: StepUpAction, enabled: boolean) => {
    const next = enabled
      ? [...new Set([...preferences.stepUpActions, action])]
      : preferences.stepUpActions.filter((item) => item !== action);
    setPreference('stepUpActions', next);
  };

  return (
    <div className={styles.tab}>
      <MfaCard />

      <PasskeySection />

      <CurrentSessionSummary />

      <SessionList />

      <KnownBrowsersSection />

      <Group title="Security activity">
        <SettingRow
          label="Recent security activity"
          description="Logins, new devices, MFA changes, step-ups and session revocations."
        >
          <Button
            variant="secondary"
            size="sm"
            onClick={() => void navigate({ to: '/app/profile/security/activity' as never })}
          >
            View activity
          </Button>
        </SettingRow>
      </Group>

      <Group title={t('security.sessions')}>
        <SettingRow
          label={t('security.signOutAfter')}
          description={
            idle.enforced
              ? 'Managed by your organisation. It applies to every session.'
              : t('security.signOutAfterDesc')
          }
        >
          <div className={styles.controlWithBadge}>
            <Combobox
              options={idleOptions}
              value={idleValue}
              onChange={(next) => {
                if (next === null) return;
                if (next === 'custom') {
                  setCustomTimeout(formatIdleTimeout(idle.minutes));
                  setCustomTimeoutOpen(true);
                  return;
                }
                setCustomTimeoutOpen(false);
                setPreference('idleTimeoutMinutes', Number(next) as IdleTimeoutMinutes);
              }}
              disabled={idle.enforced}
              aria-label={t('security.signOutAfter')}
            />
            <span className={styles.sourceBadge}>{policySourceLabel(idle.source, idle.enforced)}</span>
          </div>
        </SettingRow>
        {customTimeoutOpen && !idle.enforced ? (
          <SettingRow
            label={t('security.customTimeoutLabel', { defaultValue: 'Custom idle timeout' })}
            description={t('security.customTimeoutDesc', { defaultValue: 'Enter a duration such as "45 minutes", "2 hours" or "1 day". Sessions idle for longer are locked.' })}
          >
            <div className={styles.customTimeoutRow}>
              <Input
                value={customTimeout}
                onChange={(event) => setCustomTimeout(event.target.value)}
                placeholder="e.g. 45 minutes, 2 hrs, 1 day, 3 months"
                aria-label={t('security.customTimeoutLabel', { defaultValue: 'Custom idle timeout' })}
              />
              <Button variant="secondary" size="sm" onClick={applyCustomTimeout}>
                {t('security.customTimeoutApply', { defaultValue: 'Apply' })}
              </Button>
            </div>
          </SettingRow>
        ) : null}
      </Group>

      <Group title={t('security.stepUp')}>
        {stepUpEnforced ? (
          <InfoBox title="Managed by your organisation">
            Your organisation decides which actions need extra confirmation.
          </InfoBox>
        ) : null}
        {STEP_UP_ACTIONS.map((entry) => (
          <SettingRow key={entry.action} label={entry.label} description={entry.description}>
            <Switch
              role="switch"
              aria-label={entry.label}
              checked={selectedStepUp.includes(entry.action)}
              disabled={stepUpEnforced}
              onChange={(event) => toggleStepUp(entry.action, event.target.checked)}
            />
          </SettingRow>
        ))}
        <SettingRow
          label="Destructive actions"
          description="Permanent deletes, bulk deletes and the organisation destructive zone."
        >
          <Switch
            role="switch"
            aria-label="Destructive actions"
            checked={destructiveChecked}
            disabled={destructiveEnforced}
            onChange={(event) => setPreference('confirmDestructive', event.target.checked)}
          />
        </SettingRow>
        <p className={styles.hint}>{t('security.stepUpHint')}</p>
      </Group>
    </div>
  );
}

function SessionList() {
  const styles = useStyles2(getStyles);
  const table = useStyles2(getSessionTableStyles);
  const sessions = useSessions();
  const revokeOne = useRevokeSession();
  const revokeAll = useRevokeAllDevices();

  const rows = sessions.data?.sessions ?? [];

  return (
    <Group title="Active sessions">
      {sessions.isLoading ? <LoadingPlaceholder text="Loading sessions…" /> : null}

      {!sessions.isLoading && rows.length === 0 ? (
        <EmptyState icon="shield" message="No active sessions." />
      ) : null}

      {rows.length > 0 ? (
        <>
          <div className={table.wrapper}>
            <table className={table.table}>
              <thead>
                <tr>
                  <th className={table.headCell}>Signed in</th>
                  <th className={table.headCell}>Last active</th>
                  <th className={table.headCell}>Expires</th>
                  <th className={table.headCell}>Two-factor</th>
                  <th className={table.headCell}>IP address</th>
                  <th className={table.headCell}>Device</th>
                  <th className={table.headCell} />
                </tr>
              </thead>
              <tbody>
                {rows.map((session) => (
                  <tr key={session.id}>
                    <td className={table.cell}>
                      {formatDateTime(session.created_at)}
                      {session.is_current ? <span className={table.subLine}>this device</span> : null}
                    </td>
                    <td className={table.cell}>{formatDateTime(session.last_activity_at)}</td>
                    <td className={table.cell}>{formatDateTime(session.expires_at)}</td>
                    <td className={table.cell}>{session.mfa_verified_at ? 'Verified' : '—'}</td>
                    <td className={table.cell}>{session.ip_address || '—'}</td>
                    <td className={table.cell}>
                      <span className={table.ellipsis}>{describeUserAgent(session.user_agent)}</span>
                    </td>
                    <td className={table.cell}>
                      {session.is_current ? null : (
                        <Button
                          variant="secondary"
                          size="sm"
                          loading={revokeOne.isPending}
                          onClick={() =>
                            revokeOne.mutate(
                              { id: session.id ?? '' },
                              {
                                onSuccess: () => {
                                  notifySuccess('Session signed out');
                                  void sessions.refetch();
                                },
                                onError: (error) => notifyError('Could not sign out session', describeError(error)),
                              },
                            )
                          }
                        >
                          Sign out
                        </Button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <div className={styles.sessionFooter}>
            <Button
              variant="secondary"
              loading={revokeAll.isPending}
              onClick={() =>
                revokeAll.mutate(undefined, {
                  onSuccess: () => {
                    notifySuccess('Signed out everywhere');
                    void sessions.refetch();
                  },
                  onError: (error) => notifyError('Could not sign out other devices', describeError(error)),
                })
              }
            >
              Sign out other devices
            </Button>
          </div>
        </>
      ) : null}
    </Group>
  );
}

const getSessionTableStyles = (theme: VyzorixTheme) => ({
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
  ellipsis: css({ display: 'block', maxWidth: 240, overflow: 'hidden', textOverflow: 'ellipsis' }),
  subLine: css({ display: 'block', color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});

const getStyles = (theme: VyzorixTheme) => ({
  tab: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(3) }),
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
  groupBody: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2.5) }),
  summaryGrid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(180px, 1fr))',
    gap: theme.spacing(1.5),
    margin: 0,
  }),
  summaryRow: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 0 }),
  summaryLabel: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  summaryValue: css({ margin: 0, color: theme.colors.text.primary, fontSize: theme.typography.sm.fontSize }),
  sourceBadge: css({
    alignSelf: 'flex-start',
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
  controlWithBadge: css({ display: 'flex', flexDirection: 'column', gap: 4, alignItems: 'flex-end' }),
  customTimeoutRow: css({
    display: 'flex',
    gap: theme.spacing(1),
    alignItems: 'center',
    flexWrap: 'wrap',
    justifyContent: 'flex-end',
  }),
  row: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
    flexWrap: 'wrap',
  }),
  rowText: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 200 }),
  rowLabel: css({ color: theme.colors.text.primary, fontSize: theme.typography.base.fontSize }),
  rowDescription: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  rowControl: css({ minWidth: 180 }),
  hint: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  sessionFooter: css({ marginTop: theme.spacing(1) }),
});
