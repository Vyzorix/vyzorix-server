import { useMemo, useState } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import {
  Button,
  Card,
  Combobox,
  InfoBox,
  LoadingPlaceholder,
  Tabs,
  Tag,
  useStyles2,
  type ComboboxOption,
  type TabItem,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useApps, useAppsOperations } from '@/hooks/apps';
import { useDevices } from '@/hooks/device';
import {
  driftLabel,
  exposureLabel,
  isExposed,
  stateColorIndex,
  stateLabel,
} from '@/lib/apps/domain';
import type { AppBind, HostedApp } from '@/lib/apps/types';
import { ArtSurface } from '@/ui/components/shared/surface-state';
import { AppDetailModal, type AppDetailHandlers } from './app-detail';
import { AppList, type AppActionHandlers } from './app-list';
import { AppsEmpty } from './apps-empty';

export type AppsTab = 'deployed' | 'catalog' | 'exposure';

export function isAppsTab(value: string | undefined): value is AppsTab {
  return value === 'deployed' || value === 'catalog' || value === 'exposure';
}

const TABS: TabItem<AppsTab>[] = [
  { label: 'Deployed', value: 'deployed' },
  { label: 'Catalog', value: 'catalog' },
  { label: 'Exposure', value: 'exposure' },
];

export interface AppsPageProps {
  imei?: string;
  tab: AppsTab;
}

export function AppsPage({ imei, tab }: AppsPageProps) {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();
  const capabilities = useCapabilities();
  const devicesQuery = useDevices({ limit: 200 });
  const [openAppName, setOpenAppName] = useState<string | null>(null);

  const devices = devicesQuery.data?.devices ?? [];
  const deviceOptions: ComboboxOption<string>[] = devices
    .map((device) => {
      const value = device.imei ?? device.id ?? '';
      return {
        value,
        label: device.device_name || value || 'Unnamed device',
      };
    })
    .filter((option) => option.value !== '');

  const selectedImei = imei && imei !== '' ? imei : (devices[0]?.imei ?? '');
  const appsQuery = useApps(selectedImei, { enabled: Boolean(selectedImei) });
  const operations = useAppsOperations(selectedImei);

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

  const selectDevice = (value: string | null) => {
    if (!value) return;
    void navigate({ to: '/app/apps', search: { imei: value, tab } as never });
  };

  const selectTab = (next: AppsTab) => {
    void navigate({
      to: '/app/apps',
      search: { ...(selectedImei ? { imei: selectedImei } : {}), tab: next } as never,
    });
  };

  const list = appsQuery.data;
  const apps = list?.apps ?? [];
  const supervisor = list?.supervisor;
  const openApp = useMemo(
    () => apps.find((app) => app.name === openAppName) ?? null,
    [apps, openAppName],
  );

  return (
    <div className={styles.page}>
      <header className={styles.head}>
        <div>
          <h1 className={styles.title}>Apps</h1>
          <p className={styles.subtitle}>Hosted apps on a device: state, drift, exposure and controls.</p>
        </div>
        <div className={styles.controls}>
          <Combobox<string>
            options={deviceOptions}
            value={selectedImei || null}
            onChange={selectDevice}
            placeholder={devicesQuery.isLoading ? 'Loading devices…' : 'Select a device'}
            searchable
            aria-label="Device"
          />
          <Button
            variant="secondary"
            size="sm"
            loading={operations.refresh.isPending}
            disabled={!selectedImei}
            onClick={() => operations.refresh.mutate()}
          >
            Refresh
          </Button>
        </div>
      </header>

      {!selectedImei ? (
        <ArtSurface
          topic="overview"
          title={devicesQuery.isLoading ? 'Loading devices…' : 'No device to show yet'}
          detail={
            devicesQuery.isLoading
              ? undefined
              : 'Apps live inside a device container. Enrol a phone, then pick it here to see what is installed.'
          }
        />
      ) : !canRead ? (
        <AppsEmpty canRead={false} canWrite={false} canProvision={false} canReadProvisioning={false} />
      ) : (
        <div className={styles.body}>

          {operations.operation ? (
            <InfoBox title={operationTitle(operations.operation.status)}>
              {operations.operation.app ? `${operations.operation.app}: ` : ''}
              {operations.operation.message ??
                (operations.operation.status === 'pending'
                  ? 'Waiting for the device to report back.'
                  : 'Done.')}
            </InfoBox>
          ) : null}

          {appsQuery.isError ? (
            <InfoBox title="Could not read apps">
              The server did not return the app list. Refresh to try again.
            </InfoBox>
          ) : null}

          <Tabs tabs={TABS} value={tab} onChange={selectTab} aria-label="Apps views" />

          {tab === 'deployed' ? (
            <DeployedView
              apps={apps}
              supervisor={supervisor}
              stale={list?.stale ?? false}
              configVersion={list?.configVersion ?? 0}
              loading={appsQuery.isLoading}
              handlers={handlers}
              onOpen={(app) => setOpenAppName(app.name)}
              canProvision={canProvision}
              canReadProvisioning={canReadProvisioning}
            />
          ) : null}
          {tab === 'catalog' ? <CatalogView apps={apps} loading={appsQuery.isLoading} /> : null}
          {tab === 'exposure' ? (
            <ExposureView
              apps={apps}
              loading={appsQuery.isLoading}
              handlers={handlers}
            />
          ) : null}
        </div>
      )}

      <AppDetailModal
        imei={selectedImei}
        app={openApp}
        isOpen={openApp !== null}
        onClose={() => setOpenAppName(null)}
        handlers={detailHandlers}
        operation={operations.operation}
      />
    </div>
  );
}

