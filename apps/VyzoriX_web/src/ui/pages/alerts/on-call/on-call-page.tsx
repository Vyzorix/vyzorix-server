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
import { useState } from 'react';
import {
  useDeleteEscalationPolicy,
  useDeleteOnCallSchedule,
  useEscalationPolicies,
  useOnCallSchedules,
  type EscalationPolicy,
  type OnCallSchedule,
} from '@/hooks/alerts';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { PermissionAction } from '@/ui/components/shared/permission-action';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { OnCallScheduleForm } from './on-call-schedule-form';
import { EscalationPolicyForm } from './escalation-policy-form';

export function OnCallPage() {
  const styles = useStyles2(getStyles);
  const schedules = useOnCallSchedules();
  const policies = useEscalationPolicies();
  const removeSchedule = useDeleteOnCallSchedule();
  const removePolicy = useDeleteEscalationPolicy();
  const [scheduleForm, setScheduleForm] = useState<{ open: boolean; schedule?: OnCallSchedule }>({
    open: false,
  });
  const [policyForm, setPolicyForm] = useState<{ open: boolean; policy?: EscalationPolicy }>({
    open: false,
  });
  const [pendingSchedule, setPendingSchedule] = useState<OnCallSchedule | null>(null);
  const [pendingPolicy, setPendingPolicy] = useState<EscalationPolicy | null>(null);

  const now = Date.now();
  const scheduleList = schedules.data?.schedules ?? [];
  const policyList = policies.data?.policies ?? [];
  if (schedules.isLoading || policies.isLoading) {
    return <LoadingPlaceholder text="Loading on-call configuration…" />;
  }
  if (schedules.isError) {
    return (
      <ApiErrorSurface
        title="Could not load on-call schedules"
        error={schedules.error}
        onRetry={() => void schedules.refetch()}
      />
    );
  }
  if (policies.isError) {
    return (
      <ApiErrorSurface
        title="Could not load escalation policies"
        error={policies.error}
        onRetry={() => void policies.refetch()}
      />
    );
  }

  const deleteSchedule = async () => {
    if (!pendingSchedule?.id) return;
    try {
      await removeSchedule.mutateAsync({ id: pendingSchedule.id });
      notifySuccess('On-call schedule deleted', pendingSchedule.name);
      setPendingSchedule(null);
    } catch (err) {
      notifyError('Could not delete the schedule', describeError(err));
    }
  };

  const deletePolicy = async () => {
    if (!pendingPolicy?.id) return;
    try {
      await removePolicy.mutateAsync({ id: pendingPolicy.id });
      notifySuccess('Escalation policy deleted', pendingPolicy.name);
      setPendingPolicy(null);
    } catch (err) {
      notifyError('Could not delete the policy', describeError(err));
    }
  };

  return (
    <div className={styles.stack}>
      <InfoBox title="How paging works">
        A routing policy can point at an escalation policy. The first step is sent immediately; later
        steps fire after their delay, and an on-call step pages whoever is on shift right now.
      </InfoBox>

      <section className={styles.section}>
        <div className={styles.sectionHead}>
          <h3 className={styles.sectionTitle}>On-call schedules</h3>
          <PermissionAction action="alerts.write">
            <Button
              variant="primary"
              size="sm"
              onClick={() => setScheduleForm({ open: true, schedule: undefined })}
            >
              New schedule
            </Button>
          </PermissionAction>
        </div>

        {scheduleList.length === 0 ? (
          <EmptySurface
            illustration="activity"
            title="No on-call schedules yet."
            detail="Add shifts so an escalation step can page the person who is on call."
          />
        ) : (
          <div className={styles.list}>
            {scheduleList.map((schedule) => {
              const current = (schedule.shifts ?? []).find(
                (shift) =>
                  (shift.starts_at ?? 0) <= now && now < (shift.ends_at ?? 0),
              );
              return (
                <div key={schedule.id} className={styles.card}>
                  <div className={styles.info}>
                    <div className={styles.nameRow}>
                      <span className={styles.name}>{schedule.name || schedule.id}</span>
                      {schedule.enabled ? (
                        <Tag name="enabled" colorIndex={1} />
                      ) : (
                        <Tag name="disabled" colorIndex={2} />
                      )}
                      {schedule.timezone ? <Tag name={schedule.timezone} /> : null}
                    </div>
                    <span className={styles.meta}>
                      {current
                        ? `On call: ${current.user_name || current.user_email || current.user_id} until ${formatDateTime(current.ends_at)}`
                        : 'Nobody is on call right now.'}
                    </span>
                    <span className={styles.meta}>{(schedule.shifts ?? []).length} shifts</span>
                  </div>
                  <div className={styles.actions}>
                    <PermissionAction action="alerts.write">
                      <Button
                        variant="secondary"
                        size="sm"
                        onClick={() => setScheduleForm({ open: true, schedule })}
                      >
                        Edit
                      </Button>
                    </PermissionAction>
                    <PermissionAction action="alerts.write">
                      <Button
                        variant="destructive"
                        size="sm"
                        onClick={() => setPendingSchedule(schedule)}
                      >
                        Delete
                      </Button>
                    </PermissionAction>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>

      <section className={styles.section}>
        <div className={styles.sectionHead}>
          <h3 className={styles.sectionTitle}>Escalation policies</h3>
          <PermissionAction action="alerts.write">
            <Button
              variant="primary"
              size="sm"
              onClick={() => setPolicyForm({ open: true, policy: undefined })}
            >
              New policy
            </Button>
          </PermissionAction>
        </div>

        {policyList.length === 0 ? (
          <EmptySurface
            illustration="activity"
            title="No escalation policies yet."
            detail="A chain sends the alert to the first step, then escalates after each delay."
          />
        ) : (
          <div className={styles.list}>
            {policyList.map((policy) => (
              <div key={policy.id} className={styles.card}>
                <div className={styles.info}>
                  <div className={styles.nameRow}>
                    <span className={styles.name}>{policy.name || policy.id}</span>
                    {policy.enabled ? (
                      <Tag name="enabled" colorIndex={1} />
                    ) : (
                      <Tag name="disabled" colorIndex={2} />
                    )}
                  </div>
                  <span className={styles.meta}>
                    {(policy.steps ?? []).length} steps ·{' '}
                    {(policy.steps ?? [])
                      .map((step) => {
                        const schedule = step.schedule_id
                          ? scheduleList.find((item) => item.id === step.schedule_id)?.name
                          : undefined;
                        const pointCount = step.contact_point_ids?.length ?? 0;
                        const targets = [
                          pointCount > 0 ? `${pointCount} contact points` : undefined,
                          schedule ? `on-call ${schedule}` : undefined,
                        ].filter(Boolean);
                        return `${step.delay_seconds ?? 0}s → ${targets.join(' + ')}`;
                      })
                      .join(' · ')}
                  </span>
                </div>
                <div className={styles.actions}>
                  <PermissionAction action="alerts.write">
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => setPolicyForm({ open: true, policy })}
                    >
                      Edit
                    </Button>
                  </PermissionAction>
                  <PermissionAction action="alerts.write">
                    <Button
                      variant="destructive"
                      size="sm"
                      onClick={() => setPendingPolicy(policy)}
                    >
                      Delete
                    </Button>
                  </PermissionAction>
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      <OnCallScheduleForm
        isOpen={scheduleForm.open}
        schedule={scheduleForm.schedule}
        onClose={() => setScheduleForm({ open: false })}
        onSaved={() => void schedules.refetch()}
      />
      <EscalationPolicyForm
        isOpen={policyForm.open}
        policy={policyForm.policy}
        onClose={() => setPolicyForm({ open: false })}
        onSaved={() => void policies.refetch()}
      />

      <ConfirmModal
        isOpen={pendingSchedule !== null}
        title="Delete this on-call schedule?"
        destructive
        body={<p style={{ margin: 0 }}>Escalation steps that reference it will page nobody.</p>}
        confirmText="Delete schedule"
        isConfirming={removeSchedule.isPending}
        onConfirm={() => void deleteSchedule()}
        onDismiss={() => setPendingSchedule(null)}
      />
      <ConfirmModal
        isOpen={pendingPolicy !== null}
        title="Delete this escalation policy?"
        destructive
        body={<p style={{ margin: 0 }}>Routing policies that reference it will stop escalating.</p>}
        confirmText="Delete policy"
        isConfirming={removePolicy.isPending}
        onConfirm={() => void deletePolicy()}
        onDismiss={() => setPendingPolicy(null)}
      />
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  section: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  sectionHead: css({ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: theme.spacing(1) }),
  sectionTitle: css({
    margin: 0,
    fontSize: theme.typography.h6.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  list: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  card: css({
    display: 'flex',
    alignItems: 'flex-start',
    gap: theme.spacing(2),
    padding: theme.spacing(2),
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.primary,
  }),
  info: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 0, marginRight: 'auto' }),
  nameRow: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(0.5), flexWrap: 'wrap' }),
  name: css({ fontWeight: theme.typography.fontWeightMedium, color: theme.colors.text.primary }),
  meta: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  actions: css({ display: 'flex', gap: theme.spacing(0.5), flexWrap: 'wrap' }),
});
