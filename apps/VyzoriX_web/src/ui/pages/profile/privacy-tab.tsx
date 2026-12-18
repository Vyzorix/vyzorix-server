import { css } from '@emotion/css';
import { useEffect, useState } from 'react';
import {
  Button,
  Checkbox,
  Combobox,
  InfoBox,
  Input,
  LoadingPlaceholder,
  Switch,
  Tag,
  Text,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { SettingRow, SettingsGroup } from '@/ui/components/preferences/setting-row';
import {
  buildPrivacyPatch,
  useEraseAccount,
  useMyDsar,
  usePrivacy,
  usePrivacyAccess,
  useRequestMyDsar,
  useUpdatePrivacy,
  type PrivacyDraft,
} from '@/hooks/privacy';
import { usePreferencesFormat } from '@/hooks/preferences';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';

const ACCESS_LABELS: Record<string, string> = {
  view_profile: 'Viewed your profile',
  view_device: 'Viewed your device',
  view_sessions: 'Viewed your sessions',
  impersonate: 'Acted as you (break-glass)',
  unmask_device: 'Unmasked a personal device',
};

const CONTACT_OPTIONS = [
  { value: 'everyone', label: 'Anyone in the organisation' },
  { value: 'nobody', label: 'Nobody (allow-list only)' },
];

const DAYS = [
  { value: 0, label: 'Sun' },
  { value: 1, label: 'Mon' },
  { value: 2, label: 'Tue' },
  { value: 3, label: 'Wed' },
  { value: 4, label: 'Thu' },
  { value: 5, label: 'Fri' },
  { value: 6, label: 'Sat' },
];

function minutesToTime(minutes: number): string {
  const hour = Math.floor(minutes / 60);
  const minute = minutes % 60;
  return `${String(hour).padStart(2, '0')}:${String(minute).padStart(2, '0')}`;
}

function timeToMinutes(value: string): number {
  const [hourPart, minutePart] = value.split(':');
  const hour = Number(hourPart ?? 0);
  const minute = Number(minutePart ?? 0);
  if (!Number.isFinite(hour) || !Number.isFinite(minute)) return 0;
  return hour * 60 + minute;
}

function PolicyRow({ label, value }: { label: string; value: string }) {
  const styles = useStyles2(getStyles);
  return (
    <div className={styles.policyRow}>
      <Text>{label}</Text>
      <Text variant="sm" color="secondary">
        {value}
      </Text>
    </div>
  );
}

export function PrivacyTab() {
  const styles = useStyles2(getStyles);
  const { settings, policy, dndActive, isLoading, isError, error, refetch } = usePrivacy();
  const access = usePrivacyAccess();
  const { formatTimestamp } = usePreferencesFormat();
  const { save, isSaving } = useUpdatePrivacy();
  const dsar = useMyDsar();
  const requestDsar = useRequestMyDsar();
  const eraseAccount = useEraseAccount();
  const [draft, setDraft] = useState<PrivacyDraft>(settings);
  const [eraseConfirm, setEraseConfirm] = useState('');

  useEffect(() => {
    setDraft(settings);
  }, [settings]);

  if (isLoading) return <LoadingPlaceholder text="Loading privacy settings…" />;
  if (isError) {
    return (
      <ApiErrorSurface
        title="Could not read your privacy settings"
        error={error}
        onRetry={() => void refetch()}
      />
    );
  }

  const visibilityLocked = !policy.memberPrivacyOverrides;
  const updateDnd = (patch: Partial<PrivacyDraft['dnd']>) => {
    setDraft((current) => ({ ...current, dnd: { ...current.dnd, ...patch } }));
  };
  const toggleDay = (day: number, checked: boolean) => {
    const days = new Set(draft.dnd.days);
    if (checked) days.add(day);
    else days.delete(day);
    updateDnd({ days: [...days].sort((left, right) => left - right) });
  };
  const onSave = async () => {
    const patch = buildPrivacyPatch(settings, draft);
    if (Object.keys(patch).length === 0) {
      notifySuccess('Nothing to save', 'Your privacy settings are unchanged.');
      return;
    }
    try {
      await save(patch);
      notifySuccess('Privacy settings saved', 'Your changes apply immediately.');
    } catch (saveError) {
      notifyError('Could not save privacy settings', describeError(saveError));
    }
  };

  return (
    <div className={styles.tab}>
      {visibilityLocked ? (
        <InfoBox title="Visibility is managed by your organisation">
          An administrator has made these visibility rules binding. You can still set your
          do-not-disturb window.
        </InfoBox>
      ) : null}

      <SettingsGroup title="Visibility">
        <SettingRow
          label="Hide my IP address"
          description="Other members do not see your IP in audit and session views."
        >
          <Switch
            checked={draft.hideIp}
            disabled={visibilityLocked || isSaving}
            onChange={(event) => setDraft((current) => ({ ...current, hideIp: event.target.checked }))}
            aria-label="Hide my IP address"
          />
        </SettingRow>
        <SettingRow
          label="Hide my last seen time"
          description="Other members do not see when you were last active. You and administrators still do."
        >
          <Switch
            checked={draft.hideLastSeen}
            disabled={visibilityLocked || isSaving}
            onChange={(event) =>
              setDraft((current) => ({ ...current, hideLastSeen: event.target.checked }))
            }
            aria-label="Hide my last seen time"
          />
        </SettingRow>
        <SettingRow
          label="Hide my active status"
          description="Other members do not see whether you are active now. You and administrators still do."
        >
          <Switch
            checked={draft.hideActiveStatus}
            disabled={visibilityLocked || isSaving}
            onChange={(event) =>
              setDraft((current) => ({ ...current, hideActiveStatus: event.target.checked }))
            }
            aria-label="Hide my active status"
          />
        </SettingRow>
        <SettingRow
          label="Hide my actions from the audit trail"
          description="Members without audit authority see a stable pseudonym instead of your identity. The event itself remains."
        >
          <Switch
            checked={draft.hideFromAudit}
            disabled={visibilityLocked || isSaving}
            onChange={(event) =>
              setDraft((current) => ({ ...current, hideFromAudit: event.target.checked }))
            }
            aria-label="Hide my actions from the audit trail"
          />
        </SettingRow>
      </SettingsGroup>

      <SettingsGroup title="Profile fields">
        <SettingRow
          label="Hide my email address"
          description="Other members do not see your email in the member directory."
        >
          <Switch
            checked={draft.hideEmail}
            disabled={visibilityLocked || isSaving}
            onChange={(event) =>
              setDraft((current) => ({ ...current, hideEmail: event.target.checked }))
            }
            aria-label="Hide my email address"
          />
        </SettingRow>
        <SettingRow
          label="Hide my avatar"
          description="Other members see your initials instead of your picture."
        >
          <Switch
            checked={draft.hideAvatar}
            disabled={visibilityLocked || isSaving}
            onChange={(event) =>
              setDraft((current) => ({ ...current, hideAvatar: event.target.checked }))
            }
            aria-label="Hide my avatar"
          />
        </SettingRow>
        <SettingRow
          label="Hide my role"
          description="Other members do not see your organisation role."
        >
          <Switch
            checked={draft.hideRole}
            disabled={visibilityLocked || isSaving}
            onChange={(event) =>
              setDraft((current) => ({ ...current, hideRole: event.target.checked }))
            }
            aria-label="Hide my role"
          />
        </SettingRow>
        <SettingRow
          label="Hide my join date"
          description="Other members do not see when you joined the organisation."
        >
          <Switch
            checked={draft.hideJoinedAt}
            disabled={visibilityLocked || isSaving}
            onChange={(event) =>
              setDraft((current) => ({ ...current, hideJoinedAt: event.target.checked }))
            }
            aria-label="Hide my join date"
          />
        </SettingRow>
      </SettingsGroup>

      <SettingsGroup title="Location and network">
        <SettingRow
          label="Hide my location and network details"
          description="Other members do not see your geolocation, Wi-Fi network name or public IP in telemetry views."
        >
          <Switch
            checked={draft.hideLocation}
            disabled={visibilityLocked || isSaving}
            onChange={(event) =>
              setDraft((current) => ({ ...current, hideLocation: event.target.checked }))
            }
            aria-label="Hide my location and network details"
          />
        </SettingRow>
      </SettingsGroup>

      <SettingsGroup title="Terminal and apps">
        <SettingRow
          label="Hide my terminal activity"
          description="Other members do not see your command history, terminal sessions or recordings. You and administrators still do."
        >
          <Switch
            checked={draft.hideTerminal}
            disabled={visibilityLocked || isSaving}
            onChange={(event) =>
              setDraft((current) => ({ ...current, hideTerminal: event.target.checked }))
            }
            aria-label="Hide my terminal activity"
          />
        </SettingRow>
        <SettingRow
          label="Hide my apps and app logs"
          description="Other members do not see your installed-app inventory, app logs or per-app activity. You and administrators still do."
        >
          <Switch
            checked={draft.hideApps}
            disabled={visibilityLocked || isSaving}
            onChange={(event) =>
              setDraft((current) => ({ ...current, hideApps: event.target.checked }))
            }
            aria-label="Hide my apps and app logs"
          />
        </SettingRow>
      </SettingsGroup>

      <SettingsGroup title="Contact controls">
        <SettingRow
          label="Who may send me a direct message"
          description="A direct message from another member. The allow-list always may."
        >
          <Combobox
            options={CONTACT_OPTIONS}
            value={draft.contact.dmPolicy}
            onChange={(next) =>
              setDraft((current) => ({
                ...current,
                contact: { ...current.contact, dmPolicy: next === 'nobody' ? 'nobody' : 'everyone' },
              }))
            }
            aria-label="Who may send me a direct message"
          />
        </SettingRow>
        <SettingRow
          label="Who may mention me"
          description="A message that names you. The allow-list always may."
        >
          <Combobox
            options={CONTACT_OPTIONS}
            value={draft.contact.mentionPolicy}
            onChange={(next) =>
              setDraft((current) => ({
                ...current,
                contact: {
                  ...current.contact,
                  mentionPolicy: next === 'nobody' ? 'nobody' : 'everyone',
                },
              }))
            }
            aria-label="Who may mention me"
          />
        </SettingRow>
        <SettingRow
          label="Always allowed"
          description="Member IDs that may always message or mention you, comma separated."
        >
          <Input
            value={draft.contact.allowList.join(', ')}
            onChange={(event) =>
              setDraft((current) => ({
                ...current,
                contact: {
                  ...current.contact,
                  allowList: event.target.value
                    .split(',')
                    .map((value) => value.trim())
                    .filter(Boolean),
                },
              }))
            }
            aria-label="Members always allowed to contact me"
          />
        </SettingRow>
        <SettingRow
          label="Mute mentions outside working hours"
          description="Mentions that arrive during your do-not-disturb window are held until it ends."
        >
          <Switch
            checked={draft.contact.muteMentionsOutsideHours}
            disabled={isSaving}
            onChange={(event) =>
              setDraft((current) => ({
                ...current,
                contact: {
                  ...current.contact,
                  muteMentionsOutsideHours: event.target.checked,
                },
              }))
            }
            aria-label="Mute mentions outside working hours"
          />
        </SettingRow>
      </SettingsGroup>

      <SettingsGroup title="Do not disturb">
        <SettingRow
          label="Enable do not disturb"
          description="Non-critical notifications are held during the window. Critical alerts always arrive."
        >
          <Switch
            checked={draft.dnd.enabled}
            disabled={isSaving}
            onChange={(event) => updateDnd({ enabled: event.target.checked })}
            aria-label="Enable do not disturb"
          />
        </SettingRow>
        {draft.dnd.enabled ? (
          <>
            <SettingRow label="From" description="Local to the timezone below.">
              <Input
                type="time"
                value={minutesToTime(draft.dnd.startMinute)}
                disabled={isSaving}
                onChange={(event) => updateDnd({ startMinute: timeToMinutes(event.target.value) })}
              />
            </SettingRow>
            <SettingRow label="Until" description="The end of the window is exclusive.">
              <Input
                type="time"
                value={minutesToTime(draft.dnd.endMinute)}
                disabled={isSaving}
                onChange={(event) => updateDnd({ endMinute: timeToMinutes(event.target.value) })}
              />
            </SettingRow>
            <SettingRow label="Days" description="Leave every day unchecked to apply every day.">
              <div className={styles.days}>
                {DAYS.map((day) => (
                  <Checkbox
                    key={day.value}
                    label={day.label}
                    checked={draft.dnd.days.includes(day.value)}
                    disabled={isSaving}
                    onChange={(event) => toggleDay(day.value, event.target.checked)}
                  />
                ))}
              </div>
            </SettingRow>
            <SettingRow
              label="Timezone"
              description="An IANA zone, for example Europe/Berlin. Empty means UTC."
            >
              <Input
                value={draft.dnd.timezone}
                disabled={isSaving}
                placeholder="UTC"
                onChange={(event) => updateDnd({ timezone: event.target.value })}
              />
            </SettingRow>
          </>
        ) : null}
        {dndActive ? (
          <div className={styles.active}>
            <Tag name="Active now" colorIndex={1} />
            <Text variant="sm" color="secondary">
              Non-critical notifications are held. Critical alerts still arrive.
            </Text>
          </div>
        ) : null}
      </SettingsGroup>

      <SettingsGroup title="What your organisation enforces">
        <PolicyRow
          label="Member visibility controls"
          value={policy.memberPrivacyOverrides ? 'You decide' : 'Managed by administrators'}
        />
        <PolicyRow
          label="Last seen and active status"
          value={
            policy.presenceVisibility === 'admins'
              ? 'Administrators only'
              : 'Follows member settings'
          }
        />
        <PolicyRow
          label="IP addresses"
          value={
            policy.redactMemberIPs
              ? 'Redacted from other members'
              : 'Follows member settings'
          }
        />
        <PolicyRow
          label="Email addresses"
          value={
            policy.redactMemberEmails
              ? 'Redacted from other members'
              : 'Follows member settings'
          }
        />
        <PolicyRow
          label="Location and network"
          value={
            policy.redactMemberLocations
              ? 'Redacted from other members'
              : 'Follows member settings'
          }
        />
        <PolicyRow
          label="Terminal and app data"
          value={
            policy.redactMemberTerminal && policy.redactMemberApps
              ? 'Redacted from other members'
              : policy.redactMemberTerminal
                ? 'Terminal redacted; apps follow member settings'
                : policy.redactMemberApps
                  ? 'Apps redacted; terminal follows member settings'
                  : 'Follows member settings'
          }
        />
        <PolicyRow
          label="Audit attribution"
          value={
            policy.honourAuditHiding
              ? 'Hidden when you choose'
              : 'Visible to members without audit authority'
          }
        />
      </SettingsGroup>

      <SettingsGroup title="Who viewed my data">
        {access.isLoading ? (
          <Text variant="sm" color="secondary">
            Loading access events…
          </Text>
        ) : access.isError ? (
          <Text variant="sm" color="error">
            Could not load access events.
          </Text>
        ) : access.events.length === 0 ? (
          <Text variant="sm" color="secondary">
            No administrator views are recorded for your profile or devices.
          </Text>
        ) : (
          access.events.map((event) => (
            <div key={event.id} className={styles.accessRow}>
              <div className={styles.accessText}>
                <Text weight="medium">{event.action ? ACCESS_LABELS[event.action] ?? event.action : "Access event"}</Text>
                <Text variant="sm" color="secondary">
                  {event.actor_email || event.actor_user_id || "Unknown administrator"}
                  {event.resource_id ? ` · ${event.resource_id}` : ''}
                </Text>
              </div>
              <Text variant="sm" color="secondary">
                {formatTimestamp(event.created_at)}
              </Text>
            </div>
          ))
        )}
      </SettingsGroup>

      <SettingsGroup title="Your data">
        <SettingRow
          label="Request a copy of my data"
          description="Asks an administrator to assemble your profile, consents, devices, sessions, audit entries and access log."
        >
          <Button
            variant="secondary"
            onClick={() =>
              void requestDsar.request('Member requested a copy of their data').catch((error) => {
                notifyError('Could not record the request', describeError(error));
              })
            }
            loading={requestDsar.isRequesting}
            disabled={requestDsar.isRequesting}
          >
            Request my data
          </Button>
        </SettingRow>
        {dsar.requests.length > 0 ? (
          dsar.requests.map((entry) => (
            <div key={entry.id} className={styles.accessRow}>
              <div className={styles.accessText}>
                <Text weight="medium">{entry.status}</Text>
                <Text variant="sm" color="secondary">
                  Requested {formatTimestamp(entry.requested_at)}
                  {entry.resolution ? ` · ${entry.resolution}` : ''}
                </Text>
              </div>
            </div>
          ))
        ) : null}
        <SettingRow
          label="Erase my account"
          description="Irreversible: sessions are revoked, audit attribution is pseudonymised in every organisation, memberships close and the account is deleted. Type ERASE to confirm."
        >
          <div className={styles.erase}>
            <Input
              value={eraseConfirm}
              onChange={(event) => setEraseConfirm(event.target.value)}
              placeholder="ERASE"
              aria-label="Type ERASE to confirm account erasure"
            />
            <Button
              variant="secondary"
              onClick={() => void eraseAccount.erase().catch((error) => {
                notifyError('Could not erase the account', describeError(error));
              })}
              loading={eraseAccount.isErasing}
              disabled={eraseAccount.isErasing || eraseConfirm.trim().toUpperCase() !== 'ERASE'}
            >
              Erase my account
            </Button>
          </div>
        </SettingRow>
      </SettingsGroup>

      <div className={styles.actions}>
        <Button variant="primary" onClick={() => void onSave()} loading={isSaving} disabled={isSaving}>
          Save changes
        </Button>
      </div>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  tab: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(3) }),
  days: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(1.5), justifyContent: 'flex-end' }),
  active: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    flexWrap: 'wrap',
  }),
  actions: css({ display: 'flex', justifyContent: 'flex-end' }),
  policyRow: css({
    display: 'flex',
    alignItems: 'baseline',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
    flexWrap: 'wrap',
  }),
  accessRow: css({
    display: 'flex',
    alignItems: 'baseline',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
    flexWrap: 'wrap',
  }),
  accessText: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 200 }),
  erase: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
});
