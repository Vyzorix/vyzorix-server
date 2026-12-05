import { css } from '@emotion/css';
import {
  Button,
  Checkbox,
  Combobox,
  Field,
  InfoBox,
  Input,
  Modal,
  Switch,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useEffect, useState } from 'react';
import {
  useCreateContactPoint,
  useUpdateContactPoint,
  type ContactPoint,
  type ContactPointChannel,
  type ContactPointRequest,
} from '@/hooks/notifications/use-contact-points';
import {
  channelDisabledHint,
  useChannelAvailability,
} from '@/hooks/notifications/use-channel-availability';
import { useProviderMembers } from '@/hooks/notifications/use-provider-connections';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';

const CHANNEL_OPTIONS: { value: ContactPointChannel; label: string }[] = [
  { value: 'email', label: 'Email' },
  { value: 'webhook', label: 'Webhook' },
  { value: 'slack', label: 'Slack' },
  { value: 'pagerduty', label: 'PagerDuty' },
  { value: 'opsgenie', label: 'Opsgenie' },
];

const CONFIG_KEY: Record<ContactPointChannel, string> = {
  email: 'to',
  webhook: 'url',
  slack: 'webhook',
  pagerduty: 'members',
  opsgenie: 'members',
};

const CONFIG_LABEL: Record<ContactPointChannel, string> = {
  email: 'Email address',
  webhook: 'Webhook URL',
  slack: 'Slack webhook URL',
  pagerduty: 'Members',
  opsgenie: 'Members',
};

const SECRET_LABEL: Record<ContactPointChannel, string> = {
  email: 'Secret (optional)',
  webhook: 'Secret (optional)',
  slack: 'Secret (optional)',
  pagerduty: 'Integration key',
  opsgenie: 'API key',
};

const NEEDS_TARGET: Record<ContactPointChannel, boolean> = {
  email: true,
  webhook: true,
  slack: true,
  pagerduty: false,
  opsgenie: false,
};

const NEEDS_MEMBERS: Record<ContactPointChannel, boolean> = {
  email: false,
  webhook: false,
  slack: false,
  pagerduty: true,
  opsgenie: true,
};

function parseMembers(raw?: string): string[] {
  if (!raw) return [];
  try {
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.filter((item): item is string => typeof item === 'string') : [];
  } catch {
    return [];
  }
}

export interface ContactPointFormProps {
  isOpen: boolean;
  point?: ContactPoint;
  onClose: () => void;
  onSaved?: () => void;
}

