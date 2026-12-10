import { useMemo, useState } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { Button, InfoBox, LoadingPlaceholder, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useApps, useAppsOperations } from '@/hooks/apps';
import type { AppBind } from '@/lib/apps/types';
import { AppDetailModal, type AppDetailHandlers } from '@/ui/pages/apps/app-detail';
import { AppList, type AppActionHandlers } from '@/ui/pages/apps/app-list';
import { AppsEmpty } from '@/ui/pages/apps/apps-empty';

export interface DeviceAppsTabProps {
  imei: string;
}

export function DeviceAppsTab({ imei }: DeviceAppsTabProps) {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();
  const capabilities = useCapabilities();
  const appsQuery = useApps(imei);
  const operations = useAppsOperations(imei);
  const [openAppName, setOpenAppName] = useState<string | null>(null);

  const canWrite = capabilities.canAny(['hosted_apps.write', 'devices.write']);
  const canRead = capabilities.canAny(['hosted_apps.read', 'devices.write']);
  const canProvision = !capabilities.isLoading && capabilities.can('provisioning.write');
  const canReadProvisioning = !capabilities.isLoading && capabilities.can('provisioning.read');

  const handlers: AppActionHandlers = useMemo(
    () => ({
      busy: operations.isBusy,
      canWrite,
      onControl: (name: string, action: 'start' | 'stop' | 'restart') =>
        operations.control.mutate({ name, action }),
      onExpose: (name: string, bind: AppBind) => operations.expose.mutate({ name, bind }),
      onUnexpose: (name: string) => operations.unexpose.mutate({ name }),
    }),
    [operations.isBusy, operations.control, operations.expose, operations.unexpose, canWrite],
  );

  const detailHandlers: AppDetailHandlers = useMemo(
    () => ({
      ...handlers,
      onSaveEnv: (name, rows, restart) => operations.saveEnv.mutate({ name, rows, restart }),
      onRemoveEnv: (name, key) => operations.removeEnv.mutate({ name, key }),
      onSaveSettings: (name, patch) =>
        operations.saveSettings.mutate({
          name,
          envApplyMode: patch.envApplyMode,
          envStepUpMode: patch.envStepUpMode,
        }),
    }),
    [handlers, operations.saveEnv, operations.removeEnv, operations.saveSettings],
  );

  const list = appsQuery.data;
  const supervisor = list?.supervisor;
  const openApp = useMemo(
    () => (list?.apps ?? []).find((app) => app.name === openAppName) ?? null,
    [list?.apps, openAppName],
  );

  return (
    <div className={styles.stack}>
      <div className={styles.head}>
        <span className={styles.muted}>
          {supervisor?.reachable === false
            ? 'The supervisor is unreachable; this is the last known state.'
            : 'Live state from the device supervisor.'}
        </span>
        <Button
          variant="secondary"
          size="sm"
          onClick={() => void navigate({ to: '/app/apps', search: { imei } as never })}
        >
          Open full apps view
        </Button>
      </div>

      {operations.operation ? (
        <InfoBox title={operations.operation.status === 'pending' ? 'Operation in progress' : 'Operation complete'}>
          {operations.operation.app ? `${operations.operation.app}: ` : ''}
          {operations.operation.message ?? 'Waiting for the device to report back.'}
        </InfoBox>
      ) : null}

      {appsQuery.isLoading ? <LoadingPlaceholder text="Reading the device's apps…" /> : null}
      {appsQuery.isError ? (
        <InfoBox title="Could not read apps">Refresh to try again.</InfoBox>
      ) : null}
      {!appsQuery.isLoading && !appsQuery.isError && (list?.apps ?? []).length === 0 && supervisor?.reachable !== false ? (
        <AppsEmpty
          canRead={canRead}
          canWrite={canWrite}
          canProvision={canProvision}
          canReadProvisioning={canReadProvisioning}
        />
      ) : null}
      {!appsQuery.isLoading && !appsQuery.isError && ((list?.apps ?? []).length > 0 || supervisor?.reachable === false) ? (
        <AppList
          apps={list?.apps ?? []}
          supervisor={supervisor}
          stale={list?.stale ?? false}
          configVersion={list?.configVersion ?? 0}
          onOpen={(app) => setOpenAppName(app.name)}
          busy={handlers.busy}
          canWrite={handlers.canWrite}
          onControl={handlers.onControl}
          onExpose={handlers.onExpose}
          onUnexpose={handlers.onUnexpose}
        />
      ) : null}

      <AppDetailModal
        imei={imei}
        app={openApp}
        isOpen={openApp !== null}
        onClose={() => setOpenAppName(null)}
        handlers={detailHandlers}
        operation={operations.operation}
      />
    </div>
  );
}

function getStyles(theme: VyzorixTheme) {
  return {
    stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
    head: css({ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: theme.spacing(1), flexWrap: 'wrap' }),
    muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  };
}
