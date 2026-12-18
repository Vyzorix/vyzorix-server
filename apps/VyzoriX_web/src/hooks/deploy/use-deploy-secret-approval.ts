import { useCallback, useEffect, useState } from 'react';
import { getDeployImeiSecretsApproval } from '@/generated-rq/deploy/deploy';
import { usePostOrganizationsIdApprovals } from '@/generated-rq/permissions/permissions';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';

export type DeploySecretApprovalStatus = 'checking' | 'ready' | 'needed' | 'error';

export interface DeploySecretApproval {
  status: DeploySecretApprovalStatus;
  approvalId: string | null;
  approvals: { id?: string; expires_at?: number; reason?: string }[];
  error: string | null;
  choose: (id: string) => void;
  clear: () => void;
  request: (reason: string) => Promise<void>;
  isRequesting: boolean;
  refresh: () => void;
}

/**
 * Asks whether setting or removing an app secret needs a second administrator's
 * approval, and lists the caller's usable approvals for the device. It never
 * consumes one: the secret call does.
 */
export function useDeploySecretApproval(imei: string, enabled: boolean): DeploySecretApproval {
  const organizationId = useCurrentOrganizationId();
  const [status, setStatus] = useState<DeploySecretApprovalStatus>('checking');
  const [approvals, setApprovals] = useState<DeploySecretApproval['approvals']>([]);
  const [approvalId, setApprovalId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [nonce, setNonce] = useState(0);
  const requestMutation = usePostOrganizationsIdApprovals();
  const requestAsync = requestMutation.mutateAsync;

  useEffect(() => {
    if (!enabled || !imei) return;
    let cancelled = false;
    setStatus('checking');
    setError(null);
    void (async () => {
      try {
        const result = await getDeployImeiSecretsApproval(imei);
        if (cancelled) return;
        if (!result.required) {
          setStatus('ready');
          setApprovals([]);
          setApprovalId(null);
          return;
        }
        setApprovals(result.approvals ?? []);
        setStatus('needed');
      } catch (cause) {
        if (cancelled) return;
        setError(cause instanceof Error ? cause.message : 'Could not read the approval status');
        setStatus('error');
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [imei, enabled, nonce]);

  const request = useCallback(
    async (reason: string) => {
      if (!organizationId) throw new Error('no organization selected');
      await requestAsync({
        id: organizationId,
        data: { action: 'secrets', resource_id: imei, reason },
      });
      setNonce((value) => value + 1);
    },
    [organizationId, requestAsync, imei],
  );

  return {
    status,
    approvalId,
    approvals,
    error,
    choose: setApprovalId,
    clear: () => setApprovalId(null),
    request,
    isRequesting: requestMutation.isPending,
    refresh: () => setNonce((value) => value + 1),
  };
}
