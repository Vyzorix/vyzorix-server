import { useEffect } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { setMutationSuccessHandler } from "@vyzorix/api-client";
import { invalidateAfterMutation } from "@/lib/query/mutation-invalidation";

export function CacheInvalidationProvider() {
  const queryClient = useQueryClient();

  useEffect(() => {
    setMutationSuccessHandler((event) => invalidateAfterMutation(queryClient, event));
    return () => setMutationSuccessHandler(null);
  }, [queryClient]);

  return null;
}
