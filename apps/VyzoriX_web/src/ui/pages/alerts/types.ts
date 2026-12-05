export type AlertsTab = 'overview' | 'rules' | 'active' | 'history' | 'contact-points' | 'routing' | 'on-call';

export const ALERTS_TABS: { value: AlertsTab; label: string }[] = [
  { value: 'overview', label: 'Overview' },
  { value: 'rules', label: 'Rules' },
  { value: 'active', label: 'Active' },
  { value: 'history', label: 'History' },
  { value: 'contact-points', label: 'Contact points' },
  { value: 'routing', label: 'Routing' },
  { value: 'on-call', label: 'On-call' },
];

export function isAlertsTab(value: string | undefined): value is AlertsTab {
  return ALERTS_TABS.some((tab) => tab.value === value);
}

export interface AlertsPageProps {
  tab: AlertsTab;
  ruleId?: string;
  stateFilter?: string;
  searchFilter?: string;
  deviceFilter?: string;
  deviceClassFilter?: string;
  labelKeyFilter?: string;
  labelValueFilter?: string;
  onTabChange: (tab: AlertsTab) => void;
  onRuleSelect: (ruleId: string) => void;
  onRuleBack: () => void;
  onActiveFilterChange: (next: {
    ruleId?: string;
    state?: string;
    search?: string;
    device?: string;
    deviceClass?: string;
    labelKey?: string;
    labelValue?: string;
  }) => void;
}
