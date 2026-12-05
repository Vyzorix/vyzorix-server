import { useEffect } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { setMutationSuccessHandler } from "@vyzorix/api-client";
import { invalidateAfterMutation } from "@/lib/query/mutation-invalidation";

/**
 * Bridges the REST transport to the query cache. orval's automatic
 * invalidation can only name queries whose key needs no arguments, so entity
 * detail queries (`/organizations/:id`, `/devices/:imei`, `/auth/api-keys/:id`)
 * would otherwise keep rendering stale data after a mutation. Every successful
 * write now invalidates the whole resource family, so the UI flips without a
 * reload.
 */
export function CacheInvalidationProvider() {
  const queryClient = useQueryClient();

  useEffect(() => {
    setMutationSuccessHandler((event) => invalidateAfterMutation(queryClient, event));
    return () => setMutationSuccessHandler(null);
  }, [queryClient]);

  return null;
}
