import { describe, expect, it } from 'vitest';
import { ART, ART_TOPICS } from '@/lib/art';

describe('art registry', () => {
  it('defines every topic', () => {
    expect(Object.keys(ART).sort()).toEqual([...ART_TOPICS].sort());
  });

  it('keeps the topic list unique', () => {
    expect(new Set(ART_TOPICS).size).toBe(ART_TOPICS.length);
  });

  it('never reuses one file across topics', () => {
    const files = ART_TOPICS.map((topic) => ART[topic].file).filter(
      (file): file is string => Boolean(file),
    );

    expect(new Set(files).size).toBe(files.length);
  });

  it('only marks an asset ready with a real license and source', () => {
    for (const topic of ART_TOPICS) {
      const asset = ART[topic];
      if (asset.status !== 'ready') continue;

      expect(asset.license, topic).not.toBe('pending');
      expect(asset.source, topic).toBeTruthy();
    }
  });

  it('derives the status from the file being present', () => {
    for (const topic of ART_TOPICS) {
      const asset = ART[topic];

      expect(asset.status).toBe(asset.src ? 'ready' : 'pending');
    }
  });
});
