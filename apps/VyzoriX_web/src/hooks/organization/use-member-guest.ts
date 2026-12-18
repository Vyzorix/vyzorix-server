import { useQueryClient } from '@tanstack/react-query';
import { usePatchOrganizationsIdMembersMemberIdGuest } from '@/generated-rq/permissions/permissions';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';

/** Marks a membership as a guest (limited visibility) or a regular member. */
export function useSetMemberGuest() {
  const organizationId = useCurrentOrganizationId();
  const mutation = usePatchOrganizationsIdMembersMemberIdGuest();
  const queryClient = useQueryClient();

  return {
    setGuest: async (memberId: string, guest: boolean) => {
      if (!organizationId) throw new Error('no organization selected');
      await mutation.mutateAsync({ id: organizationId, memberId, data: { guest } });
      void queryClient.invalidateQueries({ queryKey: ['organizations', organizationId] });
      void queryClient.invalidateQueries({ queryKey: ['/organizations', organizationId] });
    },
    isSaving: mutation.isPending,
    error: mutation.error,
  };
}
