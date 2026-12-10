import { useEffect, useMemo, useRef, useState } from 'react';
import { Button, Input, Modal } from '@vyzorix/ui';
import { useCommandResult, useSendCommand } from '@/hooks/commands/use-commands';
import { describeError } from '@/lib/error';

export interface AdbToggleDialogProps {
  imei: string;
  isOpen: boolean;
  onDismiss: () => void;
}

interface ShellProvisioning {
  state?: string;
  step?: string;
  done?: string[];
  error?: string;
  host?: string;
  serial?: string;
}

type Kind = 'status' | 'enable' | 'disable';

export function AdbToggleDialog({ imei, isOpen, onDismiss }: AdbToggleDialogProps) {
  const send = useSendCommand();
  const [dispatchId, setDispatchId] = useState<string | undefined>(undefined);
  const [kind, setKind] = useState<Kind>('status');
  const [code, setCode] = useState('');
  const [host, setHost] = useState('');
  const [error, setError] = useState<string | null>(null);
  const result = useCommandResult(dispatchId);
  const command = result.data;
  const terminal = command ? ['completed', 'failed', 'cancelled'].includes(command.status) : false;
  const busy = send.isPending || (dispatchId !== undefined && !terminal);

  const start = async (
    commandType: 'SHELL_STATUS' | 'SHELL_ENABLE' | 'SHELL_DISABLE',
    params?: Record<string, unknown>,
  ) => {
    setError(null);
    try {
      const sent = await send.mutateAsync({ imei, commandType, params });
      setDispatchId(sent.dispatchId ?? undefined);
      setKind(commandType === 'SHELL_STATUS' ? 'status' : commandType === 'SHELL_ENABLE' ? 'enable' : 'disable');
    } catch (err) {
      setError(describeError(err));
    }
  };

  const opened = useRef(false);
  useEffect(() => {
    if (!isOpen) {
      opened.current = false;
      setError(null);
      return;
    }
    if (opened.current) return;
    opened.current = true;
    void start('SHELL_STATUS');
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isOpen]);

  const provisioning = useMemo<ShellProvisioning | null>(() => {
    if (kind !== 'status' || !command || command.status !== 'completed') return null;
    const raw = command.result?.output ?? command.result?.message ?? '';
    try {
      return JSON.parse(raw) as ShellProvisioning;
    } catch {
      return null;
    }
  }, [kind, command]);

  const outcome = useMemo(() => {
    if (kind === 'status' || !command || !terminal) return null;
    if (command.status === 'failed') {
      return command.failureReason || command.result?.message || 'The device reported a failure.';
    }
    return command.result?.message ?? command.result?.output ?? 'Done.';
  }, [kind, command, terminal]);

  return (
    <Modal title="Wireless ADB" isOpen={isOpen} onDismiss={onDismiss} width={520}>
      <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
        <p style={{ margin: 0 }}>
          The tier-2 shell runs <code>adb shell</code> as uid 2000 in the container. Enable it with the
          6-digit pairing code from the device: Developer options → Wireless debugging → “Pair device
          with pairing code”.
        </p>

        <dl style={{ display: 'grid', gridTemplateColumns: 'auto 1fr', gap: '4px 12px', margin: 0 }}>
          <dt>State</dt>
          <dd style={{ margin: 0 }}>{provisioning?.state ?? (kind === 'status' && !terminal ? 'Reading…' : '—')}</dd>
          <dt>Step</dt>
          <dd style={{ margin: 0 }}>{provisioning?.step ?? '—'}</dd>
          <dt>Serial</dt>
          <dd style={{ margin: 0 }}>{provisioning?.serial || '—'}</dd>
          <dt>Host</dt>
          <dd style={{ margin: 0 }}>{provisioning?.host || '—'}</dd>
        </dl>

        {error ? (
          <p role="alert" style={{ margin: 0, color: 'var(--vyzorix-color-error, #e5484d)' }}>
            {error}
          </p>
        ) : null}
        {outcome ? <p role="status" style={{ margin: 0 }}>{outcome}</p> : null}

        <label style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
          <span>Pairing code</span>
          <Input
            value={code}
            onChange={(event) => setCode(event.target.value.replace(/[^0-9]/g, '').slice(0, 6))}
            placeholder="123456"
            inputMode="numeric"
            autoComplete="one-time-code"
            aria-label="Pairing code"
            disabled={busy}
          />
        </label>
        <label style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
          <span>Host (optional)</span>
          <Input
            value={host}
            onChange={(event) => setHost(event.target.value)}
            placeholder="ip:port"
            aria-label="Host"
            disabled={busy}
          />
        </label>

        <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
          <Button
            variant="primary"
            size="sm"
            disabled={busy || code.length !== 6}
            loading={busy && kind === 'enable'}
            onClick={() =>
              void start('SHELL_ENABLE', { code, ...(host.trim() ? { host: host.trim() } : {}) })
            }
          >
            Enable ADB
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabled={busy}
            loading={busy && kind === 'disable'}
            onClick={() => void start('SHELL_DISABLE')}
          >
            Disable ADB
          </Button>
          <Button variant="secondary" size="sm" disabled={busy} onClick={() => void start('SHELL_STATUS')}>
            Refresh
          </Button>
        </div>
      </div>
    </Modal>
  );
}
