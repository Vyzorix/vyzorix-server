import type { TabItem } from '@vyzorix/ui';

export type TerminalTab = 'session' | 'files' | 'recordings' | 'limits' | 'guide';

export const TERMINAL_TABS: TabItem<TerminalTab>[] = [
  { label: 'Session', value: 'session', icon: 'terminal' },
  { label: 'Files', value: 'files', icon: 'folder' },
  { label: 'Recordings', value: 'recordings', icon: 'play' },
  { label: 'Access & limits', value: 'limits', icon: 'shield' },
  { label: 'Guide', value: 'guide', icon: 'book-open' },
];

const TAB_VALUES = TERMINAL_TABS.map((tab) => tab.value);

export function isTerminalTab(value: string | undefined): value is TerminalTab {
  return value !== undefined && (TAB_VALUES as readonly string[]).includes(value);
}
