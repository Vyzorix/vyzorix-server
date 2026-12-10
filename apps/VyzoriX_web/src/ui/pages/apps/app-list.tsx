import { css } from '@emotion/css';
import {
  Button,
  Card,
  InfoBox,
  Tag,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { ArtSurface } from '@/ui/components/shared/surface-state';
import {
  defaultExposeMode,
  driftColorIndex,
  driftLabel,
  driftTone,
  exposureLabel,
  hasAction,
  isExposed,
  stateColorIndex,
  stateLabel,
  stateTone,
} from '@/lib/apps/domain';
import type { AppBind, AppSupervisor, HostedApp } from '@/lib/apps/types';

export interface AppActionHandlers {
  busy: boolean;
  canWrite: boolean;
  onControl: (name: string, action: 'start' | 'stop' | 'restart') => void;
  onExpose: (name: string, bind: AppBind) => void;
  onUnexpose: (name: string) => void;
}

export interface AppListProps extends AppActionHandlers {
  apps: HostedApp[];
  supervisor?: AppSupervisor;
  stale: boolean;
  configVersion: number;
  onOpen: (app: HostedApp) => void;
}

export function AppStateChips({ app }: { app: HostedApp }) {
  const state = app.observed?.state;
  const drift = app.drift?.state;
  return (
    <span className={stylesChips}>
      <Tag name={stateLabel(state)} colorIndex={stateColorIndex(state)} />
      <Tag name={driftLabel(drift)} colorIndex={driftColorIndex(drift)} />
    </span>
  );
}

export function AppList({
  apps,
  supervisor,
  stale,
  configVersion,
  onOpen,
  busy,
  canWrite,
  onControl,
  onExpose,
  onUnexpose,
}: AppListProps) {
  const styles = useStyles2(getStyles);

  if (!supervisor?.reachable) {
    return (
      <div className={styles.stack}>
        <InfoBox title="Supervisor unreachable">
          This device is not answering its supervisor right now. The list below is the last
          known state and may be stale.
        </InfoBox>
        {apps.length === 0 ? (
          <ArtSurface
            topic="error-offline"
            title="No app state observed yet"
            detail="The supervisor has not reported the container's apps. It will fill in once the device answers."
          />
        ) : (
          <AppGrid
            apps={apps}
            stale={stale}
            configVersion={configVersion}
            onOpen={onOpen}
            busy={busy}
            canWrite={canWrite}
            onControl={onControl}
            onExpose={onExpose}
            onUnexpose={onUnexpose}
          />
        )}
      </div>
    );
  }

  if (apps.length === 0) {
    return (
      <ArtSurface
        topic="resources"
        title="No apps are declared or running on this device"
        detail="Nothing is in the container yet. A provisioning source installs the apps this device should run."
      />
    );
  }

  return (
    <div className={styles.stack}>
      {stale ? (
        <InfoBox title="Showing the last known state">
          The supervisor did not answer the last read, so this list is cached.
        </InfoBox>
      ) : null}
      <AppGrid
        apps={apps}
        stale={stale}
        configVersion={configVersion}
        onOpen={onOpen}
        busy={busy}
        canWrite={canWrite}
        onControl={onControl}
        onExpose={onExpose}
        onUnexpose={onUnexpose}
      />
    </div>
  );
}

interface AppGridProps extends AppActionHandlers {
  apps: HostedApp[];
  stale: boolean;
  configVersion: number;
  onOpen: (app: HostedApp) => void;
}

function AppGrid({
  apps,
  stale,
  configVersion,
  onOpen,
  busy,
  canWrite,
  onControl,
  onExpose,
  onUnexpose,
}: AppGridProps) {
  const styles = useStyles2(getStyles);

  return (
    <div className={styles.grid}>
      {apps.map((app) => {
        const observed = app.observed;
        const exposed = isExposed(observed);
        const running = stateTone(observed?.state) === 'success';
        const bind = defaultExposeMode(app.desired?.expose);

        return (
          <Card key={app.name} heading={<AppHeading app={app} />}>
            <div className={styles.cardBody}>
              <dl className={styles.meta}>
                <Meta label="Exposure" value={exposureLabel(observed?.exposure)} />
                <Meta label="Port" value={observed?.port ? String(observed.port) : '—'} />
                <Meta label="Restarts" value={String(observed?.restarts ?? 0)} />
                <Meta
                  label="Config"
                  value={configVersion > 0 ? `v${configVersion}` : 'none stored'}
                />
              </dl>

              {app.drift && driftTone(app.drift.state) !== 'success' && app.drift.detail ? (
                <p className={styles.drift}>{app.drift.detail}</p>
              ) : null}

              <div className={styles.actions}>
                <Button variant="secondary" size="sm" onClick={() => onOpen(app)}>
                  Details
                </Button>
                {canWrite && running ? (
                  <>
                    <Button
                      variant="secondary"
                      size="sm"
                      disabled={busy || !hasAction(app, 'stop')}
                      onClick={() => onControl(app.name, 'stop')}
                    >
                      Stop
                    </Button>
                    <Button
                      variant="secondary"
                      size="sm"
                      disabled={busy || !hasAction(app, 'restart')}
                      onClick={() => onControl(app.name, 'restart')}
                    >
                      Restart
                    </Button>
                  </>
                ) : null}
                {canWrite && !running ? (
                  <Button
                    variant="secondary"
                    size="sm"
                    disabled={busy || !hasAction(app, 'start')}
                    onClick={() => onControl(app.name, 'start')}
                  >
                    Start
                  </Button>
                ) : null}
                {canWrite ? (
                  exposed ? (
                    <Button
                      variant="secondary"
                      size="sm"
                      disabled={busy || !hasAction(app, 'unexpose')}
                      onClick={() => onUnexpose(app.name)}
                    >
                      Unexpose
                    </Button>
                  ) : (
                    <Button
                      variant="secondary"
                      size="sm"
                      disabled={busy || !hasAction(app, 'expose')}
                      onClick={() => onExpose(app.name, bind)}
                    >
                      Expose
                    </Button>
                  )
                ) : null}
              </div>
              {stale ? <span className={styles.staleNote}>Cached observation</span> : null}
            </div>
          </Card>
        );
      })}
    </div>
  );
}

function AppHeading({ app }: { app: HostedApp }) {
  const styles = useStyles2(getStyles);
  return (
    <span className={styles.heading}>
      <span className={styles.name}>{app.name}</span>
      <AppStateChips app={app} />
    </span>
  );
}

function Meta({ label, value }: { label: string; value: string }) {
  const styles = useStyles2(getStyles);
  return (
    <div className={styles.metaRow}>
      <dt className={styles.metaLabel}>{label}</dt>
      <dd className={styles.metaValue}>{value}</dd>
    </div>
  );
}

const stylesChips = css({ display: 'inline-flex', gap: 6, flexWrap: 'wrap' });

function getStyles(theme: VyzorixTheme) {
  return {
    stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
    grid: css({
      display: 'grid',
      gap: theme.spacing(1.5),
      gridTemplateColumns: 'repeat(auto-fill, minmax(300px, 1fr))',
    }),
    heading: css({
      display: 'flex',
      alignItems: 'center',
      justifyContent: 'space-between',
      gap: theme.spacing(1),
      width: '100%',
    }),
    name: css({ fontWeight: 600 }),
    cardBody: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
    meta: css({ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: `${theme.spacing(0.5)} ${theme.spacing(1)}`, margin: 0 }),
    metaRow: css({ display: 'flex', flexDirection: 'column', minWidth: 0 }),
    metaLabel: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
    metaValue: css({ margin: 0, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }),
    drift: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
    actions: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(0.5) }),
    staleNote: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  };
}
