import { describe, expect, it } from 'vitest';
import { render } from '@testing-library/react';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { ART, ART_TOPICS, TopicArt, type ArtTopic } from '@/lib/art';

function renderArt(topic: ArtTopic) {
  return render(
    <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
      <TopicArt topic={topic} size={120} />
    </ThemeContext.Provider>,
  );
}

const pendingTopic = ART_TOPICS.find((topic) => ART[topic].status === 'pending');
const readyTopic = ART_TOPICS.find((topic) => ART[topic].status === 'ready');

describe('TopicArt', () => {
  it('renders a branded placeholder while a topic is pending', () => {
    if (!pendingTopic) return;

    const { container } = renderArt(pendingTopic);
    const node = container.querySelector(`[data-art-topic="${pendingTopic}"]`);

    expect(node).not.toBeNull();
    expect(node?.getAttribute('data-art-status')).toBe('pending');
  });

  it('renders the curated file when a topic is ready', () => {
    if (!readyTopic) return;

    const { container } = renderArt(readyTopic);
    const node = container.querySelector(`[data-art-topic="${readyTopic}"]`);

    expect(node?.tagName).toBe('IMG');
    expect(node?.getAttribute('data-art-status')).toBe('ready');
  });
});
