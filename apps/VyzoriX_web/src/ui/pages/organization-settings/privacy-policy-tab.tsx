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
  Text,
  useStyles2,
  type ComboboxOption,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { SettingRow, SettingsGroup } from '@/ui/components/preferences/setting-row';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import {
  usePrivacyPolicy,
  useUpdateOrgPolicy,
  type PrivacyPolicyValues,
} from '@/hooks/organization';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';

const PRESENCE_OPTIONS: ComboboxOption[] = [
  { value: 'everyone', label: 'Everyone honours member settings' },
  { value: 'admins', label: 'Administrators only' },
];

const DAYS = [
  { value: '0', label: 'Sun' },
  { value: '1', label: 'Mon' },
  { value: '2', label: 'Tue' },
  { value: '3', label: 'Wed' },
  { value: '4', label: 'Thu' },
  { value: '5', label: 'Fri' },
  { value: '6', label: 'Sat' },
];

const QUIET_HOURS = /^([01]\d|2[0-3]):[0-5]\d-([01]\d|2[0-3]):[0-5]\d$/;

export function PrivacyPolicyTab() {
  const styles = useStyles2(getStyles);
  const policy = usePrivacyPolicy();
  const { saveKeys, isSaving } = useUpdateOrgPolicy();
  const { can, isLoading: capabilitiesLoading } = useCapabilities();
  const [draft, setDraft] = useState<PrivacyPolicyValues>(policy);

  useEffect(() => {
    setDraft({
      memberPrivacyOverrides: policy.memberPrivacyOverrides,
      presenceVisibility: policy.presenceVisibility,
      redactMemberIPs: policy.redactMemberIPs,
      redactMemberEmails: policy.redactMemberEmails,
      redactMemberLocations: policy.redactMemberLocations,
      redactMemberTerminal: policy.redactMemberTerminal,
      redactMemberApps: policy.redactMemberApps,
      unmaskCritical: policy.unmaskCritical,
      honourAuditHiding: policy.honourAuditHiding,
      orgQuietHours: policy.orgQuietHours,
      orgQuietDays: policy.orgQuietDays,
    });
  }, [policy]);

  if (policy.isLoading) return <LoadingPlaceholder text="Loading the privacy policy…" />;
  if (policy.isError) {
    return (
      <ApiErrorSurface
        title="Could not read the privacy policy"
        error={policy.error}
        onRetry={() => void policy.refetch()}
      />
    );
  }

  const readOnly = !capabilitiesLoading && !can('settings.write', 'org:*');
  const quietHours = draft.orgQuietHours.trim();
  const quietHoursValid = quietHours === '' || QUIET_HOURS.test(quietHours);

  const toggleDay = (day: string, checked: boolean) => {
    const days = new Set(draft.orgQuietDays);
    if (checked) days.add(day);
    else days.delete(day);
    setDraft((current) => ({ ...current, orgQuietDays: [...days].sort() }));
  };

  const onSave = async () => {
    if (!quietHoursValid) return;
    try {
      await saveKeys({
        member_privacy_overrides: draft.memberPrivacyOverrides,
        presence_visibility: draft.presenceVisibility,
        redact_member_ips: draft.redactMemberIPs,
        redact_member_emails: draft.redactMemberEmails,
        redact_member_locations: draft.redactMemberLocations,
        redact_member_terminal: draft.redactMemberTerminal,
        redact_member_apps: draft.redactMemberApps,
        privacy_unmask_critical: draft.unmaskCritical,
        honour_audit_hiding: draft.honourAuditHiding,
        org_quiet_hours: quietHours,
        org_quiet_days: draft.orgQuietDays,
      });
      notifySuccess('Privacy policy saved', 'The rules now apply to every member.');
    } catch (saveError) {
      notifyError('Could not save the privacy policy', describeError(saveError));
    }
  };

  return (
    <div className={styles.tab}>
      {readOnly ? (
        <InfoBox title="Read only">You can see the rules this organisation applies to its members.</InfoBox>
      ) : null}

      <SettingsGroup title="Member visibility">
        <SettingRow
          label="Allow member privacy overrides"
          description="When on, a member may hide their IP, last seen time and audit attribution. When off, those fields follow the rules below."
        >
          <Switch
            checked={draft.memberPrivacyOverrides}
            disabled={readOnly || isSaving}
            onChange={(event) =>
              setDraft((current) => ({
                ...current,
                memberPrivacyOverrides: event.target.checked,
              }))
            }
            aria-label="Allow member privacy overrides"
          />
        </SettingRow>
        <SettingRow
          label="Presence visibility"
          description="Everyone honours member settings. Administrators only hides last seen and active status from every non-admin, whatever the member chose."
        >
          <Combobox
            options={PRESENCE_OPTIONS}
            value={draft.presenceVisibility}
            disabled={readOnly || isSaving}
            onChange={(next) => {
              if (next === 'everyone' || next === 'admins') {
                setDraft((current) => ({ ...current, presenceVisibility: next }));
              }
            }}
            aria-label="Presence visibility"
          />
        </SettingRow>
      </SettingsGroup>

      <SettingsGroup title="Redaction">
        <SettingRow
          label="Redact member IP addresses"
          description="Non-admin readers never see another member's IP address in audit or session views."
        >
          <Switch
            checked={draft.redactMemberIPs}
            disabled={readOnly || isSaving}
            onChange={(event) =>
              setDraft((current) => ({ ...current, redactMemberIPs: event.target.checked }))
            }
            aria-label="Redact member IP addresses"
          />
        </SettingRow>
        <SettingRow
          label="Redact member email addresses"
          description="Non-admin readers never see another member's email address in the member directory."
        >
          <Switch
            checked={draft.redactMemberEmails}
            disabled={readOnly || isSaving}
            onChange={(event) =>
              setDraft((current) => ({ ...current, redactMemberEmails: event.target.checked }))
            }
            aria-label="Redact member email addresses"
          />
        </SettingRow>
        <SettingRow
          label="Redact member locations"
          description="Non-admin readers never see another member's geolocation, Wi-Fi identity or public IP in telemetry views."
        >
          <Switch
            checked={draft.redactMemberLocations}
            disabled={readOnly || isSaving}
            onChange={(event) =>
              setDraft((current) => ({ ...current, redactMemberLocations: event.target.checked }))
            }
            aria-label="Redact member locations"
          />
        </SettingRow>
        <SettingRow
          label="Redact member terminal data"
          description="Non-admin readers never see another member's command history, terminal sessions or recordings."
        >
          <Switch
            checked={draft.redactMemberTerminal}
            disabled={readOnly || isSaving}
            onChange={(event) =>
              setDraft((current) => ({ ...current, redactMemberTerminal: event.target.checked }))
            }
            aria-label="Redact member terminal data"
          />
        </SettingRow>
        <SettingRow
          label="Redact member app data"
          description="Non-admin readers never see another member's installed-app inventory, app logs or per-app activity."
        >
          <Switch
            checked={draft.redactMemberApps}
            disabled={readOnly || isSaving}
            onChange={(event) =>
              setDraft((current) => ({ ...current, redactMemberApps: event.target.checked }))
            }
            aria-label="Redact member app data"
          />
        </SettingRow>
        <SettingRow
          label="Honour audit hiding"
          description="When a member hides their actions, non-admin audit readers see a stable pseudonym. Administrators still see the actor."
        >
          <Switch
            checked={draft.honourAuditHiding}
            disabled={readOnly || isSaving}
            onChange={(event) =>
              setDraft((current) => ({ ...current, honourAuditHiding: event.target.checked }))
            }
            aria-label="Honour audit hiding"
          />
        </SettingRow>
      </SettingsGroup>

      <SettingsGroup title="Access transparency">
        <SettingRow
          label="Unmask notice bypasses quiet hours"
          description="When on, the notice that an administrator opened a member's personal device is critical and ignores member and organisation quiet hours."
        >
          <Switch
            checked={draft.unmaskCritical}
            disabled={readOnly || isSaving}
            onChange={(event) =>
              setDraft((current) => ({ ...current, unmaskCritical: event.target.checked }))
            }
            aria-label="Unmask notice bypasses quiet hours"
          />
        </SettingRow>
      </SettingsGroup>

      <SettingsGroup title="Organisation quiet hours">
        <SettingRow
          label="Quiet window"
          description="A local HH:MM-HH:MM window. Non-critical notifications are held during it. Leave empty to disable. Critical alerts always arrive."
        >
          <Input
            value={draft.orgQuietHours}
            disabled={readOnly || isSaving}
            placeholder="22:00-06:00"
            invalid={!quietHoursValid}
            onChange={(event) =>
              setDraft((current) => ({ ...current, orgQuietHours: event.target.value }))
            }
            aria-label="Quiet window"
          />
        </SettingRow>
        {!quietHoursValid ? (
          <Text variant="sm" color="error">
            Use a 24-hour window such as 22:00-06:00, or leave it empty.
          </Text>
        ) : null}
        <SettingRow label="Quiet days" description="Leave every day unchecked to apply every day.">
          <div className={styles.days}>
            {DAYS.map((day) => (
              <Checkbox
                key={day.value}
                label={day.label}
                checked={draft.orgQuietDays.includes(day.value)}
                disabled={readOnly || isSaving}
                onChange={(event) => toggleDay(day.value, event.target.checked)}
              />
            ))}
          </div>
        </SettingRow>
      </SettingsGroup>

      {!readOnly ? (
        <div className={styles.actions}>
          <Button
            variant="primary"
            onClick={() => void onSave()}
            loading={isSaving}
            disabled={isSaving || !quietHoursValid}
          >
            Save changes
          </Button>
        </div>
      ) : null}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  tab: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(3) }),
  days: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(1.5), justifyContent: 'flex-end' }),
  actions: css({ display: 'flex', justifyContent: 'flex-end' }),
});
