import { useCallback, useMemo } from 'react';
import type { DeliveryChannelStatus } from '@vyzorix/api-client';
import { useGetAuthMeNotificationsChannels } from '@/generated-rq/notifications/notifications';

export type NotificationChannel = 'email' | 'webhook' | 'slack' | 'pagerduty' | 'opsgenie';

export interface ChannelAvailability {
  /** Server status per channel, keyed by the channel name. */
  statuses: Record<string, DeliveryChannelStatus>;
  isLoading: boolean;
  /** True unless the server explicitly reported the channel unavailable. */
  isAvailable: (channel: string) => boolean;
  /** Why the server reported the channel unavailable, when it did. */
  reasonFor: (channel: string) => string | undefined;
  emailAvailable: boolean;
}

/**
 * Single source of truth for delivery-channel availability.
 *
 * The server owns the answer because it owns the provider credentials (for
 * example `BREVO_API_KEY` for email). Every surface that can trigger a delivery
 * — contact-point test, notification preferences, invitations — reads this hook
 * so a missing provider greys the action out instead of failing after a click.
 *
 * Availability is instance-wide, so the query is shared through the React Query
 * cache rather than refetched per page.
 */
export function useChannelAvailability(): ChannelAvailability {
  const query = useGetAuthMeNotificationsChannels({
    query: {
      staleTime: 60_000,
      refetchInterval: 5 * 60_000,
      retry: 1,
    },
  });

  const statuses = useMemo(() => {
    const next: Record<string, DeliveryChannelStatus> = {};
    for (const status of query.data?.channels ?? []) {
      if (status.channel) next[status.channel] = status;
    }
    return next;
  }, [query.data]);

  // Fail open: a channel the server did not report (request failed, still
  // loading, or an older server) stays enabled. Only an explicit
  // `available: false` disables an action.
  const isAvailable = useCallback(
    (channel: string) => statuses[channel]?.available !== false,
    [statuses],
  );

  const reasonFor = useCallback((channel: string) => statuses[channel]?.reason, [statuses]);

  return {
    statuses,
    isLoading: query.isLoading,
    isAvailable,
    reasonFor,
    emailAvailable: isAvailable('email'),
  };
}

/** Copy for a disabled delivery action, or `undefined` when it can run. */
export function channelDisabledHint(
  availability: ChannelAvailability,
  channel: string,
): string | undefined {
  if (availability.isAvailable(channel)) return undefined;
  return availability.reasonFor(channel) ?? 'this channel is not available on this server';
}
