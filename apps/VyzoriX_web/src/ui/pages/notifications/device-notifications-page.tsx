import { useMemo, useState } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import {
  Button,
  Field,
  Icon,
  InfoBox,
  Input,
  LoadingPlaceholder,
  Modal,
  Tag,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useDeviceNotificationHistory } from '@/hooks/settings';
import { useDevices } from '@/hooks/device';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { usePreferencesStore } from '@/stores/preferences-store';
import { usePostV1DeviceClaim } from '@/generated-rq/device/device';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { formatTimestamp } from '@/lib/preferences/format';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { NotificationEmpty } from '@/ui/pages/notifications/notification-empty';

const EVENT_TYPES = [
  'registration_request',
  'device_online',
  'device_offline',
  'command_failed',
] as const;

type DeviceEventType = (typeof EVENT_TYPES)[number];
type Filter = DeviceEventType | 'all';

const EVENT_META: Record<DeviceEventType, { label: string }> = {
  registration_request: { label: 'Registration request' },
  device_online: { label: 'Came online' },
  device_offline: { label: 'Went offline' },
  command_failed: { label: 'Command failed' },
};

interface ClaimPayload {
  deviceId?: string;
  deviceName?: string;
  model?: string;
  manufacturer?: string;
  expiresAt?: number;
}

interface Row {
  id: string;
  type: DeviceEventType;
  deviceId: string;
  deviceName: string;
  at: number;
  message: string;
  payload: ClaimPayload;
}

function isDeviceEventType(value: string): value is DeviceEventType {
  return (EVENT_TYPES as readonly string[]).includes(value);
}

function parsePayload(raw?: string): ClaimPayload {
  if (!raw) return {};
  try {
    return JSON.parse(raw) as ClaimPayload;
  } catch {
    return {};
  }
}

function getStyles(theme: VyzorixTheme) {
  return {
    wrap: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2.5) }),
    claim: css({
      display: 'flex',
      flexDirection: 'column',
      gap: theme.spacing(2),
      padding: theme.spacing(2.5),
      background: theme.colors.background.primary,
      border: `1px solid ${theme.colors.border.weak}`,
      borderRadius: theme.shape.radius.lg,
    }),
    claimHead: css({ display: 'flex', alignItems: 'flex-start', gap: theme.spacing(1.5) }),
    claimTitle: css({
      margin: 0,
      marginBottom: theme.spacing(1),
      fontSize: theme.typography.h6.fontSize,
      fontWeight: theme.typography.fontWeightMedium,
    }),
    claimBody: css({
      display: 'grid',
      gridTemplateColumns: 'minmax(0, 1fr) minmax(0, 1fr) auto',
      alignItems: 'end',
      gap: theme.spacing(1.5),
      '@media (max-width: 720px)': { gridTemplateColumns: '1fr' },
    }),
    tabs: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(1) }),
    tab: css({
      display: 'inline-flex',
      alignItems: 'center',
      gap: theme.spacing(0.5),
      padding: `${theme.spacing(0.5)} ${theme.spacing(1.25)}`,
      borderRadius: theme.shape.radius.pill,
      border: `1px solid ${theme.colors.border.weak}`,
      background: 'transparent',
      color: theme.colors.text.secondary,
      fontFamily: 'inherit',
      fontSize: theme.typography.sm.fontSize,
      cursor: 'pointer',
      '&[aria-pressed="true"]': {
        background: theme.colors.accent.main,
        borderColor: theme.colors.accent.main,
        color: theme.colors.accent.contrastText,
      },
    }),
    list: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
    row: css({
      display: 'flex',
      alignItems: 'center',
      gap: theme.spacing(2),
      width: '100%',
      padding: theme.spacing(1.75, 2),
      border: 0,
      background: theme.colors.background.primary,
      borderRadius: theme.shape.radius.default,
      color: 'inherit',
      font: 'inherit',
      textAlign: 'left',
      cursor: 'pointer',
      '&:hover': { background: theme.colors.background.secondary },
      '&:focus-visible': { outline: `2px solid ${theme.colors.border.strong}` },
    }),
    rowBody: css({ display: 'flex', flexDirection: 'column', gap: 2, flex: 1, minWidth: 0 }),
    rowHead: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
    rowTitle: css({ color: theme.colors.text.primary, fontWeight: theme.typography.fontWeightMedium }),
    rowMeta: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
    rowMessage: css({
      color: theme.colors.text.secondary,
      fontSize: theme.typography.sm.fontSize,
      overflow: 'hidden',
      textOverflow: 'ellipsis',
      whiteSpace: 'nowrap',
    }),
    when: css({
      color: theme.colors.text.secondary,
      fontSize: theme.typography.sm.fontSize,
      whiteSpace: 'nowrap',
    }),
    chevron: css({ flexShrink: 0, color: theme.colors.text.disabled }),
    pager: css({ display: 'flex', alignItems: 'center', justifyContent: 'center', gap: theme.spacing(2) }),
    pageButton: css({
      border: `1px solid ${theme.colors.border.medium}`,
      borderRadius: theme.shape.radius.default,
      padding: `${theme.spacing(0.5)} ${theme.spacing(1.5)}`,
      background: 'transparent',
      color: theme.colors.text.primary,
      fontFamily: 'inherit',
      fontSize: theme.typography.sm.fontSize,
      cursor: 'pointer',
      '&:disabled': { opacity: theme.colors.action.disabledOpacity, cursor: 'not-allowed' },
    }),
    pageInfo: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
    detail: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
    detailRow: css({ display: 'flex', gap: theme.spacing(2), justifyContent: 'space-between' }),
    detailLabel: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
    detailValue: css({ color: theme.colors.text.primary, textAlign: 'right', wordBreak: 'break-word' }),
    detailActions: css({
      display: 'flex',
      justifyContent: 'flex-end',
      gap: theme.spacing(1),
      marginTop: theme.spacing(1),
    }),
  };
}

