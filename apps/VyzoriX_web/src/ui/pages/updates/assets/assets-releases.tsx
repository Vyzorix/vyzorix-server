import { css, keyframes } from '@emotion/css';
import {
  Badge,
  Button,
  Drawer,
  Icon,
  Modal,
  Spinner,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useEffect, useMemo, useState, type ReactNode } from 'react';
import {
  useActiveInstalls,
  useAssetAdoption,
  useDeviceAssets,
  useInstallAsset,
  useReleaseAssets,
  type AdoptionRow,
  type DeviceAsset,
  type Release,
  type ReleaseAsset,
} from '@/hooks/assets';
import { useDevices } from '@/hooks/device';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { DocHint } from '@/ui/components/shared/doc-hint';
import { PermissionAction } from '@/ui/components/shared/permission-action';
import { EmptySurface, StatusSurface } from '@/ui/components/shared/surface-state';
import { DeviceSelect } from '@/ui/components/shared/device-selector';
import { DOCS_INDEX, DOCS_UPDATES, KIND_DOCS } from './doc-links';

interface DeviceRow {
  id?: string;
  imei?: string;
  device_name?: string;
  model?: string;
  online?: boolean;
  status?: string;
  supportedAbis?: string[];
}

const KIND_LABELS: Record<string, string> = {
  apk: 'App',
  cli: 'CLI',
  adb: 'ADB',
  docker: 'Docker',
  runsc: 'gVisor',
  'container-tier': 'Container tier',
  'rootfs-core': 'Rootfs',
  'rootfs-extended': 'Rootfs (extended)',
  builder: 'Builder',
  template: 'Template',
  vfd: 'Template',
  manifest: 'Manifest',
  other: 'Other',
};

const NON_PUSHABLE_KINDS = new Set(['template', 'vfd', 'manifest']);

const REFERENCE_FILE = /(^sha256sums|\.sha256$|\.md$|\.json$|\.txt$)/i;

function isReferenceAsset(asset: ReleaseAsset): boolean {
  return NON_PUSHABLE_KINDS.has(asset.kind) || REFERENCE_FILE.test(asset.name ?? '');
}

const EXTRACTED_NOTE: Record<string, string> = {
  docker: '≈150 MB+ unpacked; the full Docker tier can pass 900 MB',
  runsc: '≈50 MB unpacked',
  'container-tier': '≈900 MB+ unpacked (the full runtime)',
  'rootfs-core': '≈145 MB unpacked',
  'rootfs-extended': '≈108 MB unpacked',
};

const ARCH_FILTERS = [
  { value: 'any', label: 'Any arch' },
  { value: 'arm64', label: 'arm64' },
  { value: 'x86_64', label: 'x86_64' },
];

const CHANNEL_FILTERS = [
  { value: 'all', label: 'All' },
  { value: 'stable', label: 'Stable' },
  { value: 'prerelease', label: 'Prerelease' },
];

function kindLabel(kind: string): string {
  return KIND_LABELS[kind] ?? kind;
}

function formatBytes(bytes: number): string {
  if (!bytes) return '—';
  const units = ['B', 'KB', 'MB', 'GB'];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  return `${value.toFixed(unit === 0 ? 0 : 1)} ${units[unit]}`;
}

function formatDate(value: string): string {
  if (!value) return '';
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleDateString();
}

function normalizeAbi(abi: string): string {
  if (abi.includes('arm64')) return 'arm64';
  if (abi.includes('x86_64')) return 'x86_64';
  if (abi.includes('armeabi')) return 'armeabi-v7a';
  return abi;
}

function targetForKind(kind: string): string {
  return kind === 'apk' ? 'app' : 'container';
}

type AssetState = 'installed' | 'other' | 'missing';

function assetState(asset: ReleaseAsset, installed: DeviceAsset[]): AssetState {
  const row = installed.find((item) => item.kind === asset.kind);
  if (!row) return 'missing';
  if (asset.arch && row.arch && asset.arch !== row.arch) return 'missing';
  if (row.sha256 && asset.sha256) {
    return row.sha256.toLowerCase() === asset.sha256.toLowerCase() ? 'installed' : 'other';
  }
  return row.name === asset.name ? 'installed' : 'other';
}

function installedRow(asset: ReleaseAsset, installed: DeviceAsset[]): DeviceAsset | undefined {
  const row = installed.find((item) => item.kind === asset.kind);
  if (!row) return undefined;
  if (asset.arch && row.arch && asset.arch !== row.arch) return undefined;
  return row;
}

const sleep = (ms: number) => new Promise<void>((resolve) => window.setTimeout(resolve, ms));

const shimmer = keyframes({
  '0%': { opacity: 0.45 },
  '50%': { opacity: 0.85 },
  '100%': { opacity: 0.45 },
});