export function ContactPointForm({ isOpen, point, onClose, onSaved }: ContactPointFormProps) {
  const styles = useStyles2(getStyles);
  const create = useCreateContactPoint();
  const update = useUpdateContactPoint();
  const availability = useChannelAvailability();
  const [name, setName] = useState('');
  const [channel, setChannel] = useState<ContactPointChannel>('email');
  const [configValue, setConfigValue] = useState('');
  const [secret, setSecret] = useState('');
  const [memberIds, setMemberIds] = useState<string[]>([]);
  const [templateId, setTemplateId] = useState('');
  const [enabled, setEnabled] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const providerMembers = useProviderMembers(NEEDS_MEMBERS[channel] ? channel : undefined);

  useEffect(() => {
    if (!isOpen) return;
    setError(null);
    setName(point?.name ?? '');
    setChannel((point?.channel as ContactPointChannel) ?? 'email');
    setConfigValue(point?.config?.[CONFIG_KEY[(point?.channel as ContactPointChannel) ?? 'email']] ?? '');
    setMemberIds(parseMembers(point?.config?.['members']));
    setSecret('');
    setTemplateId(point?.template_id ?? '');
    setEnabled(point?.enabled ?? true);
  }, [isOpen, point]);

  const submit = async () => {
    setError(null);
    if (!name.trim()) {
      setError('Name is required.');
      return;
    }
    if (NEEDS_TARGET[channel] && !configValue.trim()) {
      setError(`${CONFIG_LABEL[channel]} is required.`);
      return;
    }
    if (NEEDS_MEMBERS[channel] && memberIds.length === 0) {
      setError('Select at least one member who has connected this provider.');
      return;
    }
    const secretMissing = !secret && (point?.channel !== channel || !point?.id);
    if (!NEEDS_TARGET[channel] && !NEEDS_MEMBERS[channel] && secretMissing) {
      setError(`${CONFIG_LABEL[channel]} is required.`);
      return;
    }

    const request: ContactPointRequest = {
      name: name.trim(),
      channel,
      config: NEEDS_MEMBERS[channel]
        ? { members: JSON.stringify(memberIds) }
        : NEEDS_TARGET[channel]
          ? { [CONFIG_KEY[channel]]: configValue.trim() }
          : {},
      secret: NEEDS_MEMBERS[channel] ? undefined : secret || undefined,
      template_id: templateId.trim(),
      enabled,
    };

    try {
      if (point?.id) {
        await update.mutateAsync({ id: point.id, data: request });
        notifySuccess('Contact point updated', name);
      } else {
        await create.mutateAsync({ data: request });
        notifySuccess('Contact point created', name);
      }
      onSaved?.();
      onClose();
    } catch (err) {
      const message = describeError(err);
      setError(message);
      notifyError('Could not save the contact point', message);
    }
  };

  const channelHint = channelDisabledHint(availability, channel);

  return (
    <Modal
      title={point ? 'Edit contact point' : 'New contact point'}
      isOpen={isOpen}
      onDismiss={onClose}
      width={560}
    >
      <div className={styles.stack}>
        <Field label="Name" required>
          <Input value={name} onChange={(event) => setName(event.target.value)} />
        </Field>

        <Field label="Channel">
          <Combobox
            options={CHANNEL_OPTIONS}
            value={channel}
            onChange={(next) => {
              const selected = (next as ContactPointChannel) ?? 'email';
              setChannel(selected);
              setConfigValue(point?.config?.[CONFIG_KEY[selected]] ?? '');
              setMemberIds(
                point?.channel === selected ? parseMembers(point?.config?.['members']) : [],
              );
            }}
            aria-label="Channel"
          />
        </Field>

        {channelHint ? (
          <InfoBox title={`${CHANNEL_OPTIONS.find((option) => option.value === channel)?.label ?? channel} delivery is unavailable`}>
            You can save this contact point, but it cannot deliver until the server can send through
            this channel: {channelHint}.
          </InfoBox>
        ) : null}

        {NEEDS_TARGET[channel] ? (
          <Field label={CONFIG_LABEL[channel]} required>
            <Input value={configValue} onChange={(event) => setConfigValue(event.target.value)} />
          </Field>
        ) : null}

        {NEEDS_MEMBERS[channel] ? (
          <div className={styles.members}>
            <span className={styles.memberLabel}>Members</span>
            <span className={styles.memberHint}>
              Only members who have connected {channel === 'pagerduty' ? 'PagerDuty' : 'Opsgenie'} can
              receive this channel.
            </span>
            {(providerMembers.data?.members ?? []).length === 0 ? (
              <InfoBox title="No connected members yet">
                A member must connect {channel === 'pagerduty' ? 'PagerDuty' : 'Opsgenie'} in Profile →
                Notifications before they can be selected here.
              </InfoBox>
            ) : (
              <div className={styles.memberList}>
                {(providerMembers.data?.members ?? []).map((member) => (
                  <Checkbox
                    key={member.user_id}
                    label={member.label || member.user_id || 'Member'}
                    checked={memberIds.includes(member.user_id ?? '')}
                    onChange={(event) =>
                      setMemberIds((current) =>
                        event.target.checked
                          ? [...new Set([...current, member.user_id ?? ''])]
                          : current.filter((id) => id !== member.user_id),
                      )
                    }
                  />
                ))}
              </div>
            )}
          </div>
        ) : null}

        {!NEEDS_MEMBERS[channel] ? (
        <Field
          label={SECRET_LABEL[channel]}
          required={!NEEDS_TARGET[channel] && (!point?.id || point?.channel !== channel)}
          description={
            !NEEDS_TARGET[channel]
              ? point
                ? `Leave empty to keep the stored ${CONFIG_LABEL[channel].toLowerCase()}. It can never be read back.`
                : `${CONFIG_LABEL[channel]} is stored write-only and never read back.`
              : point
                ? 'Leave empty to keep the stored secret. It can never be read back.'
                : 'Optional. Stored encrypted and never read back.'
          }
        >
          <Input
            type="password"
            value={secret}
            onChange={(event) => setSecret(event.target.value)}
            autoComplete="new-password"
          />
        </Field>
        ) : null}

        <Field label="Template ID" description="Optional template used to format the message.">
          <Input value={templateId} onChange={(event) => setTemplateId(event.target.value)} />
        </Field>

        <Switch
          label="Enabled"
          checked={enabled}
          onChange={(event) => setEnabled(event.target.checked)}
        />

        {error ? <p className={styles.error}>{error}</p> : null}

        <div className={styles.actions}>
          <Button variant="secondary" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="primary"
            size="sm"
            loading={create.isPending || update.isPending}
            onClick={() => void submit()}
          >
            {point ? 'Save contact point' : 'Create contact point'}
          </Button>
        </div>
      </div>
    </Modal>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  actions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1) }),
  error: css({ margin: 0, color: 'var(--vyzorix-color-error, #e5484d)', fontSize: theme.typography.sm.fontSize }),
  members: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.5) }),
  memberLabel: css({
    color: theme.colors.text.primary,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  memberHint: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  memberList: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(1.5) }),
});
