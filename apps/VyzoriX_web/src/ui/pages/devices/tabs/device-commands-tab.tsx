import { useState } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { Button, LoadingPlaceholder, Tag, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import type { CommandParams, PresetCommandType } from '@/hooks/commands/use-commands';
import {
  useCancelCommand,
  useCommandHistory,
  usePendingCommands,
  useRetryCommand,
} from '@/hooks/commands/use-commands';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';
import { DeviceSurfaceAction } from '@/ui/components/shared/permission-action';
import { filterTableStyles } from '@/ui/components/shared/table';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { DeviceCard } from '../device-detail/overview/device-card';
import { DeviceCommandConfirmModal } from '../modals/device-command-confirm-modal';

export interface DeviceCommandsTabProps {
  imei: string;
}

interface Preset {
  value: PresetCommandType;
  label: string;
  description: string;
  params?: CommandParams;
}

const PRESET_COMMANDS: Preset[] = [
  { value: 'WAKE_UP_UPDATER', label: 'Wake updater', description: 'Ask the updater to check in.' },
  { value: 'CHECK_UPDATE', label: 'Check for updates', description: 'Trigger an update check on the device.' },
  {
    value: 'SHELL_EXEC',
    label: 'Status check',
    description: 'Run a read-only status command and read the output.',
    params: { cmd: 'uname -a; uptime; getprop ro.build.version.release; getprop ro.product.model' },
  },
];

const ACTIVE_STATUSES = new Set(['pending', 'delivered']);

/** A failure the device reported because its shell/PTY session went away. */
const SHELL_EXPIRY = /(session[ _]expired|idle[ _]timeout|pty.*(closed|expired)|shell.*(closed|expired))/i;

function isShellExpiry(reason: string | undefined): boolean {
  return Boolean(reason && SHELL_EXPIRY.test(reason));
}

export function DeviceCommandsTab({ imei }: DeviceCommandsTabProps) {
  const styles = useStyles2(getStyles);
  const table = useStyles2(filterTableStyles);
  const navigate = useNavigate();
  const history = useCommandHistory(imei, { limit: 20 });
  const pending = usePendingCommands(imei);
  const cancel = useCancelCommand();
  const retry = useRetryCommand();
  const [selected, setSelected] = useState<Preset | null>(null);

  const doCancel = async (dispatchId: string) => {
    try {
      await cancel.mutateAsync(dispatchId);
      notifySuccess('Command cancelled', dispatchId);
    } catch (err) {
      notifyError('Could not cancel the command', describeError(err));
    }
  };

  const doRetry = async (dispatchId: string) => {
    try {
      await retry.mutateAsync(dispatchId);
      notifySuccess('Command retried', dispatchId);
    } catch (err) {
      notifyError('Could not retry the command', describeError(err));
    }
  };

  return (
    <div className={styles.stack}>
      <DeviceCard title="Send a command">
        <div className={styles.grid}>
          {PRESET_COMMANDS.map((command) => (
            <DeviceSurfaceAction key={command.label} surface="commands" level="write">
              <button
                type="button"
                className={styles.commandButton}
                onClick={() => setSelected(command)}
              >
                <span className={styles.commandLabel}>{command.label}</span>
                <span className={styles.commandDescription}>{command.description}</span>
              </button>
            </DeviceSurfaceAction>
          ))}
        </div>
        <p className={styles.muted}>
          Interactive commands run in the Terminal, where the shell session is recorded.
        </p>
      </DeviceCard>

      <DeviceCard title="Pending">
        {pending.isLoading ? <LoadingPlaceholder text="Loading pending commands…" /> : null}
        {!pending.isLoading && (pending.data ?? []).length === 0 ? (
          <span className={styles.muted}>No pending commands.</span>
        ) : null}
        {(pending.data ?? []).length > 0 ? (
          <ul className={styles.pendingList}>
            {(pending.data ?? []).map((command) => (
              <li key={command.dispatchId} className={styles.pendingItem}>
                <div className={styles.pendingCopy}>
                  <span className={styles.commandLabel}>{command.command}</span>
                  <span className={styles.muted}>
                    {command.status} · {formatDateTime(command.createdAt.getTime())}
                  </span>
                </div>
                <DeviceSurfaceAction surface="commands" level="delete">
                  <Button
                    variant="secondary"
                    size="sm"
                    loading={cancel.isPending}
                    onClick={() => command.dispatchId && void doCancel(command.dispatchId)}
                  >
                    Cancel
                  </Button>
                </DeviceSurfaceAction>
              </li>
            ))}
          </ul>
        ) : null}
      </DeviceCard>

      <DeviceCard title="History">
        {history.isLoading ? <LoadingPlaceholder text="Loading command history…" /> : null}
        {(history.data?.commands ?? []).length > 0 ? (
          <div className={table.wrapper}>
            <table className={table.table}>
              <thead>
                <tr>
                  <th className={table.headCell}>Command</th>
                  <th className={table.headCell}>Status</th>
                  <th className={table.headCell}>Sent</th>
                  <th className={table.headCell}>Completed</th>
                  <th className={table.headCell}>Latency</th>
                  <th className={table.headCell}>Detail</th>
                  <th className={table.headCell}>Actions</th>
                </tr>
              </thead>
              <tbody>
                {(history.data?.commands ?? []).map((command) => {
                  const dispatchId = command.dispatchId ?? '';
                  const status = command.status ?? '';
                  return (
                    <tr key={command.id ?? dispatchId}>
                      <td className={table.cell}>{command.command ?? '—'}</td>
                      <td className={table.cell}>
                        <Tag name={status || 'unknown'} />
                      </td>
                      <td className={table.cell}>{formatDateTime(command.createdAt)}</td>
                      <td className={table.cell}>{formatDateTime(command.completedAt)}</td>
                      <td className={table.cell}>
                        {command.latencyMs !== undefined ? `${command.latencyMs} ms` : '—'}
                      </td>
                      <td className={table.cell}>
                        {isShellExpiry(command.failureReason) ? (
                          <span className={styles.shellExpired}>Shell session expired</span>
                        ) : command.failureReason ? (
                          <span className={styles.failure} title={command.failureReason}>
                            {command.failureReason}
                          </span>
                        ) : (
                          '—'
                        )}
                      </td>
                      <td className={table.cell}>
                        <div className={table.actions}>
                          {ACTIVE_STATUSES.has(status) ? (
                            <DeviceSurfaceAction surface="commands" level="delete">
                              <Button
                                variant="secondary"
                                size="sm"
                                onClick={() => void doCancel(dispatchId)}
                              >
                                Cancel
                              </Button>
                            </DeviceSurfaceAction>
                          ) : null}
                          {status === 'failed' && isShellExpiry(command.failureReason) ? (
                            <Button
                              variant="secondary"
                              size="sm"
                              onClick={() => void navigate({ to: '/app/terminal', search: { imei } as never })}
                            >
                              Reopen terminal
                            </Button>
                          ) : null}
                          {status === 'failed' && !isShellExpiry(command.failureReason) ? (
                            <DeviceSurfaceAction surface="commands" level="write">
                              <Button
                                variant="secondary"
                                size="sm"
                                onClick={() => void doRetry(dispatchId)}
                              >
                                Retry
                              </Button>
                            </DeviceSurfaceAction>
                          ) : null}
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        ) : null}
        {!history.isLoading && (history.data?.commands ?? []).length === 0 ? (
          <span className={styles.muted}>No commands sent yet.</span>
        ) : null}
      </DeviceCard>

      {selected ? (
        <DeviceCommandConfirmModal
          imei={imei}
          command={selected.value}
          params={selected.params}
          isOpen
          onClose={() => setSelected(null)}
        />
      ) : null}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))',
    gap: theme.spacing(1),
  }),
  commandButton: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'flex-start',
    gap: 4,
    padding: theme.spacing(1.5),
    borderRadius: theme.shape.radius.default,
    border: '1px solid transparent',
    background: theme.colors.primary.main,
    color: theme.colors.primary.contrastText,
    fontFamily: 'inherit',
    textAlign: 'left',
    cursor: 'pointer',
    '& span': { color: theme.colors.primary.contrastText },
    '& span:last-of-type': { opacity: 0.8 },
    '&:hover': { background: theme.colors.primary.mainEmphasis },
  }),
  commandLabel: css({ fontSize: theme.typography.sm.fontSize, fontWeight: theme.typography.fontWeightMedium }),
  commandDescription: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  pendingList: css({ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column', gap: 8 }),
  pendingItem: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
  }),
  pendingCopy: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 0 }),
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  failure: css({
    display: 'inline-block',
    maxWidth: 260,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
    color: theme.colors.error.text,
    fontSize: theme.typography.sm.fontSize,
  }),
  shellExpired: css({
    color: theme.colors.warning.text,
    fontSize: theme.typography.sm.fontSize,
  }),
});
