import { useState } from 'react';
import { css } from '@emotion/css';
import {
  Button,
  Card,
  EmptyState,
  InfoBox,
  LoadingPlaceholder,
  Modal,
  Select,
  Tabs,
  useStyles2,
  type TabItem,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useAppEvents, useAppLogs } from '@/hooks/apps';
import {
  defaultExposeMode,
  driftLabel,
  eventSummary,
  exposureLabel,
  hasAction,
  isExposed,
  parseLogOutput,
  stateLabel,
} from '@/lib/apps/domain';
import type { AppBind, AppOperation, HostedApp } from '@/lib/apps/types';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { AppEnvEditor } from './app-env-editor';
import { DeploySecretsPanel } from './deploy-secrets-panel';
import { AppStateChips, type AppActionHandlers } from './app-list';
import { AppSettingsPanel } from './app-settings';

type Section = 'overview' | 'logs' | 'events' | 'environment' | 'settings';

const SECTIONS: TabItem<Section>[] = [
  { label: 'Overview', value: 'overview' },
  { label: 'Logs', value: 'logs' },
  { label: 'Events', value: 'events' },
  { label: 'Environment', value: 'environment' },
  { label: 'Settings', value: 'settings' },
];

export interface AppDetailHandlers extends AppActionHandlers {
  onSaveEnv: (name: string, rows: { key: string; value: string }[], restart: boolean) => void;
  onRemoveEnv: (name: string, key: string) => void;
  onSaveSettings: (name: string, patch: { envApplyMode?: string; envStepUpMode?: string }) => void;
}

export interface AppDetailModalProps {
  imei: string;
  app: HostedApp | null;
  isOpen: boolean;
  onClose: () => void;
  handlers: AppDetailHandlers;
  operation?: AppOperation | null;
}

export function AppDetailModal({ imei, app, isOpen, onClose, handlers, operation }: AppDetailModalProps) {
  const styles = useStyles2(getStyles);
  const [section, setSection] = useState<Section>('overview');

  return (
    <Modal
      title={app ? app.name : 'App'}
      isOpen={isOpen}
      onDismiss={onClose}
      width={760}
    >
      {!app ? null : (
        <div className={styles.stack}>
          <div className={styles.headerRow}>
            <AppStateChips app={app} />
            <span className={styles.exposure}>{exposureLabel(app.observed?.exposure)}</span>
          </div>

          {operation && operation.app === app.name ? (
            <InfoBox title={operationTitle(operation)}>
              {operation.message ?? operationDetail(operation)}
            </InfoBox>
          ) : null}

          <Tabs tabs={SECTIONS} value={section} onChange={(next) => setSection(next)} aria-label="App sections" />

          {section === 'overview' ? (
            <Overview app={app} handlers={handlers} />
          ) : null}
          {section === 'logs' ? <LogsPanel imei={imei} name={app.name} /> : null}
          {section === 'events' ? <EventsPanel imei={imei} name={app.name} /> : null}
          {section === 'environment' ? (
            <>
              <AppEnvEditor
                imei={imei}
                name={app.name}
                canWrite={handlers.canWrite}
                busy={handlers.busy}
                onSave={handlers.onSaveEnv}
                onRemove={handlers.onRemoveEnv}
              />
              <DeploySecretsPanel imei={imei} name={app.name} canWrite={handlers.canWrite} />
            </>
          ) : null}
          {section === 'settings' ? (
            <AppSettingsPanel
              imei={imei}
              name={app.name}
              canWrite={handlers.canWrite}
              busy={handlers.busy}
              onSave={handlers.onSaveSettings}
            />
          ) : null}
        </div>
      )}
    </Modal>
  );
}

