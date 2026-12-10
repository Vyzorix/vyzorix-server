import { useCallback, useMemo } from 'react';
import type { DeliveryChannelStatus } from '@vyzorix/api-client';
import { useGetAuthMeNotificationsChannels } from '@/generated-rq/notifications/notifications';

export type NotificationChannel = 'email' | 'webhook' | 'slack' | 'pagerduty' | 'opsgenie';

export interface ChannelAvailability {

  statuses: Record<string, DeliveryChannelStatus>;
  isLoading: boolean;

  isAvailable: (channel: string) => boolean;

  reasonFor: (channel: string) => string | undefined;
  emailAvailable: boolean;
}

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

export function channelDisabledHint(
  availability: ChannelAvailability,
  channel: string,
): string | undefined {
  if (availability.isAvailable(channel)) return undefined;
  return availability.reasonFor(channel) ?? 'this channel is not available on this server';
}
