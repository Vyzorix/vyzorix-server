// Wire -> domain normalisers shared by the REST hooks.
//
// The GraphQL transport mapped the same wire shapes; with it gone these
// stay as the single place that turns REST payloads into domain objects.

import type { Command, CommandResponse } from '@vyzorix/api-client';

function toDate(value?: string | null): Date {
  if (!value) return new Date();
  return new Date(value);
}

export function normalizeWireCommand(raw: CommandResponse): Command {
  const createdAt = toDate(raw.serverTime ? String(raw.serverTime) : undefined);
  return {
    id: raw.id ?? raw.command ?? '',
    dispatchId: raw.dispatchId ?? '',
    deviceId: raw.deviceId ?? '',
    command: raw.command ?? '',
    status: (raw.status ?? 'pending') as Command['status'],
    failureReason: '',
    args: {},
    createdAt,
    updatedAt: createdAt,
  };
}
