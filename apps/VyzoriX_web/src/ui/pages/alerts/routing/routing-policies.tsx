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
  useAlertRules,
  useDeleteNotificationPolicy,
  useNotificationPolicies,
  type NotificationPolicy,
} from '@/hooks/alerts';
import { useContactPoints } from '@/hooks/notifications/use-contact-points';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { PermissionAction } from '@/ui/components/shared/permission-action';
import { KeyValueFacts } from '../components/key-value-facts';
import { AlertSeverityBadge } from '../components/alert-severity-badge';
import { PolicyForm } from './policy-form';

export function RoutingPolicies() {
  const styles = useStyles2(getStyles);
  const query = useNotificationPolicies();
  const contactPoints = useContactPoints();
  const rules = useAlertRules();
  const remove = useDeleteNotificationPolicy();
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<NotificationPolicy | undefined>();
  const [pendingDelete, setPendingDelete] = useState<NotificationPolicy | null>(null);

  const pointNames = useMemo(() => {
    const map = new Map<string, string>();
    for (const point of contactPoints.data?.contact_points ?? []) {
      map.set(point.id ?? '', point.name ?? point.id ?? '');
    }
    return map;
  }, [contactPoints.data?.contact_points]);

  const ruleNames = useMemo(() => {
    const map = new Map<string, string>();
    for (const rule of rules.data?.rules ?? []) {
      map.set(rule.id ?? '', rule.name || rule.id || '');
    }
    return map;
  }, [rules.data?.rules]);

  if (query.isLoading) return <LoadingPlaceholder text="Loading routing policies…" />;

  if (query.isError) {
    return (
      <ApiErrorSurface
        title="Could not load routing policies"
        error={query.error}
        onRetry={() => void query.refetch()}
      />
    );
  }

  const policies = query.data?.policies ?? [];

  const openCreate = () => {
    setEditing(undefined);
    setFormOpen(true);
  };

  const openEdit = (policy: NotificationPolicy) => {
    setEditing(policy);
    setFormOpen(true);
  };

  const confirmDelete = async () => {
    if (!pendingDelete?.id) return;
    try {
      await remove.mutateAsync({ id: pendingDelete.id });
      notifySuccess('Routing policy deleted', pendingDelete.name);
      setPendingDelete(null);
    } catch (err) {
      notifyError('Could not delete the routing policy', describeError(err));
    }
  };

  return (
    <div className={styles.stack}>
      <InfoBox title="How routing works">
        Policies are evaluated in order and the first match wins. If any policy is enabled and none
        matches, the notification is dropped. Add a policy with no matchers at the end as a catch-all
        to keep the previous send-to-everyone behaviour.
      </InfoBox>

      <div className={styles.toolbar}>
        <span className={styles.count}>{policies.length} routing policies</span>
        <PermissionAction action="settings.write">
          <Button variant="primary" size="sm" onClick={openCreate}>
            New policy
          </Button>
        </PermissionAction>
      </div>

      {policies.length === 0 ? (
        <EmptySurface
          illustration="notificationEmpty"
          title="No routing policies yet."
          detail="Without policies every enabled contact point receives every alert. Add a policy to send critical alerts to one destination and warnings to another."
          actions={
            <PermissionAction action="settings.write">
              <Button variant="primary" size="sm" onClick={openCreate}>
                Add the first policy
              </Button>
            </PermissionAction>
          }
        />
      ) : (
        <div className={styles.list}>
          {policies.map((policy) => (
            <div key={policy.id} className={styles.card}>
              <div className={styles.info}>
                <div className={styles.nameRow}>
                  <span className={styles.name}>{policy.name || policy.id}</span>
                  <Tag name={`order ${policy.order ?? 0}`} />
                  {policy.enabled ? (
                    <Tag name="enabled" colorIndex={1} />
                  ) : (
                    <Tag name="disabled" colorIndex={2} />
                  )}
                </div>

                <div className={styles.matchers}>
                  <span className={styles.matchLabel}>Rule</span>
                  <span className={styles.matchValue}>
                    {policy.rule_id ? ruleNames.get(policy.rule_id) ?? policy.rule_id : 'Any rule'}
                  </span>
                </div>
                <div className={styles.matchers}>
                  <span className={styles.matchLabel}>Severity</span>
                  {(policy.severities ?? []).length === 0 ? (
                    <span className={styles.matchValue}>Any severity</span>
                  ) : (
                    (policy.severities ?? []).map((severity) => (
                      <AlertSeverityBadge key={severity} severity={severity} />
                    ))
                  )}
                </div>
                <div className={styles.matchers}>
                  <span className={styles.matchLabel}>Labels</span>
                  <KeyValueFacts values={policy.match_labels} empty="Any label set" />
                </div>
                <div className={styles.matchers}>
                  <span className={styles.matchLabel}>Deliver to</span>
                  <span className={styles.matchValue}>
                    {(policy.contact_point_ids ?? []).length === 0
                      ? 'No destinations'
                      : (policy.contact_point_ids ?? [])
                          .map((id) => pointNames.get(id) ?? id)
                          .join(', ')}
                  </span>
                </div>
              </div>

              <div className={styles.actions}>
                <PermissionAction action="settings.write">
                  <Button variant="secondary" size="sm" onClick={() => openEdit(policy)}>
                    Edit
                  </Button>
                </PermissionAction>
                <PermissionAction action="settings.write">
                  <Button variant="destructive" size="sm" onClick={() => setPendingDelete(policy)}>
                    Delete
                  </Button>
                </PermissionAction>
              </div>
            </div>
          ))}
        </div>
      )}

      <PolicyForm
        isOpen={formOpen}
        policy={editing}
        onClose={() => setFormOpen(false)}
        onSaved={() => void query.refetch()}
      />

      <ConfirmModal
        isOpen={pendingDelete !== null}
        title="Delete this routing policy?"
        destructive
        body={<p style={{ margin: 0 }}>Alerts that matched this policy will fall through to the next one.</p>}
        confirmText="Delete policy"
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
  count: css({
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    marginRight: 'auto',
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
  info: css({ display: 'flex', flexDirection: 'column', gap: 4, minWidth: 0, marginRight: 'auto' }),
  nameRow: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(0.5), flexWrap: 'wrap' }),
  name: css({ fontWeight: theme.typography.fontWeightMedium, color: theme.colors.text.primary }),
  matchers: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(0.5), flexWrap: 'wrap' }),
  matchLabel: css({
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    minWidth: 70,
  }),
  matchValue: css({ color: theme.colors.text.primary, fontSize: theme.typography.sm.fontSize }),
  actions: css({ display: 'flex', gap: theme.spacing(0.5), flexWrap: 'wrap' }),
});
