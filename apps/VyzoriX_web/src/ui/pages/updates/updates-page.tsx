import { css } from '@emotion/css';
import { Button, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useState } from 'react';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useSyncUpdates } from '@/hooks/updates';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { Page } from '@/ui/components/layout';
import { PermissionAction } from '@/ui/components/shared/permission-action';
import { PushUpdateDialog } from './components/push-update-dialog';
import { UpdatesChangelog } from './changelog/updates-changelog';
import { UpdatesOverview } from './overview/updates-overview';
import { UpdatePushDetail } from './pushes/update-push-detail';
import { UpdatesPushes } from './pushes/updates-pushes';
import { UpdatesVersions } from './versions/updates-versions';
import type { UpdatesPageProps } from './types';

export function UpdatesPage({ tab, pushId, onTabChange, onPushSelect, onPushBack }: UpdatesPageProps) {
  const styles = useStyles2(getStyles);
  const capabilities = useCapabilities();
  const sync = useSyncUpdates();
  const [pushOpen, setPushOpen] = useState(false);
  const [pushVersion, setPushVersion] = useState<string | undefined>();
  const canWrite = capabilities.can('updates.write', 'updates:*');

  const runSync = async () => {
    try {
      const result = await sync.mutateAsync();
      notifySuccess(
        'Sync started',
        result.versionsFound === undefined
          ? undefined
          : `${result.versionsFound} version(s) found`,
      );
    } catch (err) {
      notifyError('Could not start the sync', describeError(err));
    }
  };

  const openPush = (version?: string) => {
    setPushVersion(version);
    setPushOpen(true);
  };

  return (
    <Page
      title="Updates"
      subTitle="Versions, pushes and sync"
      actions={
        <div className={styles.actions}>
          <PermissionAction action="updates.write" scope="updates:*">
            <Button variant="secondary" size="sm" loading={sync.isPending} onClick={() => void runSync()}>
              Sync now
            </Button>
          </PermissionAction>
          <PermissionAction action="updates.write" scope="updates:*">
            <Button variant="primary" size="sm" onClick={() => openPush()}>
              Push update
            </Button>
          </PermissionAction>
        </div>
      }
    >
      {tab === 'overview' ? (
        <UpdatesOverview
          onOpenPush={(id) => {
            onPushSelect(id);
            onTabChange('pushes');
          }}
          onSync={() => void runSync()}
          isSyncing={sync.isPending}
          canSync={canWrite}
        />
      ) : null}

      {tab === 'versions' ? <UpdatesVersions onPush={openPush} /> : null}

      {tab === 'pushes' ? (
        pushId ? (
          <UpdatePushDetail pushId={pushId} onBack={onPushBack} />
        ) : (
          <UpdatesPushes onSelect={onPushSelect} />
        )
      ) : null}

      {tab === 'changelog' ? <UpdatesChangelog /> : null}

      <PushUpdateDialog
        isOpen={pushOpen}
        defaultVersion={pushVersion}
        onClose={() => setPushOpen(false)}
        onPushed={() => {
          onPushBack();
          onTabChange('pushes');
        }}
      />
    </Page>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  actions: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
});
