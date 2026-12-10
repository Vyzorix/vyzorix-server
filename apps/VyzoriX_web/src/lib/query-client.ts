import {
  MutationCache,
  QueryCache,
  QueryClient,
  defaultShouldDehydrateQuery,
  isServer,
} from '@tanstack/react-query';
import { parseApiError } from '@/lib/error';
import { notifyConsentRequired } from '@/lib/legal/consent-signal';

const CONSENT_REQUIRED = 'AUTH_CONSENT_REQUIRED';

function handleRequestError(error: unknown): void {
  if (isServer) return;

  try {
    if (parseApiError(error).code === CONSENT_REQUIRED) notifyConsentRequired();
  } catch {}
}

export function createQueryClient(): QueryClient {
  return new QueryClient({
    queryCache: new QueryCache({ onError: handleRequestError }),
    mutationCache: new MutationCache({ onError: handleRequestError }),
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        gcTime: 5 * 60_000,
        refetchOnWindowFocus: false,

        refetchOnReconnect: true,
        retry: (failureCount, error) => {
          if (isServer) return false;
          const status = (error as { status?: number }).status;
          if (status !== undefined && status >= 400 && status < 500 && status !== 408 && status !== 429) {
            return false;
          }
          return failureCount < 2;
        },
      },
      mutations: {
        retry: false,
      },
      dehydrate: {
        shouldDehydrateQuery: (query) =>
          defaultShouldDehydrateQuery(query) || query.state.status === 'pending',
      },
    },
  });
}

let browserClient: QueryClient | undefined;

export function getQueryClient(): QueryClient {
  if (isServer) {
    return createQueryClient();
  }
  if (!browserClient) {
    browserClient = createQueryClient();
  }
  return browserClient;
}
