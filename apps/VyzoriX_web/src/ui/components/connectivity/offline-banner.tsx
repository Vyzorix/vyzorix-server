import { useEffect, useState } from 'react';
import { Button, ConnectionBanner } from '@vyzorix/ui';
import { useConnectivity } from '@/hooks/connectivity';

const RECOVERED_VISIBLE_MS = 3000;

type Failure = 'offline' | 'unreachable';

export function OfflineBanner() {
  const { isOnline, serverReachable, checked, queueSize, checkConnectivity, isChecking, flushQueue } =
    useConnectivity();
  const [dismissed, setDismissed] = useState(false);
  const [lastFailure, setLastFailure] = useState<Failure | null>(null);
  const [recovered, setRecovered] = useState<Failure | null>(null);

  const failure: Failure | null = !isOnline ? 'offline' : !serverReachable ? 'unreachable' : null;

  useEffect(() => {
    if (!checked) return;

    if (failure) {
      setLastFailure(failure);
      setRecovered(null);
      setDismissed(false);

      return;
    }

    if (!lastFailure) return;

    void flushQueue();
    setRecovered(lastFailure);
    setLastFailure(null);
  }, [checked, failure, lastFailure, flushQueue]);

  useEffect(() => {
    if (!recovered) return;
    const timer = setTimeout(() => setRecovered(null), RECOVERED_VISIBLE_MS);

    return () => clearTimeout(timer);
  }, [recovered]);

  if (dismissed || !checked) return null;

  const retry = (
    <Button
      variant="secondary"
      size="sm"
      icon="refresh-cw"
      onClick={() => void checkConnectivity()}
      loading={isChecking}
    >
      {isChecking ? 'Checking…' : 'Retry now'}
    </Button>
  );

  if (failure === 'offline') {
    return (
      <ConnectionBanner
        tone="offline"
        title="No network — you are offline"
        detail={
          queueSize > 0
            ? `${queueSize} ${queueSize === 1 ? 'change is' : 'changes are'} waiting and will be sent when the network is back.`
            : 'This device has no network connection. Reconnect Wi-Fi or mobile data, then retry. Nothing you have already saved is lost.'
        }
        actions={retry}
        onDismiss={() => setDismissed(true)}
      />
    );
  }

  if (failure === 'unreachable') {
    return (
      <ConnectionBanner
        tone="recovering"
        title="Cannot reach the Vyzorix server"
        detail={
          queueSize > 0
            ? `Your network is connected, but the server is not responding. ${queueSize} ${queueSize === 1 ? 'change is' : 'changes are'} waiting and will be sent when it is reachable.`
            : 'Your network connection is working, but the Vyzorix server is not responding. We will keep retrying.'
        }
        actions={retry}
        onDismiss={() => setDismissed(true)}
      />
    );
  }

  if (recovered === 'offline') {
    return (
      <ConnectionBanner
        tone="online"
        title="Back online"
        detail="Your network connection was restored."
      />
    );
  }

  if (recovered === 'unreachable') {
    return (
      <ConnectionBanner
        tone="online"
        title="Server reachable again"
        detail="The connection to Vyzorix is working."
      />
    );
  }

  return null;
}
