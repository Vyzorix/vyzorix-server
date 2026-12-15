import { css } from '@emotion/css';
import { useState } from 'react';
import {
  Button,
  InfoBox,
  Input,
  LoadingPlaceholder,
  Tag,
  Text,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import {
  useErasureQueue,
  useResolveErasure,
  type ErasureRequest,
} from '@/hooks/organization/use-data-requests';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { PolicyLoadError } from './policy-surfaces';

function formatWhen(value: number | undefined): string {
  if (!value) return '—';
  return new Date(value).toLocaleString();
}

function statusColour(status: string | undefined): number {
  if (status === 'anonymised') return 2;
  if (status === 'rejected') return 5;

  return 1;
}

function PendingRow({
  request,
  onResolve,
  busy,
}: {
  request: ErasureRequest;
  onResolve: (id: string, status: 'anonymised' | 'rejected', resolution: string) => Promise<void>;
  busy: boolean;
}) {
  const styles = useStyles2(getStyles);
  const [resolution, setResolution] = useState('');

  const act = async (status: 'anonymised' | 'rejected') => {
    if (!request.id) return;
    await onResolve(request.id, status, resolution.trim());
  };

  return (
    <div className={styles.row}>
      <div className={styles.info}>
        <Text weight="medium">Member {request.user_id ?? '—'}</Text>
        <Text variant="sm" color="secondary">
          Requested {formatWhen(request.requested_at)}
          {request.reason ? ` · “${request.reason}”` : ''}
        </Text>
      </div>
      <Input
        value={resolution}
        onChange={(event) => setResolution(event.target.value)}
        placeholder="Resolution note (optional)"
        aria-label={`Resolution for ${request.id ?? 'request'}`}
        className={styles.resolution}
      />
      <div className={styles.buttons}>
        <Button
          variant="secondary"
          size="sm"
          disabled={busy}
          onClick={() => void act('anonymised')}
        >
          Anonymise
        </Button>
        <Button variant="secondary" size="sm" disabled={busy} onClick={() => void act('rejected')}>
          Reject
        </Button>
      </div>
    </div>
  );
}

export function DataRequestsTab() {
  const styles = useStyles2(getStyles);
  const queue = useErasureQueue();
  const { resolve, isResolving } = useResolveErasure();

  const onResolve = async (id: string, status: 'anonymised' | 'rejected', resolution: string) => {
    try {
      await resolve(id, status, resolution);
      notifySuccess(
        status === 'anonymised' ? 'Member anonymised' : 'Request rejected',
        status === 'anonymised'
          ? 'Their access-log identifiers and transparency log in this organisation are gone.'
          : 'The member keeps their data and the request is closed.',
      );
    } catch (error) {
      notifyError('Could not resolve the request', describeError(error));
    }
  };

  if (queue.isLoading) return <LoadingPlaceholder text="Loading erasure requests…" />;
  if (queue.isError) {
    return (
      <PolicyLoadError
        subject="erasure requests"
        error={queue.error}
        onRetry={() => void queue.refetch()}
      />
    );
  }

  return (
    <div className={styles.stack}>
      <InfoBox title="Erasure requests">
        A member can ask for their personal identifiers to be erased. Anonymising clears their
        access-log identifiers and removes their transparency log in this organisation; the audit
        trail itself is never erased.
      </InfoBox>

      {queue.requests.length === 0 ? (
        <Text variant="sm" color="secondary">
          There are no erasure requests.
        </Text>
      ) : (
        <div className={styles.rows}>
          {queue.requests.map((request) =>
            request.status === 'pending' ? (
              <PendingRow
                key={request.id ?? request.requested_at}
                request={request}
                onResolve={onResolve}
                busy={isResolving}
              />
            ) : (
              <div key={request.id ?? request.requested_at} className={styles.row}>
                <div className={styles.info}>
                  <Text weight="medium">Member {request.user_id ?? '—'}</Text>
                  <Text variant="sm" color="secondary">
                    {request.resolution ? `${request.resolution} · ` : ''}
                    resolved {formatWhen(request.processed_at)}
                    {request.processed_by ? ` by ${request.processed_by}` : ''}
                  </Text>
                </div>
                <Tag name={request.status ?? 'resolved'} colorIndex={statusColour(request.status)} />
              </div>
            ),
          )}
        </div>
      )}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2.5) }),
  rows: css({ display: 'flex', flexDirection: 'column' }),
  row: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    padding: theme.spacing(1.5, 0),
    borderTop: `1px solid ${theme.colors.border.weak}`,
    flexWrap: 'wrap',
  }),
  info: css({ display: 'flex', flexDirection: 'column', gap: 2, flex: 1, minWidth: 220 }),
  resolution: css({ minWidth: 220 }),
  buttons: css({ display: 'flex', gap: theme.spacing(1) }),
});
