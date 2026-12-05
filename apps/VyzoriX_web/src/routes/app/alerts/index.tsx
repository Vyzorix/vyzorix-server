import { createFileRoute } from '@tanstack/react-router';
import { AlertsPage } from '@/ui/pages/alerts/alerts-page';
import { isAlertsTab, type AlertsTab } from '@/ui/pages/alerts/types';

interface AlertsSearch {
  tab?: AlertsTab;
  ruleId?: string;
  state?: string;
  search?: string;
  device?: string;
  deviceClass?: string;
  labelKey?: string;
  labelValue?: string;
}

function AlertsRoute() {
  const { tab, ruleId, state, search, device, deviceClass, labelKey, labelValue } =
    Route.useSearch();
  const navigate = Route.useNavigate();
  const active: AlertsTab = isAlertsTab(tab) ? tab : 'overview';

  return (
    <AlertsPage
      tab={active}
      ruleId={ruleId}
      stateFilter={state}
      searchFilter={search}
      deviceFilter={device}
      deviceClassFilter={deviceClass}
      labelKeyFilter={labelKey}
      labelValueFilter={labelValue}
      onTabChange={(next) => void navigate({ search: { tab: next } as never, replace: true })}
      onRuleSelect={(id) =>
        void navigate({ search: { tab: 'rules', ruleId: id } as never, replace: true })
      }
      onRuleBack={() =>
        void navigate({ search: { tab: 'rules' } as never, replace: true })
      }
      onActiveFilterChange={(next) =>
        void navigate({
          search: {
            tab: 'active',
            ruleId: next.ruleId,
            state: next.state,
            search: next.search,
            device: next.device,
            deviceClass: next.deviceClass,
            labelKey: next.labelKey,
            labelValue: next.labelValue,
          } as never,
          replace: true,
        })
      }
    />
  );
}

export const Route = createFileRoute('/app/alerts/')({
  validateSearch: (search: Record<string, unknown>): AlertsSearch => ({
    tab: typeof search.tab === 'string' && isAlertsTab(search.tab) ? search.tab : undefined,
    ruleId: typeof search.ruleId === 'string' ? search.ruleId : undefined,
    state: typeof search.state === 'string' ? search.state : undefined,
    search: typeof search.search === 'string' ? search.search : undefined,
    device: typeof search.device === 'string' ? search.device : undefined,
    deviceClass: typeof search.deviceClass === 'string' ? search.deviceClass : undefined,
    labelKey: typeof search.labelKey === 'string' ? search.labelKey : undefined,
    labelValue: typeof search.labelValue === 'string' ? search.labelValue : undefined,
  }),
  component: AlertsRoute,
});
