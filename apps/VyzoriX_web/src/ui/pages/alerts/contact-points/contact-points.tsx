import { css } from '@emotion/css';
import {
  Button,
  ConfirmModal,
  InfoBox,
  LoadingPlaceholder,
  Tag,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useMemo, useState } from 'react';
import {
  useContactPoints,
  useDeleteContactPoint,
  useTestContactPoint,
  type ContactPoint,
} from '@/hooks/notifications/use-contact-points';
import {
  channelDisabledHint,
  useChannelAvailability,
  type NotificationChannel,
} from '@/hooks/notifications/use-channel-availability';
import { useNotificationPolicies } from '@/hooks/alerts';
import { describeError } from '@/lib/error';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { PermissionAction } from '@/ui/components/shared/permission-action';
import { ContactPointForm } from '../components/contact-point-form';

const CHANNEL_KEY: Record<string, string> = {
  email: 'to',
  webhook: 'url',
  slack: 'webhook',
  pagerduty: 'members',
  opsgenie: 'members',
};

function memberCount(raw?: string): number {
  if (!raw) return 0;
  try {
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.filter((item) => typeof item === 'string').length : 0;
  } catch {
    return 0;
  }
}

export interface ContactPointsProps {
  onOpenRouting?: () => void;
}

export function ContactPoints({ onOpenRouting }: ContactPointsProps) {
  const styles = useStyles2(getStyles);
  const query = useContactPoints();
  const policies = useNotificationPolicies();
  const remove = useDeleteContactPoint();
  const test = useTestContactPoint();
  const availability = useChannelAvailability();
  const [testResults, setTestResults] = useState<Record<string, { ok: boolean; message: string }>>({});
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<ContactPoint | undefined>();
  const [pendingDelete, setPendingDelete] = useState<ContactPoint | null>(null);

  const points = query.data?.contact_points ?? [];
  const policyCount = useMemo(() => {
    const counts = new Map<string, number>();
    for (const policy of policies.data?.policies ?? []) {
      for (const id of policy.contact_point_ids ?? []) {
        counts.set(id, (counts.get(id) ?? 0) + 1);
      }
    }
    return counts;
  }, [policies.data?.policies]);

  if (query.isLoading) return <LoadingPlaceholder text="Loading contact points…" />;

  if (query.isError) {
    return (
      <ApiErrorSurface
        title="Could not load contact points"
        error={query.error}
        onRetry={() => void query.refetch()}
      />
    );
  }

  const unavailableChannels = (['email', 'webhook', 'slack', 'pagerduty', 'opsgenie'] as NotificationChannel[]).filter(
    (channel) => !availability.isAvailable(channel),
  );

  const openCreate = () => {
    setEditing(undefined);
    setFormOpen(true);
  };

  const openEdit = (point: ContactPoint) => {
    setEditing(point);
    setFormOpen(true);
  };

  const confirmDelete = async () => {
    if (!pendingDelete?.id) return;
    try {
      await remove.mutateAsync({ id: pendingDelete.id });
      notifySuccess('Contact point deleted', pendingDelete.name);
      setPendingDelete(null);
    } catch (err) {
      notifyError('Could not delete the contact point', describeError(err));
    }
  };

  const sendTest = async (point: ContactPoint) => {
    if (!point.id) return;
    try {
      const result = await test.mutateAsync({ id: point.id });
      const sent = result.sent === true;
      const message = sent ? 'Test sent' : 'Test was not delivered';
      setTestResults((current) => ({ ...current, [point.id!]: { ok: sent, message } }));
      if (sent) {
        notifySuccess('Test sent', point.name);
      } else {
        notifyError('Test was not delivered', point.name);
      }
    } catch (err) {
      const message = describeError(err);
      setTestResults((current) => ({ ...current, [point.id!]: { ok: false, message } }));
      notifyError('Could not send the test', message);
    } finally {
      void query.refetch();
    }
  };

  return (
    <div className={styles.stack}>
      {unavailableChannels.length > 0 ? (
        <InfoBox title="Some delivery channels are unavailable">
          {unavailableChannels
            .map(
              (channel) =>
                `${channel}: ${availability.reasonFor(channel) ?? 'not configured on this server'}.`,
            )
            .join(' ')}{' '}
          Contact points for these channels can still be saved, but tests are disabled until the
          server can deliver through them.
        </InfoBox>
      ) : null}

      <div className={styles.toolbar}>
        <span className={styles.count}>{points.length} contact points</span>
        {onOpenRouting ? (
          <Button variant="secondary" size="sm" onClick={onOpenRouting}>
            Routing policies
          </Button>
        ) : null}
        <PermissionAction action="settings.write">
          <Button variant="primary" size="sm" onClick={openCreate}>
            New contact point
          </Button>
        </PermissionAction>
      </div>

      {points.length === 0 ? (
        <EmptySurface
          illustration="notificationEmpty"
          title="No contact points yet."
          detail="Add an email, webhook or Slack destination so firing alerts have somewhere to go."
          actions={
            <PermissionAction action="settings.write">
              <Button variant="primary" size="sm" onClick={openCreate}>
                Add the first contact point
              </Button>
            </PermissionAction>
          }
        />
      ) : (
        <div className={styles.list}>
          {points.map((point) => {
            const key = CHANNEL_KEY[point.channel ?? ''] ?? '';
            const rawTarget = key ? point.config?.[key] : undefined;
            const target =
              key === 'members'
                ? `${memberCount(rawTarget)} members`
                : rawTarget || undefined;
            const testDisabledHint = channelDisabledHint(availability, point.channel ?? '');
            return (
              <div key={point.id} className={styles.card}>
                <div className={styles.info}>
                  <div className={styles.nameRow}>
                    <span className={styles.name}>{point.name}</span>
                    <Tag name={point.channel ?? 'unknown'} />
                    {point.enabled ? <Tag name="enabled" colorIndex={1} /> : <Tag name="disabled" colorIndex={2} />}
                    {point.secret ? <Tag name="secret set" colorIndex={4} /> : null}
                  </div>
                  <span className={styles.target}>{target || '—'}</span>
                  {point.template_id ? (
                    <span className={styles.meta}>Template: {point.template_id}</span>
                  ) : null}
                  {point.last_delivery_status ? (
                    <span className={styles.meta}>
                      Last delivery: {point.last_delivery_status}
                      {point.last_delivery_at ? ` · ${formatDateTime(point.last_delivery_at)}` : ''}
                      {point.last_delivery_error ? ` · ${point.last_delivery_error}` : ''}
                    </span>
                  ) : null}
                  {point.id && testResults[point.id] ? (
                    <span className={styles.meta}>
                      This test: {testResults[point.id]!.message}
                    </span>
                  ) : null}
                  {point.id && (policyCount.get(point.id) ?? 0) > 0 ? (
                    <span className={styles.meta}>
                      Used by {policyCount.get(point.id)} routing{' '}
                      {policyCount.get(point.id) === 1 ? 'policy' : 'policies'}
                      {onOpenRouting ? (
                        <>
                          {' '}
                          <Button variant="secondary" size="sm" onClick={onOpenRouting}>
                            Routing
                          </Button>
                        </>
                      ) : null}
                    </span>
                  ) : null}
                </div>
                <div className={styles.actions}>
                  <PermissionAction action="settings.write">
                    <Button
                      variant="secondary"
                      size="sm"
                      loading={test.isPending}
                      disabled={Boolean(testDisabledHint)}
                      title={testDisabledHint}
                      onClick={() => void sendTest(point)}
                    >
                      Test
                    </Button>
                  </PermissionAction>
                  <PermissionAction action="settings.write">
                    <Button variant="secondary" size="sm" onClick={() => openEdit(point)}>
                      Edit
                    </Button>
                  </PermissionAction>
                  <PermissionAction action="settings.write">
                    <Button variant="destructive" size="sm" onClick={() => setPendingDelete(point)}>
                      Delete
                    </Button>
                  </PermissionAction>
                </div>
              </div>
            );
          })}
        </div>
      )}

      <ContactPointForm
        isOpen={formOpen}
        point={editing}
        onClose={() => setFormOpen(false)}
        onSaved={() => void query.refetch()}
      />

      <ConfirmModal
        isOpen={pendingDelete !== null}
        title="Delete this contact point?"
        destructive
        body={<p style={{ margin: 0 }}>Firing alerts will stop using this destination.</p>}
        confirmText="Delete contact point"
        isConfirming={remove.isPending}
        onConfirm={() => void confirmDelete()}
        onDismiss={() => setPendingDelete(null)}
      />
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  toolbar: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
  count: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize, marginRight: 'auto' }),
  list: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  card: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(2),
    padding: theme.spacing(2),
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.primary,
  }),
  info: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 0, marginRight: 'auto' }),
  nameRow: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(0.5), flexWrap: 'wrap' }),
  name: css({ fontWeight: theme.typography.fontWeightMedium, color: theme.colors.text.primary }),
  target: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize, overflowWrap: 'anywhere' }),
  meta: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  actions: css({ display: 'flex', gap: theme.spacing(0.5), flexWrap: 'wrap' }),
});
