import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import { Button, Icon, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared';
import { useDevices, type DeviceListItem } from '@/hooks/device';
import { useAcknowledgeInbox } from '@/hooks/registration';
import { usePreferencesFormat } from '@/hooks/preferences';
import { useGetDeviceInbox } from '@/generated-rq/inbox/device-inbox';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { HomeEmpty, HomeError, HomeLoading } from './home-empty';
import { HomePanel } from './home-panel';
import { HomeRow, HomeRowList } from './home-row';

export type DevicesTab = 'attention' | 'recent' | 'inbox';

const TAB_IDS: DevicesTab[] = ['attention', 'recent', 'inbox'];

function isDevicesTab(value: string): value is DevicesTab {
  return (TAB_IDS as string[]).includes(value);
}

export interface DevicesPanelProps {
  tab: DevicesTab;
  onTabChange: (tab: DevicesTab) => void;
}

export function DevicesPanel({ tab, onTabChange }: DevicesPanelProps) {
  const styles = useStyles2(getStyles);
  const capabilities = useCapabilities();
  const format = usePreferencesFormat();

  const canInbox = !capabilities.isLoading && capabilities.can('devices.read', 'inbox:*');
  const canApprove = !capabilities.isLoading && capabilities.can('devices.write', 'inbox:*');

  const offline = useDevices({ status: 'offline', limit: 5 });
  const recent = useDevices({ limit: 5, sort: 'last_seen', order: 'desc' });
  const inbox = useGetDeviceInbox(
    { status: 'pending', limit: 5 },
    { query: { enabled: canInbox, refetchInterval: 30_000 } },
  );
  const approve = useAcknowledgeInbox();

  const pending = inbox.data?.requests ?? [];
  const offlineDevices = offline.data?.devices ?? [];
  const recentDevices = recent.data?.devices ?? [];
  const totalDevices = recent.data?.total ?? 0;

  const renderDevice = (device: DeviceListItem) => {
    const imei = device.imei ?? device.id ?? '';
    const name = device.device_name?.trim() || imei || 'Unnamed phone';
    const facts = [device.model, device.app_version ? `agent ${device.app_version}` : null]
      .filter(Boolean)
      .join(' · ');

    return (
      <HomeRow
        key={imei || name}
        to={imei ? '/app/devices/$imei' : undefined}
        params={imei ? { imei } : undefined}
        tone={device.online ? 'online' : 'offline'}
        title={name}
        subtitle={facts || 'No model reported'}
        trailing={device.last_seen ? format.formatTimestamp(device.last_seen) : undefined}
      />
    );
  };

  const approveDevice = (imei: string, name: string) => {
    approve.mutate(
      { imei, data: { action: 'approve' } },
      {
        onSuccess: () => notifySuccess('Device approved', `${name} is now part of the estate.`),
        onError: (error) => notifyError('Could not approve the device', describeError(error)),
      },
    );
  };

  const attentionContent = offline.isLoading ? (
    <HomeLoading text="Checking the estate…" />
  ) : offline.isError ? (
    <HomeError title="Could not load the estate" onRetry={() => void offline.refetch()} />
  ) : offlineDevices.length === 0 ? (
    totalDevices === 0 ? (
      <HomeEmpty
        topic="provisioning"
        title="No phones yet"
        detail="Install the agent on a phone and it appears here once it asks to join."
      />
    ) : (
      <HomeEmpty
        topic="overview"
        title="Every device is online"
        detail="Nothing needs attention right now."
      />
    )
  ) : (
    <HomeRowList label="Devices that need attention">{offlineDevices.map(renderDevice)}</HomeRowList>
  );

  const recentContent = recent.isLoading ? (
    <HomeLoading text="Loading devices…" />
  ) : recent.isError ? (
    <HomeError title="Could not load devices" onRetry={() => void recent.refetch()} />
  ) : recentDevices.length === 0 ? (
    <HomeEmpty
      topic="provisioning"
      title="No phones enrolled yet"
      detail="Install the Vyzorix agent on a phone, then approve the request here."
    />
  ) : (
    <HomeRowList label="Recently seen devices">{recentDevices.map(renderDevice)}</HomeRowList>
  );

  const inboxContent = !canInbox ? (
    <HomeEmpty topic="error-access" title="No access to the device inbox" />
  ) : inbox.isLoading ? (
    <HomeLoading text="Loading requests…" />
  ) : inbox.isError ? (
    <HomeError title="Could not load requests" onRetry={() => void inbox.refetch()} />
  ) : pending.length === 0 ? (
    <HomeEmpty
      topic="members"
      title="No requests waiting"
      detail="A new phone appears here as soon as the agent is installed and opened."
    />
  ) : (
    <HomeRowList label="Devices waiting for approval">
      {pending.map((request) => {
        const imei = request.imei ?? '';
        const name = request.deviceName?.trim() || request.model || imei || 'Unknown phone';
        const facts = [request.manufacturer, request.model, request.osVersion]
          .filter(Boolean)
          .join(' · ');

        return (
          <HomeRow
            key={request.id ?? imei}
            leading={<Icon name="smartphone" size="sm" />}
            tone="warning"
            title={name}
            subtitle={
              request.createdAt
                ? `${facts || 'New phone'} · requested ${format.formatTimestamp(request.createdAt)}`
                : facts || 'New phone'
            }
            trailing={
              canApprove && imei ? (
                <Button
                  variant="primary"
                  size="sm"
                  loading={approve.isPending && approve.variables?.imei === imei}
                  onClick={() => approveDevice(imei, name)}
                >
                  Approve
                </Button>
              ) : undefined
            }
          />
        );
      })}
    </HomeRowList>
  );

  return (
    <HomePanel
      title="Devices"
      active={tab}
      onChange={(next) => {
        if (isDevicesTab(next)) onTabChange(next);
      }}
      tabs={[
        {
          id: 'attention',
          label: 'Offline',
          count: offlineDevices.length || undefined,
          content: attentionContent,
        },
        { id: 'recent', label: 'Recent', content: recentContent },
        { id: 'inbox', label: 'Inbox', count: pending.length || undefined, content: inboxContent },
      ]}
      footer={
        <Link to="/app/devices" className={styles.footerLink}>
          All devices
          <Icon name="arrow-right" size="xs" />
        </Link>
      }
    />
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  footerLink: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: theme.spacing(0.5),
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.link,
    textDecoration: 'none',
    '&:hover': { textDecoration: 'underline' },
  }),
});
