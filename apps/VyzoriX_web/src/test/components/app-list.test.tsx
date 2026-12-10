import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { AppList } from '@/ui/pages/apps/app-list';
import type { AppSupervisor, HostedApp } from '@/lib/apps/types';

const running: HostedApp = {
  name: 'demo',
  desired: {
    name: 'demo',
    cmd: '/home/apps/demo/run.sh',
    dir: '/home/apps/demo',
    autostart: true,
    purge: false,
    envKeys: ['TZ'],
    secrets: [],
    artifacts: [],
  },
  observed: {
    state: 'running',
    restarts: 2,
    autostart: true,
    exposure: { mode: 'loopback', tokenRequired: false },
  },
  drift: { state: 'in_sync' },
  actions: ['logs', 'events', 'stop', 'restart', 'unexpose'],
};

const drifted: HostedApp = {
  name: 'wiki',
  observed: { state: 'stopped', restarts: 0, autostart: false },
  drift: { state: 'app_changed', detail: 'app wiki: expected aaaa, running bbbb' },
  actions: ['start', 'expose'],
};

function renderList(
  apps: HostedApp[],
  options: { canWrite?: boolean; supervisor?: AppSupervisor } = {},
) {
  const handlers = { onControl: vi.fn(), onExpose: vi.fn(), onUnexpose: vi.fn() };
  render(
    <ThemeContext.Provider value={getThemeById('dark')}>
      <AppList
        apps={apps}
        supervisor={options.supervisor ?? { reachable: true }}
        stale={false}
        configVersion={3}
        onOpen={() => {}}
        busy={false}
        canWrite={options.canWrite ?? true}
        {...handlers}
      />
    </ThemeContext.Provider>,
  );
  return handlers;
}

describe('AppList', () => {
  it('renders the state and drift of a running app', () => {
    renderList([running]);
    expect(screen.getByText('demo')).toBeInTheDocument();
    expect(screen.getByText('Running')).toBeInTheDocument();
    expect(screen.getByText('In sync')).toBeInTheDocument();
  });

  it('offers stop, restart and unexpose for a running exposed app', () => {
    renderList([running]);
    expect(screen.getByRole('button', { name: 'Stop' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Restart' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Unexpose' })).toBeInTheDocument();
  });

  it('calls the control handler when Stop is clicked', async () => {
    const handlers = renderList([running]);
    await userEvent.click(screen.getByRole('button', { name: 'Stop' }));
    expect(handlers.onControl).toHaveBeenCalledWith('demo', 'stop');
  });

  it('offers start and expose for a stopped app and shows the drift detail', () => {
    renderList([drifted]);
    expect(screen.getByText('wiki')).toBeInTheDocument();
    expect(screen.getByText('Stopped')).toBeInTheDocument();
    expect(screen.getByText('App changed')).toBeInTheDocument();
    expect(screen.getByText('app wiki: expected aaaa, running bbbb')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Start' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Expose' })).toBeInTheDocument();
  });

  it('hides write actions without permission', () => {
    renderList([running], { canWrite: false });
    expect(screen.queryByRole('button', { name: 'Stop' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Unexpose' })).not.toBeInTheDocument();
  });

  it('shows the unreachable banner while keeping the cached apps', () => {
    renderList([running], { supervisor: { reachable: false } });
    expect(screen.getByText('Supervisor unreachable')).toBeInTheDocument();
    expect(screen.getByText('demo')).toBeInTheDocument();
  });
});
