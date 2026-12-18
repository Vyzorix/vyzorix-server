import { useState } from 'react';
import { keepPreviousData, useQueryClient } from '@tanstack/react-query';
import { downloadBlob } from '@/lib/download';
import {
  getOrganizationsIdAuditExport,
  useGetOrganizationsIdAudit,
  useGetOrganizationsIdPermissionsCatalog,
} from '@/generated-rq/permissions/permissions';
import {
  accessAuditWireParams,
  auditPageFromWire,
  catalogFromWire,
  type AccessAuditParams,
} from '@vyzorix/api-client';

export function usePermissionCatalog(organizationId: string | null | undefined) {
  const query = useGetOrganizationsIdPermissionsCatalog(organizationId ?? '', {
    query: { enabled: Boolean(organizationId), staleTime: 5 * 60 * 1000 },
  });

  return { ...query, catalog: catalogFromWire(query.data) };
}

export function useAccessAudit(organizationId: string | null | undefined, params: AccessAuditParams) {
  const query = useGetOrganizationsIdAudit(organizationId ?? '', accessAuditWireParams(params), {
    query: {
      enabled: Boolean(organizationId),
      placeholderData: keepPreviousData,
    },
  });

  return { ...query, page: auditPageFromWire(query.data) };
}

export function useExportAccessAudit() {
  const [isExporting, setIsExporting] = useState(false);

  const exportAudit = async (organizationId: string, params: AccessAuditParams) => {
    setIsExporting(true);
    try {
      const csv = await getOrganizationsIdAuditExport(organizationId, accessAuditWireParams(params));
      downloadBlob(
        csv,
        `vyzorix-access-audit-${organizationId}-${new Date().toISOString().slice(0, 10)}.csv`,
        'text/csv;charset=utf-8',
      );
    } finally {
      setIsExporting(false);
    }
  };

  return { exportAudit, isExporting };
}

export function useInvalidateOrgAccess() {
  const queryClient = useQueryClient();

  return () =>
    queryClient.invalidateQueries({
      predicate: (query) =>
        query.queryKey.some(
          (part) =>
            typeof part === 'string' &&
            part.startsWith('/organizations/') &&
            (part.includes('/members') || part.includes('/invitations') || part.includes('/audit')),
        ),
    });
}
