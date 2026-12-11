import { describe, expect, it } from 'vitest';
import { render } from '@testing-library/react';
import type { ComponentProps } from 'react';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { ART, ART_TOPICS, TopicArt, type ArtTopic } from '@/lib/art';

function renderArt(topic: ArtTopic, props: Partial<ComponentProps<typeof TopicArt>> = {}) {
  return render(
    <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
      <TopicArt topic={topic} size={120} {...props} />
    </ThemeContext.Provider>,
  );
}

describe('TopicArt', () => {
  it('resolves every topic to a ready in-house illustration', () => {
    for (const topic of ART_TOPICS) {
      expect(ART[topic].status, topic).toBe('ready');
      expect(ART[topic].name, topic).toBeTruthy();
    }
  });

  it('renders the illustration as inline SVG (theme-aware), not an <img>', () => {
    const { container } = renderArt('empty-sessions');
    const node = container.querySelector('[data-art-topic="empty-sessions"]');

    expect(node).not.toBeNull();
    expect(node?.getAttribute('data-art-status')).toBe('ready');
    expect(node?.querySelector('svg')).not.toBeNull();
    expect(container.querySelector('img')).toBeNull();
  });

  it('is decorative by default, hidden from assistive technology', () => {
    const { container } = renderArt('overview');
    const svg = container.querySelector('svg');

    expect(svg?.getAttribute('aria-hidden')).toBe('true');
    expect(svg?.getAttribute('aria-label')).toBeNull();
  });

  it('exposes the alt text when it is not decorative', () => {
    const { container } = renderArt('overview', { decorative: false });
    const svg = container.querySelector('svg');

    expect(svg?.getAttribute('aria-label')).toBe(ART.overview.alt);
    expect(svg?.getAttribute('role')).toBe('img');
  });

  it('can play the line-draw animation', () => {
    const { container } = renderArt('telemetry', { animate: true });
    expect(container.querySelector('style')).not.toBeNull();
  });
});
