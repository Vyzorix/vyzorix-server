import { css } from '@emotion/css';
import { Button, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useState } from 'react';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import { useAlertEvents } from '@/hooks/realtime/use-realtime';
import type { AlertRule } from '@/hooks/alerts';
import { Page } from '@/ui/components/layout';
import { PermissionAction } from '@/ui/components/shared/permission-action';
import { StatusSurface } from '@/ui/components/shared/surface-state';
import { AlertRuleForm, type AlertRuleFormMode } from './components/alert-rule-form';
import { ContactPoints } from './contact-points/contact-points';
import { AlertHistory } from './history/alert-history';
import { AlertsOverview } from './overview/alerts-overview';
import { AlertRuleDetail } from './rules/alert-rule-detail';
import { AlertRules } from './rules/alert-rules';
import { ActiveAlerts } from './active/active-alerts';
import { OnCallPage } from './on-call/on-call-page';
import { RoutingPolicies } from './routing/routing-policies';
import type { AlertsPageProps } from './types';

interface FormState {
  open: boolean;
  mode: AlertRuleFormMode;
  rule?: AlertRule;
}

const CLOSED: FormState = { open: false, mode: 'create' };

export function AlertsPage({
  tab,
  ruleId,
  stateFilter,
  searchFilter,
  deviceFilter,
  deviceClassFilter,
  labelKeyFilter,
  labelValueFilter,
  onTabChange,
  onRuleSelect,
  onRuleBack,
  onActiveFilterChange,
}: AlertsPageProps) {
  const styles = useStyles2(getStyles);
  const capabilities = useCapabilities();
  const organizationId = useCurrentOrganizationId();
  useAlertEvents(organizationId ?? undefined);
  const [form, setForm] = useState<FormState>(CLOSED);

  const openCreate = () => setForm({ open: true, mode: 'create' });
  const openEdit = (rule: AlertRule) => setForm({ open: true, mode: 'edit', rule });
  const openDuplicate = (rule: AlertRule) => setForm({ open: true, mode: 'duplicate', rule });

  if (!capabilities.isLoading && !capabilities.can('alerts.read', 'org:*')) {
    return (
      <Page title="Alerts" subTitle="Rules, active state and delivery">
        <StatusSurface
          tone="warning"
          title="You do not have access to alerts"
          detail="Your role does not include alert access. Ask an organisation administrator if you need it."
        />
      </Page>
    );
  }

  const settingsTab = tab === 'contact-points' || tab === 'routing';
  const settingsDenied =
    settingsTab && !capabilities.isLoading && !capabilities.can('settings.read', 'org:*');

  if (settingsDenied) {
    const area = tab === 'routing' ? 'Routing policies' : 'Contact points';
    return (
      <Page title="Alerts" subTitle="Rules, active state and delivery">
        <StatusSurface
          tone="warning"
          title={`You do not have access to ${area.toLowerCase()}`}
          detail={`${area} use the organisation settings permission. Ask an administrator if you need it.`}
        />
      </Page>
    );
  }

  return (
    <Page
      title="Alerts"
      subTitle="Rules, active state and delivery"
      actions={
        <div className={styles.actions}>
          <PermissionAction action="alerts.write">
            <Button variant="primary" size="sm" onClick={openCreate}>
              New rule
            </Button>
          </PermissionAction>
        </div>
      }
    >
      {tab === 'overview' ? (
        <AlertsOverview
          onCreate={openCreate}
          onOpenRule={(id) => {
            if (id) onRuleSelect(id);
            else onTabChange('rules');
          }}
          onOpenContactPoints={() => onTabChange('contact-points')}
        />
      ) : null}

      {tab === 'rules' ? (
        ruleId ? (
          <AlertRuleDetail ruleId={ruleId} onBack={onRuleBack} onEdit={openEdit} />
        ) : (
          <AlertRules
            onCreate={openCreate}
            onEdit={openEdit}
            onDuplicate={openDuplicate}
            onSelect={onRuleSelect}
          />
        )
      ) : null}

      {tab === 'active' ? (
        <ActiveAlerts
          ruleFilter={ruleId}
          stateFilter={stateFilter}
          searchFilter={searchFilter}
          deviceFilter={deviceFilter}
          deviceClassFilter={deviceClassFilter}
          labelKeyFilter={labelKeyFilter}
          labelValueFilter={labelValueFilter}
          onFilterChange={onActiveFilterChange}
        />
      ) : null}

      {tab === 'history' ? <AlertHistory /> : null}

      {tab === 'contact-points' ? <ContactPoints onOpenRouting={() => onTabChange('routing')} /> : null}

      {tab === 'routing' ? <RoutingPolicies /> : null}

      {tab === 'on-call' ? <OnCallPage /> : null}

      <AlertRuleForm
        isOpen={form.open}
        mode={form.mode}
        rule={form.rule}
        onClose={() => setForm(CLOSED)}
      />
    </Page>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  actions: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
});
