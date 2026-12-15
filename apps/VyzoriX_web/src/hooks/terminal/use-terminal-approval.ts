import { useCallback, useEffect, useState } from 'react';
import { getDashboardDeviceImeiTerminalApproval } from '@/generated-rq/devices/device-management';
import { usePostOrganizationsIdApprovals } from '@/generated-rq/permissions/permissions';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';

export type TerminalApprovalStatus = 'checking' | 'ready' | 'needed' | 'error';

export interface TerminalApproval {
  status: TerminalApprovalStatus;
  approvalId: string | null;
  approvals: { id?: string; expires_at?: number; reason?: string }[];
  error: string | null;
  choose: (id: string) => void;
  request: (reason: string) => Promise<void>;
  isRequesting: boolean;
  refresh: () => void;
}

/**
 * Asks the server whether opening this terminal needs a second administrator's
 * approval, and lists the caller's usable approvals for the device. It never
 * consumes one: the socket does, when it is opened.
 */
export function useTerminalApproval(deviceId: string, enabled: boolean): TerminalApproval {
  const organizationId = useCurrentOrganizationId();
  const [status, setStatus] = useState<TerminalApprovalStatus>('checking');
  const [approvals, setApprovals] = useState<TerminalApproval['approvals']>([]);
  const [approvalId, setApprovalId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [nonce, setNonce] = useState(0);
  const requestMutation = usePostOrganizationsIdApprovals();
  const requestAsync = requestMutation.mutateAsync;

  useEffect(() => {
    if (!enabled || !deviceId) return;
    let cancelled = false;
    setStatus('checking');
    setError(null);
    void (async () => {
      try {
        const result = await getDashboardDeviceImeiTerminalApproval(deviceId);
        if (cancelled) return;
        if (!result.required) {
          setStatus('ready');
          setApprovals([]);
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
  }, [deviceId, enabled, nonce]);

  const request = useCallback(
    async (reason: string) => {
      if (!organizationId) throw new Error('no organization selected');
      await requestAsync({
        id: organizationId,
        data: { action: 'terminal', resource_id: deviceId, reason },
      });
      setNonce((value) => value + 1);
    },
    [organizationId, requestAsync, deviceId],
  );

  return {
    status,
    approvalId,
    approvals,
    error,
    choose: setApprovalId,
    request,
    isRequesting: requestMutation.isPending,
    refresh: () => setNonce((value) => value + 1),
  };
}