export function DeviceNotificationsPage() {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();
  const pageSize = usePreferencesStore((state) => state.tablePageSize);
  const { can } = useCapabilities();
  const canClaim = can('devices.write', 'devices:*');
  const [filter, setFilter] = useState<Filter>('all');
  const [offset, setOffset] = useState(0);
  const [selected, setSelected] = useState<Row | null>(null);

  const params = useMemo(
    () => ({
      limit: pageSize,
      offset,
      channel: 'in_app',
      ...(filter === 'all' ? {} : { eventType: filter }),
    }),
    [pageSize, offset, filter],
  );

  const notifications = useDeviceNotificationHistory(params);
  const devices = useDevices();

  const names = useMemo(() => {
    const map = new Map<string, string>();
    const list = (devices.data as { devices?: Array<Record<string, unknown>> } | undefined)?.devices ?? [];
    for (const device of list) {
      const id = String(device.imei ?? device.id ?? '');
      if (id) {
        map.set(
          id,
          String(device.deviceName ?? device.name ?? device.model ?? device.imei ?? id),
        );
      }
    }
    return map;
  }, [devices.data]);

  const result = notifications.data as
    | { entries?: Array<Record<string, unknown>>; total?: number }
    | undefined;
  const total = result?.total ?? 0;

  const rows = useMemo<Row[]>(() => {
    const out: Row[] = [];
    for (const entry of result?.entries ?? []) {
      const type = String(entry.eventType ?? '').toLowerCase();
      if (!isDeviceEventType(type)) continue;
      const payload = parsePayload(typeof entry.payload === 'string' ? entry.payload : undefined);
      const deviceId = String(entry.deviceId ?? payload.deviceId ?? '');
      const label =
        String(entry.deviceName ?? '') ||
        payload.deviceName ||
        payload.model ||
        names.get(deviceId) ||
        deviceId;

      out.push({
        id: String(entry.id ?? `${type}-${deviceId}-${entry.sentAt ?? 0}`),
        type,
        deviceId,
        deviceName: label,
        at: Number(entry.sentAt ?? 0),
        message: String(entry.errorMsg ?? ''),
        payload,
      });
    }
    return out.sort((a, b) => b.at - a.at);
  }, [result, names]);

  const page = Math.floor(offset / pageSize) + 1;
  const pageCount = Math.max(1, Math.ceil(total / pageSize));

  const changeFilter = (next: Filter) => {
    setFilter(next);
    setOffset(0);
  };

  if (notifications.isLoading) return <LoadingPlaceholder text="Loading device notifications…" />;
  if (notifications.isError) {
    return (
      <ApiErrorSurface
        title="Could not load device notifications"
        error={notifications.error}
        onRetry={() => void notifications.refetch()}
      />
    );
  }

  return (
    <div className={styles.wrap}>
      {canClaim ? <ClaimDeviceCard /> : null}

      <div className={styles.tabs} role="group" aria-label="Filter by event">
        <button
          type="button"
          className={styles.tab}
          aria-pressed={filter === 'all'}
          onClick={() => changeFilter('all')}
        >
          All
          {total > 0 ? <Tag name={String(total)} /> : null}
        </button>
        {EVENT_TYPES.map((type) => (
          <button
            key={type}
            type="button"
            className={styles.tab}
            aria-pressed={filter === type}
            onClick={() => changeFilter(type)}
          >
            {EVENT_META[type].label}
          </button>
        ))}
      </div>

      {rows.length === 0 ? (
        filter === 'all' ? (
          <NotificationEmpty
            variant="devices"
            title="No device notifications yet"
            detail="When a device asks to register, comes online, goes offline or fails a command, it appears here. Registration requests also notify instance administrators."
          />
        ) : (
          <NotificationEmpty
            variant="filtered"
            title="No notifications of that kind"
            detail="There are device notifications in this window, but none of the kind you picked. Choose All to see them."
          />
        )
      ) : (
        <div className={styles.list}>
          {rows.map((row) => (
            <button key={row.id} type="button" className={styles.row} onClick={() => setSelected(row)}>
              <span className={styles.rowBody}>
                <span className={styles.rowHead}>
                  <span className={styles.rowTitle}>{EVENT_META[row.type].label}</span>
                  {row.type === 'registration_request' ? <Tag name="Action needed" /> : null}
                </span>
                <span className={styles.rowMeta}>
                  {row.deviceName}
                  {row.deviceId && row.deviceName !== row.deviceId ? ` · ${row.deviceId}` : ''}
                </span>
                {row.message ? <span className={styles.rowMessage}>{row.message}</span> : null}
              </span>
              <span className={styles.when}>{formatTimestamp(row.at, { relative: true })}</span>
              <Icon name="chevron-right" size="sm" className={styles.chevron} />
            </button>
          ))}
        </div>
      )}

      {total > pageSize ? (
        <div className={styles.pager}>
          <button
            type="button"
            className={styles.pageButton}
            disabled={offset === 0}
            onClick={() => setOffset(Math.max(0, offset - pageSize))}
          >
            Previous
          </button>
          <span className={styles.pageInfo}>
            Page {page} of {pageCount}
          </span>
          <button
            type="button"
            className={styles.pageButton}
            disabled={offset + pageSize >= total}
            onClick={() => setOffset(offset + pageSize)}
          >
            Next
          </button>
        </div>
      ) : null}

      <Modal
        title={selected ? EVENT_META[selected.type].label : 'Device notification'}
        isOpen={selected !== null}
        onDismiss={() => setSelected(null)}
        width={560}
      >
        {selected ? (
          <DeviceNotificationDetail
            row={selected}
            canClaim={canClaim}
            onOpenDevice={() => {
              if (!selected.deviceId) return;
              setSelected(null);
              void navigate({
                to: '/app/devices/$imei',
                params: { imei: selected.deviceId },
              } as never);
            }}
            onEnterCode={() => {
              setSelected(null);
              window.setTimeout(() => {
                document.querySelector<HTMLInputElement>('input[aria-label="Pairing code"]')?.focus();
              }, 0);
            }}
          />
        ) : null}
      </Modal>
    </div>
  );
}

