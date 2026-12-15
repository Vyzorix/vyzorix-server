import { useState } from 'react';
import { Button, Input, Modal, Text } from '@vyzorix/ui';
import type { TerminalApproval } from '@/hooks/terminal/use-terminal-approval';
import { describeError } from '@/lib/error';

export interface TerminalApprovalDialogProps {
  approval: TerminalApproval;
  isOpen: boolean;
}

/**
 * Shown when the organisation requires a second administrator before a terminal
 * opens. The caller either spends an approval they already have or asks for one.
 */
export function TerminalApprovalDialog({ approval, isOpen }: TerminalApprovalDialogProps) {
  const [reason, setReason] = useState('');
  const [error, setError] = useState<string | null>(null);

  const request = async () => {
    setError(null);
    try {
      await approval.request(reason.trim());
      setReason('');
    } catch (cause) {
      setError(describeError(cause));
    }
  };

  return (
    <Modal
      title="This terminal needs a second approval"
      isOpen={isOpen}
      onDismiss={() => undefined}
      width={520}
    >
      <Text variant="sm" color="secondary">
        The organisation requires a second administrator&apos;s approval before a terminal opens.
        An approval authorises one session on this device.
      </Text>

      {approval.approvals.length > 0 ? (
        <div>
          <Text weight="medium">Approvals you can use</Text>
          {approval.approvals.map((entry) => (
            <div key={entry.id}>
              <Text variant="sm" color="secondary">
                {entry.reason || 'No reason recorded'} · expires{' '}
                {entry.expires_at ? new Date(entry.expires_at).toLocaleString() : '—'}
              </Text>
              <Button
                variant="secondary"
                size="sm"
                onClick={() => entry.id && approval.choose(entry.id)}
              >
                Use this approval
              </Button>
            </div>
          ))}
        </div>
      ) : (
        <div>
          <Text weight="medium">Ask for an approval</Text>
          <Input
            value={reason}
            onChange={(event) => setReason(event.target.value)}
            placeholder="Why you need the terminal (at least 8 characters)"
            aria-label="Approval reason"
          />
          <Button
            variant="secondary"
            onClick={() => void request()}
            loading={approval.isRequesting}
            disabled={approval.isRequesting || reason.trim().length < 8}
          >
            Request approval
          </Button>
          <Text variant="sm" color="secondary">
            A different administrator must approve it. Then check again.
          </Text>
        </div>
      )}

      <div>
        <Button variant="secondary" size="sm" onClick={() => approval.refresh()}>
          Check again
        </Button>
      </div>

      {error ?? approval.error ? (
        <Text variant="sm" color="error">
          {error ?? approval.error}
        </Text>
      ) : null}
    </Modal>
  );
}
