// Wire -> domain normalisers shared by the REST hooks.
//
// The GraphQL transport mapped the same wire shapes; with it gone these
// stay as the single place that turns REST payloads into domain objects.

import type { ChangelogEntry, ReleaseType, UpdateCancelPushResult, UpdateChangelogResult, UpdatePushHistoryListResult, UpdateStatusResult, UpdateVersionListResult, InstallType, PushDevices, SyncState, UpdateHistoryResult, UpdatePush, UpdateStatus, UpdateStatusResponse, UpdateVersion, VersionListResult } from '@vyzorix/api-client';
import { type DomainPagination as Pagination, type UpdatePushResult as WireUpdatePushResult } from '@vyzorix/api-client';

const EMPTY_DEVICES: PushDevices = {
  total: 0,
  pending: 0,
  sent: 0,
  acknowledged: 0,
  failed: 0,
};

export type {
  UpdateVersion,
  UpdatePush,
  VersionListResult,
  UpdateHistoryResult,
  ChangelogEntry,
  SyncState,
  PushDevices,
  InstallType,
  UpdateStatus,
  UpdateStatusResponse,
};

function toDate(value?: number | string | null): Date | undefined {
  if (value === undefined || value === null) return undefined;
  return new Date(value);
}

function normalizePagination(raw?: { page?: number; limit?: number; total?: number; total_pages?: number }): Pagination {
  return {
    page: raw?.page ?? 1,
    limit: raw?.limit ?? 20,
    total: raw?.total ?? 0,
    totalPages: raw?.total_pages ?? 0,
  };
}

export function normalizeWireVersion(v: {
  version?: string | null;
  apkFilename?: string | null;
  apkSize?: number | null;
  sha256?: string | null;
  releaseType?: string | null;
  releaseNotes?: string | null;
  releasedAt?: number | string | null;
  isLatest?: boolean | null;
}): UpdateVersion {
  const releasedAt = toDate(v.releasedAt) ?? new Date();
  return {
    id: v.version ?? '',
    version: v.version ?? '',
    apkFilename: v.apkFilename ?? '',
    apkSize: v.apkSize ?? 0,
    sha256: v.sha256 ?? '',
    releaseType: (v.releaseType ?? 'patch') as ReleaseType,
    releaseNotes: v.releaseNotes ?? undefined,
    releaseDate: releasedAt,
    isLatest: v.isLatest ?? false,
    createdAt: releasedAt,
    updatedAt: releasedAt,
  };
}

export function normalizeWireVersionList(raw: UpdateVersionListResult): VersionListResult {
  return {
    versions: (raw.versions ?? []).map(normalizeWireVersion),
    pagination: normalizePagination(raw.pagination),
  };
}

export function normalizeWireHistoryEntry(e: {
  id?: string;
  version?: string;
  installType?: string;
  status?: string;
  initiatedBy?: string;
  initiatedAt?: number;
  scheduledAt?: number;
  completedAt?: number;
  cancelledAt?: number;
  deviceCount?: number;
  devices?: { pending?: number; sent?: number; acknowledged?: number; failed?: number };
}): UpdatePush {
  return {
    id: e.id ?? '',
    version: e.version ?? '',
    installType: (e.installType ?? 'immediate') as InstallType,
    status: (e.status ?? 'pending') as UpdateStatus,
    initiatedBy: e.initiatedBy ?? '',
    initiatedAt: toDate(e.initiatedAt) ?? new Date(),
    scheduledAt: toDate(e.scheduledAt),
    completedAt: toDate(e.completedAt),
    cancelledAt: toDate(e.cancelledAt),
    devices: {
      total: e.deviceCount ?? 0,
      pending: e.devices?.pending ?? 0,
      sent: e.devices?.sent ?? 0,
      acknowledged: e.devices?.acknowledged ?? 0,
      failed: e.devices?.failed ?? 0,
    },
  };
}

export function normalizeWireHistoryList(raw: UpdatePushHistoryListResult): UpdateHistoryResult {
  return {
    pushes: (raw.pushes ?? []).map(normalizeWireHistoryEntry),
    pagination: normalizePagination(raw.pagination),
  };
}

export function normalizeWirePushResult(r: WireUpdatePushResult): UpdatePush {
  return {
    id: r.pushId ?? '',
    version: r.version ?? '',
    installType: (r.installType ?? 'immediate') as InstallType,
    status: (r.status ?? 'pending') as UpdateStatus,
    initiatedBy: r.initiatedBy ?? '',
    initiatedAt: toDate(r.initiatedAt) ?? new Date(),
    scheduledAt: toDate(r.scheduledAt),
    devices: {
      total: r.devices?.total ?? r.deviceIds?.length ?? 0,
      pending: r.devices?.pending ?? 0,
      sent: r.devices?.sent ?? 0,
      acknowledged: r.devices?.acknowledged ?? 0,
      failed: r.devices?.failed ?? 0,
    },
  };
}

export function normalizeWireCancelResult(r: UpdateCancelPushResult): UpdatePush {
  const cancelledAt = toDate(r.cancelledAt);
  return {
    id: r.id ?? '',
    version: '',
    installType: 'immediate',
    status: (r.status ?? 'cancelled') as UpdateStatus,
    initiatedBy: '',
    initiatedAt: cancelledAt ?? new Date(),
    cancelledAt,
    cancelledBy: r.cancelledBy,
    devices: { ...EMPTY_DEVICES },
  };
}

export function normalizeWireChangelog(raw: UpdateChangelogResult): ChangelogEntry[] {
  return (raw.changelog ?? []).map((e) => ({
    version: e.version ?? '',
    date: toDate(e.date) ?? new Date(),
    type: (e.type ?? 'patch') as ReleaseType,
    notes: e.notes ?? '',
  }));
}

export function normalizeWireUpdateStatus(raw: UpdateStatusResult): UpdateStatusResponse {
  return {
    sync: {
      status: (raw.sync?.status ?? 'idle') as SyncState['status'],
      lastSyncAt: toDate(raw.sync?.lastSyncAt),
      nextSyncAt: toDate(raw.sync?.nextSyncAt),
      versionsFound: raw.sync?.versionsFound,
      error: raw.sync?.error,
    },
    latest: raw.latest ? normalizeWireVersion(raw.latest) : undefined,
  };
}