export function AssetsReleases() {
  const styles = useStyles2(getStyles);
  const devicesQuery = useDevices({ limit: 100, sort: 'last_seen', order: 'desc' });
  const devices = useMemo<DeviceRow[]>(
    () => (devicesQuery.data?.devices ?? []) as DeviceRow[],
    [devicesQuery.data],
  );

  const registeredDeviceIds = useMemo(
    () => new Set(devices.map((device) => device.id ?? device.imei ?? '').filter(Boolean)),
    [devices],
  );

  const [filter, setFilter] = useState('all');
  const [archFilter, setArchFilter] = useState('any');
  const [channel, setChannel] = useState('all');
  const [search, setSearch] = useState('');
  const [selectedDevice, setSelectedDevice] = useState('');
  const [pushing, setPushing] = useState<Record<string, boolean>>({});
  const [copied, setCopied] = useState<string | null>(null);
  const [changelog, setChangelog] = useState<{ release: Release; asset: ReleaseAsset } | null>(null);
  const [pushTarget, setPushTarget] = useState<{ release: Release; asset: ReleaseAsset } | null>(
    null,
  );

  const releasesQuery = useReleaseAssets();
  const adoptionQuery = useAssetAdoption();
  const installedQuery = useDeviceAssets(selectedDevice);
  const install = useInstallAsset(selectedDevice);
  const activeInstalls = useActiveInstalls();

  const liveInstalls = useMemo(
    () =>
      (activeInstalls.data?.installs ?? []).filter(
        (item) =>
          Boolean(item.kind || item.name || item.stage) &&
          registeredDeviceIds.has(item.deviceId),
      ),
    [activeInstalls.data, registeredDeviceIds],
  );

  const releases = useMemo(() => releasesQuery.data?.releases ?? [], [releasesQuery.data]);
  const installed = useMemo(() => installedQuery.data?.assets ?? [], [installedQuery.data]);
  const adoption = useMemo(() => adoptionQuery.data?.adoption ?? [], [adoptionQuery.data]);

  const adoptionByKey = useMemo(() => {
    const map = new Map<string, AdoptionRow>();
    for (const row of adoption) {
      map.set(`${row.kind}|${row.sha256.toLowerCase()}`, row);
    }
    return map;
  }, [adoption]);

  // Some kinds are installed by the boot path, which records no digest (the core
  // rootfs is the common one). Those devices can never match a release digest, so a
  // card would claim "no device has reported" while the estate clearly runs it. Fall
  // back to the kind aggregate, and say plainly that the digest is unknown.
  const adoptionByKind = useMemo(() => {
    const map = new Map<string, { installed: number; behind: number; digestUnknown: boolean }>();
    for (const row of adoption) {
      const agg = map.get(row.kind) ?? { installed: 0, behind: 0, digestUnknown: false };
      agg.installed += row.installed;
      agg.behind += row.behind;
      agg.digestUnknown = agg.digestUnknown || row.sha256.trim() === '';
      map.set(row.kind, agg);
    }
    return map;
  }, [adoption]);

  const selectedRow = devices.find((device) => (device.id ?? device.imei) === selectedDevice);
  const deviceLabel = selectedRow?.device_name ?? selectedDevice;
  const deviceLabelFor = (id: string) => {
    const row = devices.find((device) => (device.id ?? device.imei) === id);
    return row?.device_name ?? row?.model ?? id.slice(0, 8);
  };
  const deviceOnline = selectedRow?.online ?? false;
  const deviceAbis = useMemo(
    () => (selectedRow?.supportedAbis ?? []).map(normalizeAbi),
    [selectedRow],
  );

  const loading = releasesQuery.isLoading;
  const installedLoading = installedQuery.isFetching;
  const installedError = installedQuery.isError;
  const error = releasesQuery.error
    ? releasesQuery.error instanceof Error
      ? releasesQuery.error.message
      : String(releasesQuery.error)
    : null;
  const fetchedAt = releasesQuery.data?.fetched_at;

  useEffect(() => {
    if (selectedDevice) return;
    const first = devices.find((device) => device.online) ?? devices[0];
    const id = first?.id ?? first?.imei;
    if (id) setSelectedDevice(id);
  }, [devices, selectedDevice]);

  const copy = async (value: string) => {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(value);
      window.setTimeout(() => setCopied((current) => (current === value ? null : current)), 1500);
    } catch {
      setCopied(null);
    }
  };

  const confirmPush = async () => {
    if (!pushTarget || !selectedDevice) return;
    const { release, asset } = pushTarget;
    const key = `${release.tag}:${asset.name}`;
    setPushTarget(null);
    setPushing((current) => ({ ...current, [key]: true }));
    try {
      await install.mutateAsync({ tag: release.tag, asset: asset.name });
      notifySuccess('Install dispatched', `${asset.name} → ${deviceLabel}`);
      for (let attempt = 0; attempt < 15; attempt += 1) {
        await sleep(2000);
        await installedQuery.refetch();
      }
      void adoptionQuery.refetch();
    } catch (err) {
      notifyError('Could not dispatch the install', describeError(err));
    } finally {
      setPushing((current) => ({ ...current, [key]: false }));
    }
  };

  const clearFilters = () => {
    setFilter('all');
    setArchFilter('any');
    setChannel('all');
    setSearch('');
  };

  const kinds = useMemo(
    () =>
      Array.from(
        new Set(releases.flatMap((release) => (release.assets ?? []).map((asset) => asset.kind))),
      ).sort(),
    [releases],
  );
  const totalAssets = useMemo(
    () => releases.reduce((count, release) => count + (release.assets ?? []).length, 0),
    [releases],
  );
  const behindTotal = useMemo(
    () => adoption.reduce((count, row) => count + row.behind, 0),
    [adoption],
  );
  const installedSummary = useMemo(() => {
    const map = new Map<string, string>();
    for (const row of installed) {
      map.set(row.kind, row.version || row.sha256.slice(0, 8) || 'installed');
    }
    return Array.from(map.entries());
  }, [installed]);

  const query = search.trim().toLowerCase();
  const visible = releases
    .filter((release) =>
      channel === 'all' ? true : channel === 'prerelease' ? release.prerelease : !release.prerelease,
    )
    .map((release) => ({
      ...release,
      assets: (release.assets ?? []).filter(
        (asset) =>
          (filter === 'all' || asset.kind === filter) &&
          (archFilter === 'any' || !asset.arch || asset.arch === archFilter) &&
          (query === '' || asset.name.toLowerCase().includes(query)),
      ),
    }))
    .filter((release) => release.assets.length > 0);

  if (loading && releasesQuery.data === undefined) {
    return (
      <div className={styles.stack}>
        <div className={styles.stats}>
          {Array.from({ length: 5 }).map((_, index) => (
            <div key={index} className={styles.skeletonStat} />
          ))}
        </div>
        <div className={styles.grid}>
          {Array.from({ length: 8 }).map((_, index) => (
            <div key={index} className={styles.skeletonCard} />
          ))}
        </div>
      </div>
    );
  }

  if (error && releasesQuery.data === undefined) {
    return (
      <ApiErrorSurface
        title="Could not read the releases"
        error={releasesQuery.error}
        onRetry={() => void releasesQuery.refetch()}
      />
    );
  }

  const activeDoc = filter !== 'all' ? KIND_DOCS[filter] : undefined;

  return (
    <div className={styles.stack}>
      <div className={styles.toolbarTop}>
        <div className={styles.pickerWrap}>
          <DeviceSelect
            value={selectedDevice || null}
            onChange={(id) => setSelectedDevice(id ?? '')}
            placeholder="Select a device…"
          />
        </div>
        <div className={styles.toolbarRight}>
          {fetchedAt ? (
            <span className={styles.muted}>Read {new Date(fetchedAt).toLocaleTimeString()}</span>
          ) : null}
          <Button
            variant="secondary"
            size="sm"
            loading={releasesQuery.isFetching}
            onClick={() => void releasesQuery.refetch()}
          >
            Refresh
          </Button>
        </div>
      </div>

      {liveInstalls.length > 0 ? (
        <div className={styles.progressPanel} aria-live="polite">
          <div className={styles.progressHeader}>
            <Spinner size="xs" inline aria-label="Installing" />
            <span>Live installs</span>
            <span className={styles.muted}>{liveInstalls.length} active</span>
          </div>
          {liveInstalls.map((item) => (
            <div key={item.deviceId} className={styles.progressRow}>
              <div className={styles.progressTop}>
                <span className={styles.progressDevice}>{deviceLabelFor(item.deviceId)}</span>
                <span className={styles.progressAsset}>
                  {kindLabel(item.kind ?? '')} {item.name ?? item.filename}
                  {item.version ? ` · ${item.version}` : ''}
                </span>
                <span className={styles.progressStage}>{item.stage ?? 'downloading'}</span>
                <span className={styles.progressPercent}>{item.percent}%</span>
              </div>
              <div className={styles.progressBar}>
                <div
                  className={styles.progressFill}
                  style={{ width: `${Math.max(0, Math.min(100, item.percent))}%` }}
                />
              </div>
              {item.detail ? <div className={styles.progressDetail}>{item.detail}</div> : null}
              {item.events && item.events.length > 0 ? (
                <div className={styles.progressEvents}>
                  {item.events.slice(-6).map((event, index) => (
                    <span key={`${event.at}-${index}`} className={styles.progressEvent}>
                      {event.stage}
                      {event.detail ? `: ${event.detail}` : ''}
                    </span>
                  ))}
                </div>
              ) : null}
            </div>
          ))}
        </div>
      ) : null}

      <div className={styles.stats}>
        <Stat label="Releases" value={String(releases.length)} />
        <Stat label="Assets" value={String(totalAssets)} />
        <Stat
          label="On this device"
          value={selectedDevice ? String(installed.length) : '—'}
          loading={installedLoading}
        />
        <Stat label="Behind" value={String(behindTotal)} />
        <Stat
          label="Device"
          value={selectedDevice ? (deviceOnline ? 'Online' : 'Offline') : 'None'}
          tone={selectedDevice ? (deviceOnline ? 'ok' : 'warn') : undefined}
        />
      </div>

      {installedSummary.length > 0 ? (
        <div className={styles.summary}>
          <span className={styles.summaryLabel}>On {deviceLabel || 'this device'}:</span>
          {installedSummary.map(([kind, version]) => (
            <span key={kind} className={styles.summaryChip}>
              {kindLabel(kind)} <strong>{version}</strong>
            </span>
          ))}
        </div>
      ) : null}

      <div className={styles.filtersRow}>
        <div className={styles.filters}>
          <button
            type="button"
            className={filter === 'all' ? styles.filterActive : styles.filter}
            onClick={() => setFilter('all')}
          >
            All
          </button>
          {kinds.map((kind) => (
            <button
              key={kind}
              type="button"
              className={filter === kind ? styles.filterActive : styles.filter}
              onClick={() => setFilter(kind)}
            >
              {kindLabel(kind)}
            </button>
          ))}
        </div>
        <div className={styles.filters}>
          {ARCH_FILTERS.map((option) => (
            <button
              key={option.value}
              type="button"
              className={archFilter === option.value ? styles.filterActive : styles.filter}
              onClick={() => setArchFilter(option.value)}
            >
              {option.label}
            </button>
          ))}
        </div>
        <div className={styles.filters}>
          {CHANNEL_FILTERS.map((option) => (
            <button
              key={option.value}
              type="button"
              className={channel === option.value ? styles.filterActive : styles.filter}
              onClick={() => setChannel(option.value)}
            >
              {option.label}
            </button>
          ))}
        </div>
        <input
          className={styles.search}
          type="search"
          value={search}
          placeholder="Search assets by file name"
          onChange={(event) => setSearch(event.target.value)}
        />
      </div>

      <DocHint
        href={activeDoc?.href ?? DOCS_UPDATES}
        label={activeDoc?.label ?? 'How updates work'}
        newUser={
          activeDoc
            ? `${activeDoc.blurb} New here? Start with the release notes, then the asset list.`
            : 'New here? Every piece is downloaded by the device and checked against its checksum before it is placed. Start with the release notes, then the asset list.'
        }
        returning={[
          'Welcome back. Check what changed since your last visit.',
          'The latest installs and releases are below.',
        ]}
        familiar={['Reference: installed assets, releases and adoption.']}
      >
        {activeDoc
          ? activeDoc.blurb
          : 'Every piece is downloaded by the device and checked against its checksum before it is placed.'}
      </DocHint>

      <div className={styles.storageNote} role="note">
        <Icon name="alert-triangle" size="sm" className={styles.storageIcon} />
        <span>
          Running Docker needs the container tier. Once extracted it can take{' '}
          <strong>900 MB or more</strong> — the Debian userspace, the Docker engine and gVisor —
          before any images. Android reports that space as this app&apos;s data, so check free
          storage before you push.{' '}
          <a
            className={styles.storageLink}
            href={KIND_DOCS.docker?.href ?? DOCS_INDEX}
            target="_blank"
            rel="noreferrer"
          >
            Container guide
            <Icon name="external-link" size="xs" />
          </a>
        </span>
      </div>

      {installedError && selectedDevice ? (
        <StatusSurface
          tone="warning"
          icon="alert-triangle"
          title="This device has not reported its installed assets"
          detail="Push a piece, or wait for the next connection."
        />
      ) : null}
      {adoptionQuery.isError ? (
        <StatusSurface
          tone="warning"
          icon="alert-triangle"
          title="Adoption counts unavailable"
          detail="The estate counts could not be read. The selected device's state is still shown."
        />
      ) : null}
      {error ? (
        <p className={styles.error}>
          Showing the last good list{fetchedAt ? ` from ${new Date(fetchedAt).toLocaleString()}` : ''}
          : {error}
        </p>
      ) : null}

      {visible.length === 0 ? (
        <EmptySurface
          illustration="browse"
          title="No pieces match these filters"
          detail="Adjust the kind, architecture, channel or search to see more of the release repo."
          actions={
            <Button variant="secondary" onClick={clearFilters}>
              Clear filters
            </Button>
          }
        />
      ) : null}

      {visible.map((release) => (
        <section key={release.tag} className={styles.release}>
          <header className={styles.releaseHeader}>
            <div className={styles.releaseTitle}>
              <span className={styles.tag}>{release.tag}</span>
              {release.prerelease ? <Badge text="prerelease" color="warning" /> : null}
              <span className={styles.muted}>{formatDate(release.published_at)}</span>
            </div>
            <span className={styles.muted}>
              {release.assets.length} asset{release.assets.length === 1 ? '' : 's'}
            </span>
          </header>

          <div className={styles.grid}>
            {release.assets.map((asset) => {
              const state = assetState(asset, installed);
              const row = installedRow(asset, installed);
              const adoptionRow = adoptionByKey.get(`${asset.kind}|${asset.sha256.toLowerCase()}`);
              const kindAdoption = adoptionByKind.get(asset.kind);
              const key = `${release.tag}:${asset.name}`;
              const isPushing = pushing[key] === true;
              const reference = isReferenceAsset(asset);
              const isPushable = !reference;
              const guide = KIND_DOCS[asset.kind];
              const mismatch = Boolean(
                asset.arch && deviceAbis.length > 0 && !deviceAbis.includes(asset.arch),
              );

              return (
                <article key={asset.name} className={styles.card}>
                  <div className={styles.cardTop}>
                    <span className={styles.kind}>{kindLabel(asset.kind)}</span>
                    <div className={styles.chips}>
                      {asset.arch ? <Badge text={asset.arch} color="info" /> : null}
                      {reference ? (
                        <Badge
                          text={asset.kind === 'manifest' ? 'Reference' : 'Template'}
                          color="secondary"
                        />
                      ) : isPushing ? (
                        <Badge text="Installing…" color="primary" icon="spinner" />
                      ) : state === 'installed' ? (
                        <Badge text="Installed" color="success" />
                      ) : state === 'other' ? (
                        <Badge
                          text={
                            row?.version && row.version !== release.tag
                              ? `Installed: ${row.version}`
                              : 'Different build'
                          }
                          color="warning"
                        />
                      ) : (
                        <Badge text="Not installed" color="secondary" />
                      )}
                    </div>
                  </div>

                  <div className={styles.name} title={asset.name}>
                    {asset.name}
                  </div>

                  <div className={styles.meta}>
                    <span>{formatBytes(asset.size)}</span>
                    <button
                      type="button"
                      className={styles.sha}
                      title={asset.sha256}
                      onClick={() => void copy(asset.sha256)}
                    >
                      <Icon name="copy" size="xs" />
                      {asset.sha256 ? `${asset.sha256.slice(0, 12)}…` : 'no digest'}
                      {copied === asset.sha256 ? ' ✓' : ''}
                    </button>
                  </div>

                  {reference ? (
                    <div className={styles.adoption}>
                      Reference file · read only, nothing installs it
                    </div>
                  ) : adoptionRow ? (
                    <div className={styles.adoption}>
                      {adoptionRow.installed} installed · {adoptionRow.behind} behind in the estate
                    </div>
                  ) : kindAdoption && kindAdoption.installed > 0 ? (
                    <div className={styles.adoption}>
                      {kindAdoption.installed} installed ·{' '}
                      {kindAdoption.digestUnknown ? 'digest not reported' : 'different build'}
                    </div>
                  ) : (
                    <div className={styles.adoption}>No device has reported this piece yet</div>
                  )}

                  {EXTRACTED_NOTE[asset.kind] ? (
                    <div className={styles.extracted}>{EXTRACTED_NOTE[asset.kind]}</div>
                  ) : null}

                  {mismatch ? (
                    <div className={styles.warn}>Built for {asset.arch}; this device reports {deviceAbis.join(', ') || 'no ABIs'}.</div>
                  ) : null}

                  <div className={styles.cardActions}>
                    {isPushable ? (
                      <PermissionAction action="devices.write" scope="devices:*">
                        <Button
                          variant={state === 'installed' ? 'secondary' : 'primary'}
                          size="sm"
                          disabled={!selectedDevice || state === 'installed' || isPushing}
                          onClick={() => setPushTarget({ release, asset })}
                        >
                          {isPushing ? (
                            <span className={styles.buttonBusy}>
                              <Spinner size="xs" inline aria-label="Installing" />
                              Installing…
                            </span>
                          ) : state === 'installed' ? (
                            'Installed'
                          ) : (
                            'Push to device'
                          )}
                        </Button>
                      </PermissionAction>
                    ) : (
                      <a
                        className={styles.link}
                        href={guide?.href ?? DOCS_INDEX}
                        target="_blank"
                        rel="noreferrer"
                      >
                        {asset.kind === 'manifest' ? 'Manifest guide' : 'Use this template'}
                      </a>
                    )}
                    <button
                      type="button"
                      className={styles.linkButton}
                      onClick={() => setChangelog({ release, asset })}
                    >
                      Changelog
                    </button>
                    <a className={styles.link} href={asset.download_url} target="_blank" rel="noreferrer">
                      Download
                    </a>
                  </div>
                </article>
              );
            })}
          </div>
        </section>
      ))}

      <Modal
        title="Push to device"
        isOpen={pushTarget !== null}
        onDismiss={() => setPushTarget(null)}
        width={560}
      >
        {pushTarget ? (
          <div className={styles.pushSheet}>
            <div className={styles.pushAsset}>
              <span className={styles.kind}>{kindLabel(pushTarget.asset.kind)}</span>
              <span className={styles.name}>{pushTarget.asset.name}</span>
            </div>

            <DeviceSelect
              value={selectedDevice || null}
              onChange={(id) => setSelectedDevice(id ?? '')}
              placeholder="Select a device…"
              showSearch={false}
            />

            <dl className={styles.pushMeta}>
              <div>
                <dt>Target</dt>
                <dd>{targetForKind(pushTarget.asset.kind)}</dd>
              </div>
              <div>
                <dt>Release</dt>
                <dd>{pushTarget.release.tag}</dd>
              </div>
              <div>
                <dt>Checksum</dt>
                <dd className={styles.mono}>{pushTarget.asset.sha256 || 'no digest'}</dd>
              </div>
              <div>
                <dt>On device</dt>
                <dd>
                  {installedRow(pushTarget.asset, installed)?.version ||
                    installedRow(pushTarget.asset, installed)?.sha256.slice(0, 12) ||
                    'not installed'}
                </dd>
              </div>
            </dl>

            {pushTarget.asset.arch &&
            deviceAbis.length > 0 &&
            !deviceAbis.includes(pushTarget.asset.arch) ? (
              <p className={styles.warn}>
                This piece is built for {pushTarget.asset.arch}, but the device reports{' '}
                {deviceAbis.join(', ')}. It may not run.
              </p>
            ) : null}
            {EXTRACTED_NOTE[pushTarget.asset.kind] ? (
              <p className={styles.storageHint}>{EXTRACTED_NOTE[pushTarget.asset.kind]}</p>
            ) : null}

            <div className={styles.pushActions}>
              <Button variant="secondary" size="sm" onClick={() => setPushTarget(null)}>
                Cancel
              </Button>
              <PermissionAction action="devices.write" scope="devices:*">
                <Button
                  variant="primary"
                  size="sm"
                  disabled={!selectedDevice}
                  onClick={() => void confirmPush()}
                >
                  Push to device
                </Button>
              </PermissionAction>
            </div>
          </div>
        ) : null}
      </Modal>

      <Drawer
        title={changelog ? `${changelog.release.tag} — changelog` : 'Changelog'}
        isOpen={changelog !== null}
        onClose={() => setChangelog(null)}
        size="lg"
      >
        {changelog ? (
          <div className={styles.changelogBody}>
            <Delta release={changelog.release} asset={changelog.asset} installed={installed} />
            <Markdown text={changelog.release.body || 'No changelog was published for this release.'} />
          </div>
        ) : null}
      </Drawer>
    </div>
  );
}

