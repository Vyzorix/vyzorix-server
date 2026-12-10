import { useEffect, useState } from 'react';
import { css } from '@emotion/css';
import { LoadingPlaceholder, Tabs, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { DeviceSelect } from '@/ui/components/shared/device-selector';
import { useDeviceSurface } from '@/ui/components/shared/permission-action';
import { usePolicyAction } from '@/ui/components/shared/policy-action';
import { PolicySurface } from '@/ui/components/shared/policy-surface';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { DevicePicker } from './device-picker';
import { FilesTab } from './files';
import { LimitsTab } from './limits-tab';
import { RecordingsTab } from './recordings-tab';
import { SessionTab } from './session-tab';
import { TerminalGuide } from './terminal-guide';
import { TerminalHint } from './terminal-hint';
import { openInTerminal } from '@/lib/terminal/terminal-bridge';
import { TERMINAL_TABS, type TerminalTab } from './terminal-tabs';

export type { TerminalTab } from './terminal-tabs';

export interface TerminalPageProps {
  tab: TerminalTab;
  device: string | null;
  onTabChange: (tab: TerminalTab) => void;
  onDeviceChange: (device: string | null) => void;
}

const LAST_DEVICE_KEY = 'vyzorix.terminal.lastDevice';

function readLastDevice(): string | null {
  try {
    const value = window.localStorage.getItem(LAST_DEVICE_KEY);
    return value && value.length > 0 ? value : null;
  } catch {
    return null;
  }
}

function rememberDevice(device: string | null): void {
  if (!device) return;
  try {
    window.localStorage.setItem(LAST_DEVICE_KEY, device);
  } catch {}
}

export function TerminalPage({ tab, device, onTabChange, onDeviceChange }: TerminalPageProps) {
  const styles = useStyles2(getStyles);
  const surface = useDeviceSurface('terminal');
  const paused = usePolicyAction('paused');
  const mfa = usePolicyAction('mfa');
  const policy = paused.enforced ? 'paused' : mfa.enforced ? 'mfa' : null;

  const [lastDevice, setLastDevice] = useState<string | null>(readLastDevice);

  const activeDevice = device ?? lastDevice;
  const [mountedDevice, setMountedDevice] = useState<string | null>(activeDevice);
  const [sessionMounted, setSessionMounted] = useState(false);

  useEffect(() => {
    if (!device) return;
    rememberDevice(device);
    setLastDevice(device);
  }, [device]);

  useEffect(() => {
    if (activeDevice) setMountedDevice(activeDevice);
  }, [activeDevice]);

  useEffect(() => {
    if (tab === 'session' && surface.write && activeDevice) setSessionMounted(true);
  }, [tab, surface.write, activeDevice]);

  const handleOpenTerminal = (path: string) => {
    const sent = openInTerminal(path);
    if (sent) onTabChange('session');
    return sent;
  };

  const handleDeviceChange = (next: string | null) => {
    rememberDevice(next);
    if (next) setLastDevice(next);
    onDeviceChange(next);
  };

  const content = () => {
    if (tab === 'guide') {
      return <TerminalGuide onOpenSession={() => onTabChange('session')} />;
    }
    if (tab === 'limits') {
      return <LimitsTab />;
    }

    const loading = surface.isLoading && !mountedDevice;
    const noAccess = !surface.isLoading && !surface.allowed;
    const needsDevice = !surface.isLoading && surface.allowed && !activeDevice;
    const readOnly = tab === 'session' && surface.allowed && !surface.isLoading && !surface.write;
    const sessionVisible =
      tab === 'session' && surface.allowed && surface.write && Boolean(mountedDevice);

    return (
      <>
        {loading ? <LoadingPlaceholder text="Checking access…" /> : null}
        {noAccess ? (
          <EmptySurface
            illustration="access"
            title="No terminal access"
            detail="Your role does not include the terminal. Ask an organisation administrator if you need a shell on this device."
          />
        ) : null}
        {needsDevice ? <DevicePicker onSelect={handleDeviceChange} /> : null}
        {readOnly ? (
          <EmptySurface
            illustration="access"
            title="Read-only terminal access"
            detail="Your role can see this device but cannot open a shell. Files stay available on the Files tab."
          />
        ) : null}

        {mountedDevice && sessionMounted ? (
          <div className={styles.tabPanel} style={{ display: sessionVisible ? 'flex' : 'none' }}>
            <SessionTab key={mountedDevice} deviceId={mountedDevice} visible={sessionVisible} />
          </div>
        ) : null}

        {tab === 'files' && activeDevice && surface.allowed && !surface.isLoading ? (
          <div className={styles.tabPanel}>
            <FilesTab key={activeDevice} deviceId={activeDevice} onOpenTerminal={handleOpenTerminal} />
          </div>
        ) : null}

        {tab === 'recordings' && activeDevice && surface.allowed && !surface.isLoading ? (
          <div className={styles.tabPanel}>
            <RecordingsTab deviceId={activeDevice} />
          </div>
        ) : null}
      </>
    );
  };

  return (
    <Page
      title="Terminal"
      subTitle="A shell on a device"
      actions={
        activeDevice && tab !== 'limits' && tab !== 'guide' && surface.allowed ? (
          <div className={styles.device}>
            <DeviceSelect value={activeDevice} onChange={handleDeviceChange} showSearch={false} ariaLabel="Selected device" />
          </div>
        ) : null
      }
    >
      <Tabs tabs={TERMINAL_TABS} value={tab} onChange={onTabChange} aria-label="Terminal sections" />
      <div className={styles.content}>
        {policy ? (
          <PolicySurface policy={policy} />
        ) : (
          <>
            {tab !== 'guide' ? (
              <TerminalHint tab={tab} onOpenGuide={() => onTabChange('guide')} />
            ) : null}
            {content()}
          </>
        )}
      </div>
    </Page>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  content: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    flex: 1,
    minHeight: 0,
    marginTop: theme.spacing(2),
  }),
  tabPanel: css({
    display: 'flex',
    flexDirection: 'column',
    flex: 1,
    minHeight: 0,
  }),
  device: css({ minWidth: 260 }),
});
