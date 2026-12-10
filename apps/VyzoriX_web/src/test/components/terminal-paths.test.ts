import { describe, expect, it } from 'vitest';
import { crumbs, formatSize } from '@/ui/pages/terminal/files/path';

describe('file manager path helpers', () => {
  it('formats sizes across units', () => {
    expect(formatSize(0)).toBe('0 B');
    expect(formatSize(1023)).toBe('1023 B');
    expect(formatSize(1024)).toBe('1.0 KB');
    expect(formatSize(1024 * 1024)).toBe('1.0 MB');
    expect(formatSize(1024 * 1024 * 1024 * 2.5)).toBe('2.5 GB');
  });

  it('builds a crumb trail from the root', () => {
    expect(crumbs('/')).toEqual([{ name: '/', path: '/' }]);
    expect(crumbs('/sdcard/Download')).toEqual([
      { name: '/', path: '/' },
      { name: 'sdcard', path: '/sdcard' },
      { name: 'Download', path: '/sdcard/Download' },
    ]);
  });
});