function ClaimDeviceCard() {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();
  const [code, setCode] = useState('');
  const [name, setName] = useState('');
  const claim = usePostV1DeviceClaim();

  const submit = () => {
    const pairingCode = code.trim();
    if (!pairingCode) return;
    claim.mutate(
      { data: { pairingCode, ...(name.trim() ? { name: name.trim() } : {}) } },
      {
        onSuccess: (result) => {
          const deviceId = (result as unknown as { deviceId?: string } | undefined)?.deviceId;
          notifySuccess('Device claimed', 'The device is now part of this organisation.');
          setCode('');
          setName('');
          if (deviceId) {
            void navigate({ to: '/app/devices/$imei', params: { imei: deviceId } } as never);
          }
        },
        onError: (error) => notifyError('Could not claim the device', describeError(error)),
      },
    );
  };

  return (
    <section className={styles.claim}>
      <div className={styles.claimHead}>
        <Icon name="smartphone" size="lg" />
        <div>
          <h3 className={styles.claimTitle}>Claim a device</h3>
          <InfoBox title="Where the code comes from">
            The device shows a pairing code while it waits to be claimed. Enter it here to bind the
            device to this organisation. Codes expire after ten minutes.
          </InfoBox>
        </div>
      </div>
      <div className={styles.claimBody}>
        <Field label="Pairing code" required>
          <Input
            value={code}
            onChange={(event) => setCode(event.target.value.toUpperCase())}
            placeholder="K7QM-3X2P"
            autoComplete="off"
            aria-label="Pairing code"
          />
        </Field>
        <Field label="Device name" description="Optional. Leave blank to use the model.">
          <Input
            value={name}
            onChange={(event) => setName(event.target.value)}
            placeholder="Pixel 8"
            aria-label="Device name"
          />
        </Field>
        <Button variant="primary" onClick={submit} loading={claim.isPending} disabled={!code.trim()}>
          Claim device
        </Button>
      </div>
    </section>
  );
}

