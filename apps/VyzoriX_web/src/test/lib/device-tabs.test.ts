import { describe, expect, it } from 'vitest';
import { visibleDeviceTabs } from '@/ui/pages/devices/device-detail/device-detail-tabs';

const allSurfaces = { canSurface: () => true };

describe('visibleDeviceTabs', () => {
  it('hides diagnostics from a non-owner even when the role can read it', () => {
    const values = visibleDeviceTabs(allSurfaces, false).map((tab) => tab.value);

    expect(values).toContain('overview');
    expect(values).not.toContain('diagnostics');
  });

  it('shows diagnostics to the device owner', () => {
    const values = visibleDeviceTabs(allSurfaces, true).map((tab) => tab.value);

    expect(values).toContain('diagnostics');
  });
});
