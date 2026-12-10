import { describe, it, expect, beforeEach, vi } from 'vitest';
import { render, screen, act } from '@testing-library/react';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { useConnectivityStore } from '@/stores/connectivity-store';
import { OfflineBanner } from '@/ui/components/connectivity/offline-banner';

function renderBanner() {
  return render(
    <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
      <OfflineBanner />
    </ThemeContext.Provider>,
  );
}

function setState(partial: Record<string, unknown>) {
  act(() => useConnectivityStore.setState(partial));
}

describe('OfflineBanner', () => {
  beforeEach(() => {
    useConnectivityStore.setState({
      isOnline: true,
      serverReachable: true,
      checked: true,
      wasOnline: true,
      lastChecked: Date.now(),
      queueSize: 0,
      queuedRequests: [],
      isChecking: false,
      isFlushing: false,
      checkConnectivity: vi.fn(async () => false),
      flushQueue: vi.fn(async () => {}),
      clearQueue: vi.fn(),
    });
  });

  it('shows nothing while the network and the server are fine', () => {
    renderBanner();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('stays silent until connectivity has actually been checked', () => {
    setState({ checked: false, isOnline: false, serverReachable: false });
    renderBanner();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();

    setState({ checked: true });
    expect(screen.getByText('No network — you are offline')).toBeInTheDocument();
  });

  it('shows the offline banner when the network is down', () => {
    renderBanner();
    setState({ isOnline: false, serverReachable: false });

    expect(screen.getByText('No network — you are offline')).toBeInTheDocument();
    expect(screen.getByText(/This device has no network connection/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /retry now/i })).toBeInTheDocument();
  });

  it('does not call a server outage a network outage', () => {
    renderBanner();
    setState({ isOnline: true, serverReachable: false });

    expect(screen.getByText('Cannot reach the Vyzorix server')).toBeInTheDocument();
    expect(screen.getByText(/network connection is working/)).toBeInTheDocument();
    expect(screen.queryByText('No network — you are offline')).not.toBeInTheDocument();
  });

  it('names the queued work so a person knows it is not lost', () => {
    renderBanner();
    setState({ isOnline: false, serverReachable: false, queueSize: 3 });

    expect(screen.getByText(/3 changes are waiting/)).toBeInTheDocument();
  });

  it('confirms network recovery', () => {
    renderBanner();
    setState({ isOnline: false, serverReachable: false });
    expect(screen.getByText('No network — you are offline')).toBeInTheDocument();

    setState({ isOnline: true, serverReachable: true });

    expect(screen.getByText('Back online')).toBeInTheDocument();
    expect(useConnectivityStore.getState().flushQueue).toHaveBeenCalled();
  });

  it('confirms server recovery separately', () => {
    renderBanner();
    setState({ isOnline: true, serverReachable: false });
    expect(screen.getByText('Cannot reach the Vyzorix server')).toBeInTheDocument();

    setState({ serverReachable: true });

    expect(screen.getByText('Server reachable again')).toBeInTheDocument();
    expect(screen.queryByText('Back online')).not.toBeInTheDocument();
  });

  it('dismisses the recovery notice on its own after three seconds', () => {
    vi.useFakeTimers();
    try {
      renderBanner();
      setState({ isOnline: true, serverReachable: false });
      expect(screen.getByText('Cannot reach the Vyzorix server')).toBeInTheDocument();

      setState({ serverReachable: true });
      expect(screen.getByText('Server reachable again')).toBeInTheDocument();

      act(() => {
        vi.advanceTimersByTime(3000);
      });

      expect(screen.queryByText('Server reachable again')).not.toBeInTheDocument();
    } finally {
      vi.useRealTimers();
    }
  });

  it('lets a person dismiss the banner without changing connectivity', () => {
    renderBanner();
    setState({ isOnline: false, serverReachable: false });

    act(() => screen.getByRole('button', { name: /dismiss/i }).click());

    expect(screen.queryByText('No network — you are offline')).not.toBeInTheDocument();
    expect(useConnectivityStore.getState().isOnline).toBe(false);
  });
});