function DeviceNotificationDetail({
  row,
  canClaim,
  onOpenDevice,
  onEnterCode,
}: {
  row: Row;
  canClaim: boolean;
  onOpenDevice: () => void;
  onEnterCode: () => void;
}) {
  const styles = useStyles2(getStyles);
  const payload = row.payload;
  const expires = payload.expiresAt ? new Date(payload.expiresAt).toLocaleString() : null;
  const hardware = [payload.manufacturer, payload.model].filter(Boolean).join(' ');

  return (
    <div className={styles.detail}>
      <div className={styles.detailRow}>
        <span className={styles.detailLabel}>Device</span>
        <span className={styles.detailValue}>{row.deviceName}</span>
      </div>
      {row.deviceId ? (
        <div className={styles.detailRow}>
          <span className={styles.detailLabel}>Device ID</span>
          <span className={styles.detailValue}>{row.deviceId}</span>
        </div>
      ) : null}
      {hardware ? (
        <div className={styles.detailRow}>
          <span className={styles.detailLabel}>Hardware</span>
          <span className={styles.detailValue}>{hardware}</span>
        </div>
      ) : null}
      <div className={styles.detailRow}>
        <span className={styles.detailLabel}>When</span>
        <span className={styles.detailValue}>{new Date(row.at).toLocaleString()}</span>
      </div>
      {expires ? (
        <div className={styles.detailRow}>
          <span className={styles.detailLabel}>Code expires</span>
          <span className={styles.detailValue}>{expires}</span>
        </div>
      ) : null}
      {row.message ? (
        <div className={styles.detailRow}>
          <span className={styles.detailLabel}>Detail</span>
          <span className={styles.detailValue}>{row.message}</span>
        </div>
      ) : null}
      <div className={styles.detailActions}>
        {row.deviceId ? (
          <Button variant="secondary" size="sm" onClick={onOpenDevice}>
            Open device
          </Button>
        ) : null}
        {row.type === 'registration_request' && canClaim ? (
          <Button variant="primary" size="sm" onClick={onEnterCode}>
            Enter claim code
          </Button>
        ) : null}
      </div>
    </div>
  );
}