function Delta({
  release,
  asset,
  installed,
}: {
  release: Release;
  asset: ReleaseAsset;
  installed: DeviceAsset[];
}) {
  const styles = useStyles2(getStyles);
  const row = installedRow(asset, installed);
  const sameDigest = Boolean(
    row?.sha256 && asset.sha256 && row.sha256.toLowerCase() === asset.sha256.toLowerCase(),
  );

  return (
    <div className={styles.delta}>
      <div className={styles.deltaRow}>
        <span className={styles.deltaLabel}>On this device</span>
        <span>
          {row ? row.version || row.sha256.slice(0, 12) : 'not installed'}
          {row?.sha256 ? ` · ${row.sha256.slice(0, 12)}` : ''}
        </span>
      </div>
      <div className={styles.deltaRow}>
        <span className={styles.deltaLabel}>This release</span>
        <span>
          {release.tag}
          {asset.sha256 ? ` · ${asset.sha256.slice(0, 12)}` : ''}
        </span>
      </div>
      <div className={styles.deltaRow}>
        <span className={styles.deltaLabel}>Change</span>
        <span>{sameDigest ? 'already on this device' : 'install or update available'}</span>
      </div>
    </div>
  );
}

function Markdown({ text }: { text: string }) {
  const styles = useStyles2(getStyles);

  return (
    <div className={styles.markdown}>
      {text.split('\n').map((line, index) => {
        const key = `${index}-${line.slice(0, 12)}`;
        if (!line.trim()) return <div key={key} className={styles.mdGap} />;
        if (line.startsWith('### ')) return <h4 key={key}>{inline(line.slice(4))}</h4>;
        if (line.startsWith('## ')) return <h3 key={key}>{inline(line.slice(3))}</h3>;
        if (line.startsWith('# ')) return <h3 key={key}>{inline(line.slice(2))}</h3>;
        if (/^[-*] /.test(line)) {
          return (
            <div key={key} className={styles.mdItem}>
              • {inline(line.slice(2))}
            </div>
          );
        }
        if (line.startsWith('|')) return <div key={key} className={styles.mdTable}>{line}</div>;
        return <p key={key}>{inline(line)}</p>;
      })}
    </div>
  );
}

