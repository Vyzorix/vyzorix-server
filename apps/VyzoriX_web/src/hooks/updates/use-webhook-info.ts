import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import { useGetUpdatesWebhookInfo } from '@/generated-rq/updates/update-management';

export function useWebhookInfo() {
  const organizationId = useCurrentOrganizationId();
  return useGetUpdatesWebhookInfo({
    query: { enabled: organizationId !== null },
  });
}
