import { describe, it, expect } from 'vitest';
import { render } from '@testing-library/react';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { AlertSeverityBadge } from '@/ui/pages/alerts/components/alert-severity-badge';

function renderBadge(severity: string) {
  return render(
    <ThemeContext.Provider value={getThemeById('light')}>
      <AlertSeverityBadge severity={severity} />
    </ThemeContext.Provider>,
  );
}

describe('AlertSeverityBadge', () => {
  it('renders a different tint for warning and critical', () => {
    const warning = renderBadge('warning').container.querySelector('span') as HTMLElement;
    const critical = renderBadge('critical').container.querySelector('span') as HTMLElement;

    const warningBg = getComputedStyle(warning).backgroundColor;
    const criticalBg = getComputedStyle(critical).backgroundColor;
    expect(warningBg).not.toBe(criticalBg);
    expect(warningBg).not.toBe('rgba(0, 0, 0, 0)');
  });
});