function inline(text: string): ReactNode[] {
  const parts = text.split(/(\*\*[^*]+\*\*|`[^`]+`|\[[^\]]+\]\([^)]+\))/g);
  return parts.filter(Boolean).map((part, index) => {
    if (part.startsWith('**') && part.endsWith('**')) {
      return <strong key={index}>{part.slice(2, -2)}</strong>;
    }
    if (part.startsWith('`') && part.endsWith('`')) {
      return <code key={index}>{part.slice(1, -1)}</code>;
    }
    const link = /^\[([^\]]+)\]\(([^)]+)\)$/.exec(part);
    if (link) {
      return (
        <a key={index} href={link[2]} target="_blank" rel="noreferrer">
          {link[1]}
        </a>
      );
    }
    return <span key={index}>{part}</span>;
  });
}

function Stat({
  label,
  value,
  tone,
  loading,
}: {
  label: string;
  value: string;
  tone?: 'ok' | 'warn';
  loading?: boolean;
}) {
  const styles = useStyles2(getStyles);
  return (
    <div className={styles.stat}>
      <span className={styles.statLabel}>{label}</span>
      <span
        className={
          tone === 'ok' ? styles.statValueOk : tone === 'warn' ? styles.statValueWarn : styles.statValue
        }
      >
        {loading ? <Spinner size="xs" inline aria-label={`Loading ${label}`} /> : value}
      </span>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  toolbarTop: css({
    display: 'flex',
    alignItems: 'flex-end',
    justifyContent: 'space-between',
    gap: theme.spacing(1.5),
    flexWrap: 'wrap',
  }),
  pickerWrap: css({ flex: '0 1 520px', maxWidth: 520 }),
  toolbarRight: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1.5) }),
  stats: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(120px, 1fr))',
    gap: theme.spacing(1),
  }),
  stat: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 2,
    padding: `${theme.spacing(1)} ${theme.spacing(1.5)}`,
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
  }),
  statLabel: css({
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    textTransform: 'uppercase',
    letterSpacing: '0.06em',
  }),
  statValue: css({
    fontSize: theme.typography.md.fontSize,
    fontWeight: theme.typography.fontWeightBold,
    color: theme.colors.text.primary,
  }),
  statValueOk: css({
    fontSize: theme.typography.md.fontSize,
    fontWeight: theme.typography.fontWeightBold,
    color: theme.colors.success.text,
  }),
  statValueWarn: css({
    fontSize: theme.typography.md.fontSize,
    fontWeight: theme.typography.fontWeightBold,
    color: theme.colors.warning.text,
  }),
  skeletonStat: css({
    height: 58,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.secondary,
    animation: `${shimmer} 1.4s ease-in-out infinite`,
  }),
  skeletonCard: css({
    height: 190,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.secondary,
    animation: `${shimmer} 1.4s ease-in-out infinite`,
  }),
  summary: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(0.75),
    flexWrap: 'wrap',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  summaryLabel: css({ fontWeight: theme.typography.fontWeightMedium }),
  summaryChip: css({
    padding: `2px ${theme.spacing(1)}`,
    borderRadius: theme.shape.radius.pill,
    background: theme.colors.background.secondary,
    border: `1px solid ${theme.colors.border.weak}`,
  }),
  filtersRow: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(1.5),
    flexWrap: 'wrap',
  }),
  filters: css({ display: 'flex', gap: theme.spacing(0.75), flexWrap: 'wrap' }),
  filter: css({
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    color: theme.colors.text.secondary,
    borderRadius: theme.shape.radius.pill,
    padding: `3px ${theme.spacing(1.25)}`,
    cursor: 'pointer',
    font: 'inherit',
    fontSize: theme.typography.sm.fontSize,
  }),
  filterActive: css({
    border: `1px solid ${theme.colors.primary.main}`,
    background: theme.colors.primary.subtleBackground,
    color: theme.colors.primary.text,
    borderRadius: theme.shape.radius.pill,
    padding: `3px ${theme.spacing(1.25)}`,
    cursor: 'pointer',
    font: 'inherit',
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  search: css({
    flex: '1 1 240px',
    maxWidth: 320,
    padding: '7px 10px',
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.medium}`,
    background: theme.colors.background.primary,
    color: theme.colors.text.primary,
    font: 'inherit',
    fontSize: theme.typography.sm.fontSize,
  }),
  release: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  releaseHeader: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
    paddingBottom: theme.spacing(0.5),
    borderBottom: `1px solid ${theme.colors.border.weak}`,
  }),
  releaseTitle: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
  tag: css({
    fontWeight: theme.typography.fontWeightBold,
    fontFamily: theme.typography.fontFamilyMonospace,
    fontSize: theme.typography.md.fontSize,
  }),
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fill, minmax(280px, 1fr))',
    gap: theme.spacing(1.25),
  }),
  card: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.75),
    padding: theme.spacing(1.5),
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    boxShadow: theme.shadows.z1,
    transition: 'border-color 120ms ease',
    '&:hover': { borderColor: theme.colors.primary.main },
  }),
  cardTop: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(0.5),
  }),
  chips: css({ display: 'flex', alignItems: 'center', gap: 4, flexWrap: 'wrap' }),
  kind: css({
    textTransform: 'uppercase',
    letterSpacing: '0.08em',
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.secondary,
  }),
  name: css({
    fontFamily: theme.typography.fontFamilyMonospace,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.primary,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
  }),
  meta: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  sha: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: 4,
    fontFamily: theme.typography.fontFamilyMonospace,
    border: 'none',
    background: 'transparent',
    color: theme.colors.text.secondary,
    cursor: 'pointer',
    padding: 0,
    fontSize: theme.typography.sm.fontSize,
  }),
  adoption: css({
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  extracted: css({
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    fontStyle: 'italic',
  }),
  cardActions: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.25),
    marginTop: theme.spacing(0.5),
    flexWrap: 'wrap',
  }),
  buttonBusy: css({ display: 'inline-flex', alignItems: 'center', gap: 6 }),
  link: css({
    color: theme.colors.primary.text,
    fontSize: theme.typography.sm.fontSize,
    textDecoration: 'none',
    '&:hover': { textDecoration: 'underline' },
  }),
  linkButton: css({
    border: 'none',
    background: 'transparent',
    color: theme.colors.primary.text,
    fontSize: theme.typography.sm.fontSize,
    cursor: 'pointer',
    padding: 0,
    font: 'inherit',
  }),
  storageNote: css({
    display: 'flex',
    alignItems: 'flex-start',
    gap: theme.spacing(1),
    padding: `${theme.spacing(1)} ${theme.spacing(1.5)}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.warning.subtleBackground,
    border: `1px solid ${theme.colors.warning.subtleBorder}`,
    color: theme.colors.warning.text,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.5,
  }),
  storageIcon: css({ flex: '0 0 auto', marginTop: 2 }),
  storageLink: css({
    color: theme.colors.warning.text,
    fontWeight: theme.typography.fontWeightMedium,
    textDecoration: 'underline',
    textUnderlineOffset: 2,
    whiteSpace: 'nowrap',
  }),
  pushSheet: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
  pushAsset: css({ display: 'flex', flexDirection: 'column', gap: 2 }),
  pushMeta: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(2, minmax(0, 1fr))',
    gap: theme.spacing(1),
    margin: 0,
    '& div': { display: 'flex', flexDirection: 'column', gap: 2 },
    '& dt': {
      color: theme.colors.text.secondary,
      fontSize: theme.typography.sm.fontSize,
      textTransform: 'uppercase',
      letterSpacing: '0.06em',
    },
    '& dd': { margin: 0, fontSize: theme.typography.sm.fontSize },
  }),
  pushActions: css({
    display: 'flex',
    justifyContent: 'flex-end',
    gap: theme.spacing(1),
    marginTop: theme.spacing(0.5),
  }),
  storageHint: css({
    color: theme.colors.warning.text,
    fontSize: theme.typography.sm.fontSize,
    margin: 0,
  }),
  changelogBody: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  delta: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.5),
    padding: theme.spacing(1.25),
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.secondary,
    border: `1px solid ${theme.colors.border.weak}`,
    fontSize: theme.typography.sm.fontSize,
  }),
  deltaRow: css({ display: 'flex', justifyContent: 'space-between', gap: theme.spacing(1) }),
  deltaLabel: css({ color: theme.colors.text.secondary }),
  markdown: css({
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.6,
    '& h3, & h4': { margin: `${theme.spacing(1.5)} 0 ${theme.spacing(0.5)}` },
    '& p': { margin: `${theme.spacing(0.5)} 0` },
    '& code': {
      fontFamily: theme.typography.fontFamilyMonospace,
      background: theme.colors.background.secondary,
      padding: '1px 4px',
      borderRadius: 4,
    },
    '& a': { color: theme.colors.primary.text },
  }),
  mdGap: css({ height: theme.spacing(0.75) }),
  mdItem: css({ paddingLeft: theme.spacing(1) }),
  mdTable: css({
    fontFamily: theme.typography.fontFamilyMonospace,
    fontSize: theme.typography.sm.fontSize,
    whiteSpace: 'pre-wrap',
  }),
  mono: css({ fontFamily: theme.typography.fontFamilyMonospace }),
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  warn: css({ color: theme.colors.warning.text, fontSize: theme.typography.sm.fontSize }),
  error: css({ color: theme.colors.error.text, fontSize: theme.typography.sm.fontSize }),
  progressPanel: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1),
    padding: theme.spacing(1.5),
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.elevated,
  }),
  progressHeader: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  progressRow: css({ display: 'flex', flexDirection: 'column', gap: 4 }),
  progressTop: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    flexWrap: 'wrap',
  }),
  progressDevice: css({
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  progressAsset: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  progressStage: css({
    textTransform: 'uppercase',
    letterSpacing: '0.05em',
    fontSize: 11,
    color: theme.colors.primary.text,
  }),
  progressPercent: css({
    marginLeft: 'auto',
    fontFamily: theme.typography.fontFamilyMonospace,
    fontSize: theme.typography.sm.fontSize,
  }),
  progressBar: css({
    height: 6,
    borderRadius: 3,
    background: theme.colors.background.secondary,
    overflow: 'hidden',
  }),
  progressFill: css({
    height: '100%',
    background: theme.colors.primary.main,
    transition: 'width .3s ease',
  }),
  progressDetail: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  progressEvents: css({ display: 'flex', flexWrap: 'wrap', gap: 4 }),
  progressEvent: css({
    fontSize: 11,
    color: theme.colors.text.disabled,
    fontFamily: theme.typography.fontFamilyMonospace,
  }),
});
