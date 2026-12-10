import { useState } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { ConfirmModal, Icon, Menu, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared';
import { useLeaveOrganization } from '@/hooks/organization';
import { useVyzorTranslation } from '@/hooks/i18n';
import { roleLabelKey } from '@/hooks/permissions';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { useAuthStore } from '@/stores';

export function CurrentOrg() {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();
  const { t } = useVyzorTranslation();
  const capabilities = useCapabilities();
  const organization = useAuthStore((s) => s.user?.selected_organization);
  const setOrganization = useAuthStore((s) => s.setOrganization);
  const leave = useLeaveOrganization();
  const [confirming, setConfirming] = useState(false);

  if (!organization?.id) return null;

  const orgId = organization.id;
  const role = capabilities.myRole ?? organization.role;
  const name = organization.name ?? orgId;

  const leaveOrganization = () => {
    leave.mutate(orgId, {
      onSuccess: () => {
        setConfirming(false);
        setOrganization(null);
        notifySuccess(t('shell.leftOrganization', { defaultValue: 'You left the organisation' }), name);
        void navigate({ to: '/app' });
      },
      onError: (error) =>
        notifyError(
          t('shell.leaveFailed', { defaultValue: 'Could not leave the organisation' }),
          (error as { message?: string })?.message,
        ),
    });
  };

  return (
    <div className={styles.root}>
      <Menu
        items={[
          {
            label: t('shell.leaveOrganization'),
            icon: 'log-out',
            destructive: true,
            onClick: () => setConfirming(true),
          },
        ]}
      >
        <button
          type="button"
          className={styles.trigger}
          aria-label={`${name} — ${t('shell.currentOrgActions', { defaultValue: 'Organisation actions' })}`}
        >
          <span className={styles.name}>{name}</span>
          {role ? (
            <span className={styles.role}>
              {t(roleLabelKey(role), { defaultValue: role.replace('_', ' ') })}
            </span>
          ) : null}
          <Icon name="chevron-down" size="xs" />
        </button>
      </Menu>

      <ConfirmModal
        isOpen={confirming}
        title={t('shell.leaveOrganization')}
        body={
          <>
            Leave <strong>{name}</strong>? Your membership is archived, not deleted: the organisation
            keeps its devices, records and settings exactly as they are, and an invitation later puts
            you back where you left off. You lose access until then.
          </>
        }
        confirmText={t('shell.leaveConfirm', { defaultValue: 'Leave' })}
        destructive
        isConfirming={leave.isPending}
        onDismiss={() => setConfirming(false)}
        onConfirm={leaveOrganization}
      />
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  root: css({ display: 'inline-flex', alignItems: 'center', minWidth: 0 }),
  trigger: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: theme.spacing(0.75),
    maxWidth: 320,
    padding: `${theme.spacing(0.5)} ${theme.spacing(1)}`,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.primary,
    color: theme.colors.text.primary,
    font: 'inherit',
    cursor: 'pointer',
    '&:hover': { background: theme.colors.background.secondary, borderColor: theme.colors.border.strong },
    '&:focus-visible': { outline: `2px solid ${theme.colors.primary.main}`, outlineOffset: 2 },
  }),
  name: css({
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
    fontSize: theme.typography.base.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  role: css({
    flexShrink: 0,
    padding: `0 ${theme.spacing(0.75)}`,
    borderRadius: theme.shape.radius.pill,
    border: `1px solid ${theme.colors.border.weak}`,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    whiteSpace: 'nowrap',
  }),
});
