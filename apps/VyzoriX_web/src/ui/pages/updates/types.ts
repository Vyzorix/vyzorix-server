export type UpdatesTab = 'overview' | 'versions' | 'pushes' | 'changelog';

export const UPDATES_TABS: { value: UpdatesTab; label: string }[] = [
  { value: 'overview', label: 'Overview' },
  { value: 'versions', label: 'Versions' },
  { value: 'pushes', label: 'Pushes' },
  { value: 'changelog', label: 'Changelog' },
];

export function isUpdatesTab(value: string | undefined): value is UpdatesTab {
  return UPDATES_TABS.some((tab) => tab.value === value);
}

export interface UpdatesPageProps {
  tab: UpdatesTab;
  pushId?: string;
  onTabChange: (tab: UpdatesTab) => void;
  onPushSelect: (pushId: string) => void;
  onPushBack: () => void;
}