function DeployedView({
  apps,
  supervisor,
  stale,
  configVersion,
  loading,
  handlers,
  onOpen,
  canProvision,
  canReadProvisioning,
}: {
  apps: HostedApp[];
  supervisor: { reachable?: boolean; version?: string } | undefined;
  stale: boolean;
  configVersion: number;
  loading: boolean;
  handlers: AppActionHandlers;
  onOpen: (app: HostedApp) => void;
  canProvision: boolean;
  canReadProvisioning: boolean;
}) {
  const styles = useStyles2(getStyles);
  if (loading) return <LoadingPlaceholder text="Reading the device's apps…" />;

  if (apps.length === 0 && supervisor?.reachable !== false) {
    return (
      <AppsEmpty
        canRead
        canWrite={handlers.canWrite}
        canProvision={canProvision}
        canReadProvisioning={canReadProvisioning}
      />
    );
  }

  return (
    <div className={styles.stack}>
      <div className={styles.factRow}>
        <Fact label="Supervisor" value={supervisor?.reachable ? 'Reachable' : 'Unreachable'} />
        <Fact label="Version" value={supervisor?.version || '—'} />
        <Fact label="Config" value={configVersion > 0 ? `v${configVersion}` : 'none stored'} />
        <Fact label="Stale" value={stale ? 'yes' : 'no'} />
      </div>
      <AppList
        apps={apps}
        supervisor={supervisor ? { reachable: supervisor.reachable === true, version: supervisor.version } : undefined}
        stale={stale}
        configVersion={configVersion}
        onOpen={onOpen}
        busy={handlers.busy}
        canWrite={handlers.canWrite}
        onControl={handlers.onControl}
        onExpose={handlers.onExpose}
        onUnexpose={handlers.onUnexpose}
      />
    </div>
  );
}

