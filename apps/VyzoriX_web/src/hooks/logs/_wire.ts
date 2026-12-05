// Wire -> domain normalisers shared by the REST hooks.
//
// The GraphQL transport mapped the same wire shapes; with it gone these
// stay as the single place that turns REST payloads into domain objects.

import type { LogEntry, LogListResult, LogEventType } from '@vyzorix/api-client';

function toDate(value?: number | null): Date {
  if (!value) return new Date();
  return new Date(value > 1e12 ? value : value * 1000);
}

export interface LogsViaGraphQLParams {
  type?: string;
  startTime?: number;
  endTime?: number;
  limit?: number;
  cursor?: string;
}

export function normalizeDeviceLogList(
  raw: {
    events?: { id?: string; type?: string; timestamp?: number; data?: Record<string, unknown> }[];
    pagination?: { hasMore?: boolean; nextCursor?: string };
  },
  deviceId: string,
): LogListResult {
  const logs = (raw.events ?? []).map((entry): LogEntry => ({
    id: entry.id ?? '',
    deviceId,
    eventType: (entry.type ?? 'info') as LogEventType,
    timestamp: toDate(entry.timestamp),
    data: entry.data,
  }));
  return {
    logs,
    hasMore: raw.pagination?.hasMore ?? false,
    nextCursor: raw.pagination?.nextCursor,
  };
}
