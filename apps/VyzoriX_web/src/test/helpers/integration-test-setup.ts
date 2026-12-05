import { beforeAll, afterAll, afterEach, beforeEach, vi } from 'vitest';
import { createVyzorMswServer } from '@/test/msw/vyzor-msw-server';
import { authContext, resetClientState } from '@vyzorix/api-client';

export function setupIntegrationTest() {
  const server = createVyzorMswServer();

  beforeAll(() => server.listen({ onUnhandledRequest: 'error' }));
  afterAll(() => server.close());
  afterEach(() => server.resetHandlers());

  function resetApiState() {
    vi.stubEnv('VITE_API_URL', '');
    vi.stubEnv('VITE_REST_WITH_CREDENTIALS', 'false');
    resetClientState();
    authContext.clear();
  }

  beforeEach(() => resetApiState());
  afterEach(() => resetApiState());

  return { server, resetApiState };
}
