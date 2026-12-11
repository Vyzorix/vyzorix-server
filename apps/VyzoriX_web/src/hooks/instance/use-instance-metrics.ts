import { useGetInstanceMetrics } from '@/generated-rq/instance/instance';

export function useInstanceMetrics(enabled = true) {
  return useGetInstanceMetrics({
    query: { enabled, refetchInterval: 5000 },
  });
}
