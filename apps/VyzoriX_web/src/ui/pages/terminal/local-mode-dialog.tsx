import { useCallback, useEffect, useState } from 'react';
import { Button, Modal } from '@vyzorix/ui';
import { describeError } from '@/lib/error';
import { requestTerminalConfirmation } from '@/lib/terminal/confirmation';
import {
  LOCAL_ORIGIN,
  LOCAL_PORT,
  getLocalGrant,
  mintLocalGrant,
  probeLocal,
  revokeLocalAccess,
  type LocalGrant,
} from '@/lib/terminal/local-mode';

export interface LocalModeDialogProps {
  deviceId: string;
  isOpen: boolean;
  onDismiss: () => void;
  onChanged?: (state: 'enabled' | 'revoked') => void;
}

type ProbeState = 'probing' | 'available' | 'unavailable';

export function LocalModeDialog({ deviceId, isOpen, onDismiss, onChanged }: LocalModeDialogProps) {
  const [probeState, setProbeState] = useState<ProbeState>('probing');
  const [grant, setGrant] = useState<LocalGrant | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const check = useCallback(async (force = false) => {
    setProbeState('probing');
    setError(null);
    try {
      const ok = await probeLocal(force);
      setProbeState(ok ? 'available' : 'unavailable');
      setGrant(getLocalGrant());
    } catch (err) {
      setProbeState('unavailable');
      setError(describeError(err));
    }
  }, []);

  useEffect(() => {
    if (!isOpen) return;
    setGrant(getLocalGrant());
    setNotice(null);
    void check();
  }, [isOpen, check]);

  const enable = async () => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const next = await mintLocalGrant(deviceId, () => requestTerminalConfirmation(deviceId));
      if (!next) {
        setProbeState('unavailable');
        setError(`Nothing answered on ${LOCAL_ORIGIN}. Start the local bridge and check again.`);

        return;
      }
      setGrant(next);
      setProbeState('available');
      setNotice('Local mode is enabled for this session.');
      onChanged?.('enabled');
    } catch (err) {
      setError(describeError(err));
    } finally {
      setBusy(false);
    }
  };

  const revoke = async () => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const revoked = await revokeLocalAccess(deviceId);
      setGrant(null);
      setNotice(revoked ? 'Local access revoked.' : 'Local access ended.');
      onChanged?.('revoked');
    } catch (err) {
      setError(describeError(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal title="Local mode" isOpen={isOpen} onDismiss={onDismiss} width={520}>
      <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
        <p style={{ margin: 0 }}>
          Local mode talks to the device over its loopback bridge instead of routing through the
          server. It is what the launcher, the file tree and the live terminal use when the bridge
          is reachable from this machine.
        </p>

        <dl style={{ display: 'grid', gridTemplateColumns: 'auto 1fr', gap: '4px 12px', margin: 0 }}>
          <dt>State</dt>
          <dd style={{ margin: 0 }}>
            {probeState === 'probing'
              ? 'Checking…'
              : probeState === 'available'
                ? grant
                  ? 'Enabled'
                  : 'Available'
                : 'Not available'}
          </dd>
          <dt>Port</dt>
          <dd style={{ margin: 0 }}>
            <code>{LOCAL_PORT}</code>
          </dd>
          <dt>Health check</dt>
          <dd style={{ margin: 0 }}>
            <code>{LOCAL_ORIGIN}/__local/health</code>
          </dd>
          {grant ? (
            <>
              <dt>Expires</dt>
              <dd style={{ margin: 0 }}>
                {grant.expiresAt ? new Date(grant.expiresAt).toLocaleString() : 'session only'}
              </dd>
            </>
          ) : null}
        </dl>

        {probeState === 'unavailable' ? (
          <p style={{ margin: 0, color: 'var(--vyzorix-color-text-secondary, #8b8b8b)' }}>
            Check that the local bridge is running on this machine and that{' '}
            <code>127.0.0.1:{LOCAL_PORT}</code> answers. The console checks{' '}
            <code>{LOCAL_ORIGIN}/__local/health</code>; a connection refused means the port is not
            forwarded or the bridge is stopped.
          </p>
        ) : null}

        {error ? (
          <p role="alert" style={{ margin: 0, color: 'var(--vyzorix-color-error, #e5484d)' }}>
            {error}
          </p>
        ) : null}
        {notice ? (
          <p role="status" style={{ margin: 0 }}>
            {notice}
          </p>
        ) : null}

        <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
          {grant ? (
            <Button variant="secondary" size="sm" disabled={busy} loading={busy} onClick={() => void revoke()}>
              Revoke local access
            </Button>
          ) : (
            <Button
              variant="primary"
              size="sm"
              disabled={busy || probeState !== 'available'}
              loading={busy}
              onClick={() => void enable()}
            >
              Enable local mode
            </Button>
          )}
          <Button variant="secondary" size="sm" disabled={busy} onClick={() => void check(true)}>
            Check again
          </Button>
          <Button variant="secondary" size="sm" fill="text" disabled={busy} onClick={onDismiss}>
            Done
          </Button>
        </div>
      </div>
    </Modal>
  );
}
