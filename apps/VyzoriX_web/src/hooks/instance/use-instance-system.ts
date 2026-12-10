import { useGetInstanceSystem } from '@/generated-rq/instance/instance';

export function useInstanceSystem(enabled = true) {
  return useGetInstanceSystem({ query: { enabled } });
}