function Overview({ app, handlers }: { app: HostedApp; handlers: AppDetailHandlers }) {
  const styles = useStyles2(getStyles);
  const [bind, setBind] = useState<AppBind>(defaultExposeMode(app.desired?.expose));
  const observed = app.observed;
  const desired = app.desired;
  const exposed = isExposed(observed);
  const running = observed?.state === 'running';
  const busy = handlers.busy;
  const canWrite = handlers.canWrite;

  return (
    <div className={styles.stack}>
      <div className={styles.actions}>
        {canWrite ? (
          <>
            <Button
              variant="secondary"
              size="sm"
              disabled={busy || running || !hasAction(app, 'start')}
              onClick={() => handlers.onControl(app.name, 'start')}
            >
              Start
            </Button>
            <Button
              variant="secondary"
              size="sm"
              disabled={busy || !running || !hasAction(app, 'stop')}
              onClick={() => handlers.onControl(app.name, 'stop')}
            >
              Stop
            </Button>
            <Button
              variant="secondary"
              size="sm"
              disabled={busy || !hasAction(app, 'restart')}
              onClick={() => handlers.onControl(app.name, 'restart')}
            >
              Restart
            </Button>
            {exposed ? (
              <Button
                variant="secondary"
                size="sm"
                disabled={busy || !hasAction(app, 'unexpose')}
                onClick={() => handlers.onUnexpose(app.name)}
              >
                Unexpose
              </Button>
            ) : (
              <>
                <Select
                  value={bind}
                  disabled={busy || !hasAction(app, 'expose')}
                  onChange={(event) => setBind(event.target.value as AppBind)}
                  aria-label="Exposure bind"
                >
                  <option value="loopback">Loopback</option>
                  <option value="lan">LAN</option>
                </Select>
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={busy || !hasAction(app, 'expose')}
                  onClick={() => handlers.onExpose(app.name, bind)}
                >
                  Expose
                </Button>
              </>
            )}
          </>
        ) : (
          <span className={styles.muted}>Read-only access.</span>
        )}
      </div>

      <Card heading="Running now">
        <dl className={styles.grid}>
          <Detail label="State" value={stateLabel(observed?.state)} />
          <Detail label="Exposure" value={exposureLabel(observed?.exposure)} />
          <Detail label="Port" value={observed?.port ? String(observed.port) : '—'} />
          <Detail label="Restarts" value={String(observed?.restarts ?? 0)} />
          <Detail label="Autostart" value={observed?.autostart ? 'Yes' : 'No'} />
          <Detail label="Started" value={when(observed?.startedAt)} />
          <Detail label="Next start" value={when(observed?.nextStartAt)} />
          <Detail
            label="Last exit"
            value={
              observed?.lastExit
                ? `${observed.lastExit.kind} · code ${observed.lastExit.code}`
                : '—'
            }
          />
        </dl>
      </Card>

      <Card heading="Declared by the config">
        {!desired ? (
          <span className={styles.muted}>This app is not in the stored config.</span>
        ) : (
          <div className={styles.stack}>
            <dl className={styles.grid}>
              <Detail label="Directory" value={desired.dir ?? '—'} />
              <Detail label="Command" value={desired.cmd ?? '—'} />
              <Detail label="Port" value={desired.port ? String(desired.port) : '—'} />
              <Detail label="Autostart" value={desired.autostart ? 'Yes' : 'No'} />
              <Detail label="Purge" value={desired.purge ? 'Yes' : 'No'} />
              <Detail label="Expose" value={desired.expose ?? '—'} />
            </dl>
            <div className={styles.stack}>
              <span className={styles.subheading}>Artifacts</span>
              {desired.artifacts.length === 0 ? (
                <span className={styles.muted}>No artifacts are pinned.</span>
              ) : (
                <ul className={styles.list}>
                  {desired.artifacts.map((artifact) => (
                    <li key={artifact.name} className={styles.listItem}>
                      <code>{artifact.name}</code>
                      <span className={styles.muted}>
                        {artifact.arch ? `${artifact.arch} · ` : ''}
                        {artifact.sha256 ? artifact.sha256.slice(0, 12) : 'no digest'}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </div>
            <dl className={styles.grid}>
              <Detail label="Env keys" value={desired.envKeys.join(', ') || '—'} />
              <Detail label="Secrets" value={desired.secrets.join(', ') || '—'} />
            </dl>
          </div>
        )}
      </Card>

      {app.drift?.detail ? (
        <InfoBox title={`Drift: ${driftLabel(app.drift.state)}`}>{app.drift.detail}</InfoBox>
      ) : null}
    </div>
  );
}

function LogsPanel({ imei, name }: { imei: string; name: string }) {
  const styles = useStyles2(getStyles);
  const [lines, setLines] = useState(200);
  const logs = useAppLogs(imei, name, lines, true);
  const output = parseLogOutput(logs.data?.output);

  return (
    <Card heading="Logs">
      <div className={styles.stack}>
        <div className={styles.actions}>
          <Select
            value={String(lines)}
            onChange={(event) => setLines(Number(event.target.value))}
            aria-label="Log lines"
          >
            <option value="100">100 lines</option>
            <option value="200">200 lines</option>
            <option value="500">500 lines</option>
            <option value="1000">1000 lines</option>
          </Select>
          <Button variant="secondary" size="sm" loading={logs.isFetching} onClick={() => void logs.refetch()}>
            Refresh
          </Button>
        </div>

        {logs.isLoading ? <LoadingPlaceholder text="Reading app logs…" /> : null}
        {logs.isError ? <InfoBox title="Could not read the logs">The device may be offline.</InfoBox> : null}
        {logs.data?.status === 'pending' ? (
          <InfoBox title="Logs are pending">
            The device has not answered yet. Dispatch {logs.data.dispatchId ?? 'unknown'}.
          </InfoBox>
        ) : null}
        {logs.data?.error ? <InfoBox title="The app returned an error">{logs.data.error}</InfoBox> : null}

        {output.length > 0 ? (
          <pre className={styles.pre}>{output.join('\n')}</pre>
        ) : !logs.isLoading ? (
          <EmptyState message="No log output was returned." icon="file-text" />
        ) : null}

        {logs.data?.redacted ? (
          <span className={styles.muted}>
            {logs.data.redactions ?? 0} value(s) redacted
            {logs.data.truncated ? ' · output truncated' : ''}
          </span>
        ) : logs.data?.truncated ? (
          <span className={styles.muted}>Output truncated by the supervisor.</span>
        ) : null}
      </div>
    </Card>
  );
}

function EventsPanel({ imei, name }: { imei: string; name: string }) {
  const styles = useStyles2(getStyles);
  const events = useAppEvents(imei, name, 50, true);

  return (
    <Card heading="Events">
      <div className={styles.stack}>
        {events.isLoading ? <LoadingPlaceholder text="Reading the event timeline…" /> : null}
        {events.isError ? <InfoBox title="Could not read events">The device may be offline.</InfoBox> : null}
        {events.data?.status === 'pending' ? (
          <InfoBox title="Events are pending">The device has not answered yet.</InfoBox>
        ) : null}
        {(events.data?.events ?? []).length === 0 && !events.isLoading ? (
          <EmptyState message="No events were returned." icon="activity" />
        ) : null}
        {(events.data?.events ?? []).length > 0 ? (
          <table className={styles.table}>
            <thead>
              <tr>
                <th className={styles.th}>When</th>
                <th className={styles.th}>Event</th>
                <th className={styles.th}>Actor</th>
              </tr>
            </thead>
            <tbody>
              {(events.data?.events ?? []).map((event) => (
                <tr key={event.id}>
                  <td className={styles.td}>{when(event.at)}</td>
                  <td className={styles.td}>{eventSummary(event)}</td>
                  <td className={styles.td}>{event.actor || '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : null}
        {events.data?.truncated ? (
          <span className={styles.muted}>Older events are available with pagination.</span>
        ) : null}
      </div>
    </Card>
  );
}

function Detail({ label, value }: { label: string; value: string }) {
  const styles = useStyles2(getStyles);
  return (
    <div className={styles.detail}>
      <dt className={styles.detailLabel}>{label}</dt>
      <dd className={styles.detailValue}>{value || '—'}</dd>
    </div>
  );
}

function when(ms: number | undefined): string {
  return ms ? formatDateTime(ms) : '—';
}

function operationTitle(operation: AppOperation): string {
  if (operation.status === 'failed') return 'Operation failed';
  if (operation.status === 'completed') return 'Operation complete';
  return 'Operation in progress';
}

function operationDetail(operation: AppOperation): string {
  if (operation.status === 'pending') return 'Waiting for the device to report back.';
  return operation.action;
}

function getStyles(theme: VyzorixTheme) {
  return {
    stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
    headerRow: css({ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: theme.spacing(1) }),
    exposure: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
    actions: css({ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: theme.spacing(0.75) }),
    grid: css({ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: `${theme.spacing(1)} ${theme.spacing(2)}`, margin: 0 }),
    detail: css({ display: 'flex', flexDirection: 'column', minWidth: 0 }),
    detailLabel: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
    detailValue: css({ margin: 0, overflowWrap: 'anywhere' }),
    subheading: css({ fontWeight: 600, fontSize: theme.typography.sm.fontSize }),
    list: css({ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column', gap: 4 }),
    listItem: css({ display: 'flex', gap: theme.spacing(1), alignItems: 'center', flexWrap: 'wrap' }),
    muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
    pre: css({
      margin: 0,
      padding: theme.spacing(1.5),
      background: theme.colors.background.secondary,
      borderRadius: theme.shape.radius.md,
      fontFamily: theme.typography.fontFamilyMonospace,
      fontSize: theme.typography.sm.fontSize,
      overflow: 'auto',
      maxHeight: 360,
      whiteSpace: 'pre',
    }),
    table: css({ width: '100%', borderCollapse: 'collapse' }),
    th: css({ textAlign: 'left', padding: theme.spacing(0.75), borderBottom: `1px solid ${theme.colors.border.weak}`, fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
    td: css({ padding: theme.spacing(0.75), borderBottom: `1px solid ${theme.colors.border.weak}`, verticalAlign: 'top', fontSize: theme.typography.sm.fontSize }),
  };
}
