import { beforeEach, describe, expect, it, vi } from 'vitest';
import { claimStaleChunkReload, isStaleChunkError, reloadOnceForStaleChunk } from '@/lib/error';

beforeEach(() => {
  window.sessionStorage.clear();
});

describe('isStaleChunkError', () => {
  it.each([
    'Failed to fetch dynamically imported module: https://vyzorix.test/assets/index-BX7ugSYB.js',
    'error loading dynamically imported module',
    'Importing a module script failed.',
    'Loading chunk 42 failed.',
    'Unable to preload CSS for /assets/app.css',
  ])('recognises %s', (message) => {
    expect(isStaleChunkError(new Error(message))).toBe(true);
  });

  it('recognises a named ChunkLoadError', () => {
    const error = new Error('boom');
    error.name = 'ChunkLoadError';

    expect(isStaleChunkError(error)).toBe(true);
  });

  it('ignores ordinary failures', () => {
    expect(isStaleChunkError(new Error('Cannot read properties of undefined'))).toBe(false);
    expect(isStaleChunkError({ status: 500 })).toBe(false);
    expect(isStaleChunkError(null)).toBe(false);
    expect(isStaleChunkError(undefined)).toBe(false);
  });
});

describe('claimStaleChunkReload', () => {
  it('allows one reload per window', () => {
    expect(claimStaleChunkReload(1_000)).toBe(true);
    expect(claimStaleChunkReload(2_000)).toBe(false);
    expect(claimStaleChunkReload(15_999)).toBe(false);
    expect(claimStaleChunkReload(16_001)).toBe(true);
  });

  it('refuses to reload when storage is unavailable', () => {
    const getItem = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('storage blocked');
    });

    expect(claimStaleChunkReload(1_000)).toBe(false);
    getItem.mockRestore();
  });
});

describe('reloadOnceForStaleChunk', () => {
  it('reloads the page once and then holds', () => {
    const reload = vi.fn();
    const original = window.location;
    Object.defineProperty(window, 'location', { configurable: true, value: { reload } });

    try {
      expect(reloadOnceForStaleChunk()).toBe(true);
      expect(reload).toHaveBeenCalledTimes(1);
      expect(reloadOnceForStaleChunk()).toBe(false);
      expect(reload).toHaveBeenCalledTimes(1);
    } finally {
      Object.defineProperty(window, 'location', { configurable: true, value: original });
    }
  });
});
