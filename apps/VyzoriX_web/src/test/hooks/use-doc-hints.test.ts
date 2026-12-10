import { describe, expect, it } from 'vitest';
import { docHintStage, pickDocHint } from '@/hooks/use-doc-hints';

const DAY = 86_400_000;

describe('doc hint audience', () => {
  it('is new in the first week', () => {
    expect(docHintStage(Date.now(), 10)).toBe('new');
    expect(docHintStage(Date.now() - 2 * DAY, 10)).toBe('new');
  });

  it('is new for the first few visits even after a week', () => {
    expect(docHintStage(Date.now() - 10 * DAY, 1)).toBe('new');
    expect(docHintStage(Date.now() - 10 * DAY, 2)).toBe('new');
  });

  it('is returning after the first week', () => {
    expect(docHintStage(Date.now() - 10 * DAY, 10)).toBe('returning');
  });

  it('is familiar after a month', () => {
    expect(docHintStage(Date.now() - 40 * DAY, 10)).toBe('familiar');
  });

  it('picks a stable variant from an array', () => {
    expect(['a', 'b']).toContain(pickDocHint(['a', 'b']));
    expect(pickDocHint('only')).toBe('only');
    expect(pickDocHint(undefined)).toBeUndefined();
    expect(pickDocHint([])).toBeUndefined();
  });
});
