import { describe, expect, it } from 'vitest';
import { ART, ART_TOPICS } from '@/lib/art';

describe('art registry', () => {
  it('defines every topic', () => {
    expect(Object.keys(ART).sort()).toEqual([...ART_TOPICS].sort());
  });

  it('keeps the topic list unique', () => {
    expect(new Set(ART_TOPICS).size).toBe(ART_TOPICS.length);
  });

  it('maps every topic to a ready in-house illustration', () => {
    for (const topic of ART_TOPICS) {
      expect(ART[topic].name, topic).toBeTruthy();
      expect(ART[topic].status, topic).toBe('ready');
    }
  });

  it('records a real license, source and alt text for every ready asset', () => {
    for (const topic of ART_TOPICS) {
      const asset = ART[topic];
      if (asset.status !== 'ready') continue;

      expect(asset.license, topic).not.toBe('pending');
      expect(asset.source, topic).toBeTruthy();
      expect(asset.alt, topic).toBeTruthy();
    }
  });

  it('derives the status from the icon being present', () => {
    for (const topic of ART_TOPICS) {
      const asset = ART[topic];

      expect(asset.status).toBe(asset.name ? 'ready' : 'pending');
    }
  });
});