function CatalogView({ apps, loading }: { apps: HostedApp[]; loading: boolean }) {
  const styles = useStyles2(getStyles);
  if (loading) return <LoadingPlaceholder text="Reading the stored config…" />;
  const declared = apps.filter((app) => app.desired);
  if (declared.length === 0) {
    return (
      <ArtSurface
        topic="sources"
        title="No stored app config"
        detail="This device has no manifest applied yet. A provisioning source writes it, and the catalog appears here."
      />
    );
  }

  return (
    <div className={styles.catalogGrid}>
      {declared.map((app) => {
        const desired = app.desired;
        if (!desired) return null;
        return (
          <Card key={app.name} heading={app.name}>
            <div className={styles.stack}>
              <dl className={styles.facts}>
                <Fact label="Command" value={desired.cmd || '—'} />
                <Fact label="Directory" value={desired.dir || '—'} />
                <Fact label="Port" value={desired.port ? String(desired.port) : '—'} />
                <Fact label="Expose" value={desired.expose || '—'} />
              </dl>
              <div className={styles.stack}>
                <span className={styles.sectionLabel}>Artifacts</span>
                {desired.artifacts.length === 0 ? (
                  <span className={styles.muted}>No artifacts are pinned.</span>
                ) : (
                  <ul className={styles.list}>
                    {desired.artifacts.map((artifact) => (
                      <li key={artifact.name} className={styles.listItem}>
                        <code>{artifact.name}</code>
                        <span className={styles.muted}>
                          {artifact.kind ? `${artifact.kind} · ` : ''}
                          {artifact.arch ? `${artifact.arch} · ` : ''}
                          {artifact.sha256 ? artifact.sha256.slice(0, 16) : 'no digest'}
                        </span>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
              <dl className={styles.facts}>
                <Fact label="Env keys" value={desired.envKeys.join(', ') || '—'} />
                <Fact label="Secrets" value={desired.secrets.join(', ') || '—'} />
              </dl>
            </div>
          </Card>
        );
      })}
    </div>
  );
}

function ExposureView({
  apps,
  loading,
  handlers,
}: {
  apps: HostedApp[];
  loading: boolean;
  handlers: AppActionHandlers;
}) {
  const styles = useStyles2(getStyles);
  if (loading) return <LoadingPlaceholder text="Reading exposure state…" />;
  if (apps.length === 0) {
    return (
      <ArtSurface
        topic="access"
        title="Nothing is exposed"
        detail="No app is running on this device, so there is nothing to expose yet."
      />
    );
  }

  return (
    <div className={styles.stack}>
      <table className={styles.table}>
        <thead>
          <tr>
            <th className={styles.th}>App</th>
            <th className={styles.th}>State</th>
            <th className={styles.th}>Exposure</th>
            <th className={styles.th}>Token</th>
            <th className={styles.th}>Actions</th>
          </tr>
        </thead>
        <tbody>
          {apps.map((app) => {
            const exposed = isExposed(app.observed);
            return (
              <tr key={app.name}>
                <td className={styles.td}>{app.name}</td>
                <td className={styles.td}>
                  <Tag
                    name={stateLabel(app.observed?.state)}
                    colorIndex={stateColorIndex(app.observed?.state)}
                  />
                </td>
                <td className={styles.td}>{exposureLabel(app.observed?.exposure)}</td>
                <td className={styles.td}>
                  {app.observed?.exposure?.tokenRequired ? 'Required' : '—'}
                </td>
                <td className={styles.td}>
                  {handlers.canWrite ? (
                    exposed ? (
                      <Button
                        variant="secondary"
                        size="sm"
                        disabled={handlers.busy}
                        onClick={() => handlers.onUnexpose(app.name)}
                      >
                        Unexpose
                      </Button>
                    ) : (
                      <Button
                        variant="secondary"
                        size="sm"
                        disabled={handlers.busy}
                        onClick={() => handlers.onExpose(app.name, 'loopback')}
                      >
                        Expose
                      </Button>
                    )
                  ) : (
                    <span className={styles.muted}>Read-only</span>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      <span className={styles.muted}>
        Drift: {apps.map((app) => `${app.name}=${driftLabel(app.drift?.state)}`).join(' · ')}
      </span>
    </div>
  );
}

function Fact({ label, value }: { label: string; value: string }) {
  const styles = useStyles2(getStyles);
  return (
    <div className={styles.fact}>
      <span className={styles.factLabel}>{label}</span>
      <span className={styles.factValue}>{value}</span>
    </div>
  );
}

function operationTitle(status: string): string {
  if (status === 'failed') return 'Operation failed';
  if (status === 'completed') return 'Operation complete';
  return 'Operation in progress';
}

function getStyles(theme: VyzorixTheme) {
  return {
    page: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
    head: css({
      display: 'flex',
      alignItems: 'flex-start',
      justifyContent: 'space-between',
      gap: theme.spacing(2),
      flexWrap: 'wrap',
    }),
    title: css({ margin: 0, fontSize: theme.typography.h2.fontSize, fontWeight: 600 }),
    subtitle: css({ margin: 0, color: theme.colors.text.secondary }),
    controls: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), minWidth: 280 }),
    body: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
    stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
    factRow: css({
      display: 'flex',
      flexWrap: 'wrap',
      gap: theme.spacing(2),
      padding: theme.spacing(1.5),
      background: theme.colors.background.secondary,
      borderRadius: theme.shape.radius.md,
    }),
    fact: css({ display: 'flex', flexDirection: 'column', minWidth: 110 }),
    factLabel: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
    factValue: css({ fontWeight: 600 }),
    facts: css({
      display: 'grid',
      gridTemplateColumns: '1fr 1fr',
      gap: `${theme.spacing(0.5)} ${theme.spacing(2)}`,
      margin: 0,
    }),
    catalogGrid: css({
      display: 'grid',
      gap: theme.spacing(1.5),
      gridTemplateColumns: 'repeat(auto-fill, minmax(320px, 1fr))',
    }),
    sectionLabel: css({ fontWeight: 600, fontSize: theme.typography.sm.fontSize }),
    muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
    list: css({ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column', gap: 4 }),
    listItem: css({ display: 'flex', gap: theme.spacing(1), flexWrap: 'wrap', alignItems: 'center' }),
    table: css({ width: '100%', borderCollapse: 'collapse' }),
    th: css({
      textAlign: 'left',
      padding: theme.spacing(0.75),
      borderBottom: `1px solid ${theme.colors.border.weak}`,
      color: theme.colors.text.secondary,
      fontSize: theme.typography.sm.fontSize,
    }),
    td: css({
      padding: theme.spacing(0.75),
      borderBottom: `1px solid ${theme.colors.border.weak}`,
      fontSize: theme.typography.sm.fontSize,
      verticalAlign: 'middle',
    }),
  };
}
