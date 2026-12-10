import { css } from '@emotion/css';
import { Tabs, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useCapabilities, type Capabilities } from '@/hooks/_shared/use-capabilities';
import { DEVICE_DETAIL_TABS, type DeviceDetailTab } from './types';

export interface DeviceDetailTabsProps {
  value: DeviceDetailTab;
  onChange: (tab: DeviceDetailTab) => void;
  isOwner?: boolean;
}

export function visibleDeviceTabs(
  capabilities: Pick<Capabilities, 'canSurface'>,
  isOwner = false,
) {

  return DEVICE_DETAIL_TABS.filter(
    (tab) =>
      (tab.value !== 'diagnostics' || isOwner) &&
      (tab.value === 'overview' ||
        capabilities.canSurface(tab.value, 'read') ||
        capabilities.canSurface(tab.value, 'write') ||
        capabilities.canSurface(tab.value, 'delete')),
  );
}

export function DeviceDetailTabs({ value, onChange, isOwner = false }: DeviceDetailTabsProps) {
  const styles = useStyles2(getStyles);
  const capabilities = useCapabilities();
  const tabs = visibleDeviceTabs(capabilities, isOwner);
  return (
    <Tabs
      aria-label="Device sections"
      tabs={tabs}
      value={value}
      onChange={(next) => onChange(next as DeviceDetailTab)}
      className={styles.tabs}
    />
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  tabs: css({
    marginBottom: theme.spacing(2),
    flexWrap: 'nowrap',
    overflowX: 'auto',
    scrollbarWidth: 'thin',
    WebkitOverflowScrolling: 'touch',
    '& > button': { flexShrink: 0, whiteSpace: 'nowrap' },
  }),
});
