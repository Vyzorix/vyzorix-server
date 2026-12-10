import { afterEach, describe, expect, it, vi } from 'vitest';

async function load(value?: string) {
  vi.resetModules();
  vi.stubEnv('VITE_APP_VERSION', value ?? '');
  return import('@/lib/app-version');
}

afterEach(() => {
  vi.unstubAllEnvs();
});

describe('app version', () => {
  it('falls back to dev when no tag is baked in', async () => {
    const { APP_VERSION, APP_VERSION_LABEL } = await load();
    expect(APP_VERSION).toBe('dev');
    expect(APP_VERSION_LABEL).toBe('dev');
  });

  it('keeps a release tag as-is', async () => {
    const { APP_VERSION_LABEL } = await load('v0.0.01');
    expect(APP_VERSION_LABEL).toBe('v0.0.01');
  });

  it('adds the v prefix to a bare numeric version', async () => {
    const { APP_VERSION_LABEL } = await load('0.1.0');
    expect(APP_VERSION_LABEL).toBe('v0.1.0');
  });

  it('does not prefix a non-numeric build name', async () => {
    const { APP_VERSION_LABEL } = await load('nightly');
    expect(APP_VERSION_LABEL).toBe('nightly');
  });
});
