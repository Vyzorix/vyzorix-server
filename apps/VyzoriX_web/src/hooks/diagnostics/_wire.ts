// Wire -> domain normalisers shared by the REST hooks.
//
// The GraphQL transport mapped the same wire shapes; with it gone these
// stay as the single place that turns REST payloads into domain objects.

import type { DeviceInspection, DeviceInspectionResult, TimelineEvent, TimelineEventType } from '@vyzorix/api-client';
import { type DomainTimelineResult as TimelineResult, type DomainDeviceStatus as DeviceStatus } from '@vyzorix/api-client';

function toDate(value?: number | string | null): Date | undefined {
  if (value === undefined || value === null) return undefined;
  return new Date(value);
}

export function normalizeWireInspection(raw: DeviceInspectionResult): DeviceInspection {
  return {
    identity: {
      imei: raw.identity?.imei ?? '',
      deviceName: raw.identity?.deviceName,
      model: raw.identity?.model,
      manufacturer: raw.identity?.manufacturer,
    },
    software: {
      osVersion: raw.software?.osVersion,
      appVersion: raw.software?.appVersion,
      securityPatch: raw.software?.securityPatch,
      buildId: raw.software?.buildId,
    },
    registration: {
      status: (raw.registration?.status ?? 'offline') as DeviceStatus,
      registeredAt: toDate(raw.registration?.registeredAt),
      fcmTokenValid: raw.registration?.fcmTokenValid ?? false,
      fcmTokenRefreshedAt: toDate(raw.registration?.fcmTokenRefreshedAt),
    },
    connection: {
      webSocketStatus: raw.connection?.webSocketStatus === 'connected' ? 'connected' : 'disconnected',
      connectedAt: toDate(raw.connection?.connectedAt),
      fcmStatus: (raw.connection?.fcmStatus ?? 'not_set') as DeviceInspection['connection']['fcmStatus'],
      lastSeen: toDate(raw.connection?.lastSeen),
      clientIp: raw.connection?.clientIp,
      protocol: raw.connection?.protocol,
    },
    telemetry: {
      lastTimestamp: toDate(raw.telemetry?.lastTimestamp),
      framesToday: raw.telemetry?.framesToday ?? 0,
      avgLatencyMs: raw.telemetry?.avgLatencyMs,
      totalBytesToday: raw.telemetry?.totalBytesToday,
      sessionsToday: raw.telemetry?.sessionsToday ?? 0,
    },
    performance: raw.performance,
    recommendations: raw.recommendations ?? [],
  };
}

export function normalizeWireTimeline(
  raw: { events?: { id?: string; type?: string; timestamp?: number; data?: Record<string, unknown> }[]; pagination?: { nextCursor?: string; limit?: number; hasMore?: boolean } },
  imei: string,
): TimelineResult {
  const events: TimelineEvent[] = (raw.events ?? []).map((e) => ({
    id: e.id ?? '',
    deviceId: imei,
    type: (e.type ?? 'ERROR') as TimelineEventType,
    timestamp: toDate(e.timestamp) ?? new Date(),
    data: e.data ?? {},
  }));
  return {
    events,
    hasMore: raw.pagination?.hasMore ?? false,
    nextCursor: raw.pagination?.nextCursor,
  };
}
