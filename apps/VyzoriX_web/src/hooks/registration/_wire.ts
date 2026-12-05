// Wire -> domain normalisers shared by the REST hooks.
//
// The GraphQL transport mapped the same wire shapes; with it gone these
// stay as the single place that turns REST payloads into domain objects.

import type { AckResult, InboxEntry, InboxStatus, RegisteredDevice } from '@vyzorix/api-client';

interface RawInboxEntryFields {
  id?: string;
  imei?: string;
  deviceName?: string;
  deviceClass?: string;
  model?: string;
  manufacturer?: string;
  osVersion?: string;
  appVersion?: string;
  fcmToken?: string;
  firebaseInstallId?: string;
  status?: InboxStatus | string;
  acknowledgedAt?: number | null;
  approvingAt?: number | null;
  approvedAt?: number | null;
  rejectedAt?: number | null;
  notes?: string | null;
  userId?: string | null;
  createdAt?: number;
}

interface RawPaginationFields {
  page?: number;
  limit?: number;
  total?: number;
  totalPages?: number;
  total_pages?: number;
}

function toDate(value: number | null | undefined): Date | null {
  if (!value) return null;
  return new Date(value > 1e12 ? value : value * 1000);
}

export function normalizeInboxEntry(raw: RawInboxEntryFields): InboxEntry {
  return {
    id: raw.id ?? '',
    imei: raw.imei ?? '',
    deviceName: raw.deviceName ?? '',
    deviceClass: raw.deviceClass ?? '',
    model: raw.model ?? '',
    manufacturer: raw.manufacturer ?? '',
    osVersion: raw.osVersion ?? '',
    appVersion: raw.appVersion ?? '',
    fcmToken: raw.fcmToken ?? '',
    firebaseInstallId: raw.firebaseInstallId ?? '',
    status: (raw.status ?? 'pending') as InboxStatus,
    acknowledgedAt: toDate(raw.acknowledgedAt),
    approvingAt: toDate(raw.approvingAt),
    approvedAt: toDate(raw.approvedAt),
    rejectedAt: toDate(raw.rejectedAt),
    notes: raw.notes ?? null,
    userId: raw.userId ?? null,
    createdAt: toDate(raw.createdAt) ?? new Date(),
  };
}

export function normalizeRegisteredDevice(raw: {
  id?: string;
  imei?: string;
  device_name?: string;
  model?: string;
  manufacturer?: string;
  app_version?: string;
  status?: string;
  registered_at?: number;
  last_seen?: number;
  online?: boolean;
}): RegisteredDevice {
  return {
    id: raw.id ?? '',
    imei: raw.imei ?? '',
    deviceName: raw.device_name ?? '',
    model: raw.model ?? '',
    manufacturer: raw.manufacturer ?? '',
    osVersion: '',
    appVersion: raw.app_version ?? '',
    status: (raw.status ?? 'offline') as RegisteredDevice['status'],
    registeredAt: toDate(raw.registered_at),
    lastSeen: toDate(raw.last_seen),
    online: raw.online ?? false,
  };
}

export function normalizeAckResult(raw: {
  id?: string;
  imei?: string;
  status?: string;
  acknowledgedAt?: number | null;
  approvingAt?: number | null;
  approvedAt?: number | null;
  rejectedAt?: number | null;
  fcmPushSent?: boolean;
  notes?: string | null;
}): AckResult {
  return {
    id: raw.id ?? '',
    imei: raw.imei ?? '',
    status: (raw.status ?? 'pending') as InboxStatus,
    acknowledgedAt: toDate(raw.acknowledgedAt),
    approvingAt: toDate(raw.approvingAt),
    approvedAt: toDate(raw.approvedAt),
    rejectedAt: toDate(raw.rejectedAt),
    fcmPushSent: raw.fcmPushSent ?? false,
    notes: raw.notes ?? null,
  };
}

export type { RawInboxEntryFields, RawPaginationFields };
