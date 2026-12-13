import { describe, it, expect } from 'vitest';
import { iconRegistry } from '@vyzorix/ui';
import { appNav, pageTabs } from '@/ui/components/layout';

describe('appNav', () => {
  it('has sections, each with a label and items', () => {
    expect(appNav.length).toBeGreaterThan(0);
    for (const section of appNav) {
      expect(section.label).toBeTruthy();
      expect(section.items.length).toBeGreaterThan(0);
    }
  });

  it('gives every item a unique id, a label, a url and a known icon', () => {
    const ids: string[] = [];
    for (const section of appNav) {
      for (const item of section.items) {
        ids.push(item.id);
        expect(item.text).toBeTruthy();
        expect(item.url.startsWith('/')).toBe(true);
        expect(item.icon && item.icon in iconRegistry).toBe(true);
      }
    }
    expect(new Set(ids).size).toBe(ids.length);
  });

  it('points the first entry at the organisation overview', () => {

    expect(appNav[0]?.items[0]?.url).toBe('/app/overview');
    expect(appNav[0]?.items[0]?.text).toBe('Organisation overview');
  });

  it('marks every device-scoped entry as requiring a device', () => {
    const items = appNav.flatMap((section) => section.items);
    for (const id of ['devices', 'apps', 'telemetry', 'updates', 'terminal', 'screens']) {
      expect(items.find((item) => item.id === id)?.requiresDevices).toBe(true);
    }
  });

  it('gives every child a url under /admin or its parent page', () => {
    for (const section of appNav) {
      for (const item of section.items) {
        for (const child of item.children ?? []) {
          const underParent = child.url.startsWith(item.url);
          const underAdmin = child.url.startsWith('/app/admin/');
          expect(underParent || underAdmin).toBe(true);
        }
      }
    }
  });
});

describe('pageTabs', () => {
  it('has an Overview tab for the console root', () => {
    expect(pageTabs['/app']).toEqual([{ id: 'overview', text: 'Overview' }]);
  });

  it('gives the grouped pages more than one tab', () => {
    expect(pageTabs['/app/logs']?.length).toBeGreaterThan(1);
  });

  it('lets the terminal own its tabs in-page instead of duplicating the shell bar', () => {
    expect(pageTabs['/app/terminal']).toBeUndefined();
  });
});
