import { useState } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { Button, LoadingPlaceholder, Tag, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useCapabilities, useCurrentUser } from '@/hooks/_shared';
import { useDashboardStats } from '@/hooks/metrics';
import { useDevices } from '@/hooks/device';
import { useUpdateStatus } from '@/hooks/updates';
import { useGetAlertsSummary } from '@/generated-rq/alerts/alert-rules';
import { useGetDeviceInbox } from '@/generated-rq/inbox/device-inbox';
import { useVyzorTranslation } from '@/hooks/i18n';
import { roleLabelKey } from '@/hooks/permissions';
import { useAuthStore } from '@/stores';
import { Page } from '@/ui/components/layout';
import { AgentOnboarding } from './agent-onboarding';
import { DevicesPanel, type DevicesTab } from './devices-panel';
import { FirstRun } from './first-run';
import { OrgOnboarding } from './org-onboarding';
import { ReleaseBanner } from './release-banner';
import { dismissRelease, isOlderVersion, readDismissedRelease } from '@/lib/release-banner';
import { EstateVitals } from './estate-vitals';
import { NextSteps } from './next-steps';
import { RecentActivity } from './recent-activity';
import { SignalsPanel } from './signals-panel';

function greeting(now: Date = new Date()): string {
  const hour = now.getHours();
  if (hour < 12) return 'Good morning';
  if (hour < 18) return 'Good afternoon';

  return 'Good evening';
}

function firstName(name: string | null): string | null {
  const trimmed = name?.trim();
  if (!trimmed) return null;

  return trimmed.split(/\s+/)[0] ?? null;
}

export function OrgOverviewPage() {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();
  const user = useCurrentUser();
  const capabilities = useCapabilities();
  const { t } = useVyzorTranslation();
  const organizationName = useAuthStore((s) => s.user?.selected_organization?.name ?? null);
  const [devicesTab, setDevicesTab] = useState<DevicesTab>('attention');

  const role = capabilities.myRole ?? null;
  const canInbox = !capabilities.isLoading && capabilities.can('devices.read', 'inbox:*');
  const canApprove = !capabilities.isLoading && capabilities.can('devices.write', 'inbox:*');
  const canDevices = !capabilities.isLoading && capabilities.canAny(['devices.read']);
  const canTelemetry = !capabilities.isLoading && capabilities.canAny(['devices.telemetry.read']);
  const canUpdatesWrite = !capabilities.isLoading && capabilities.canAny(['updates.write']);
  const currentUser = user;
  const canAlerts = !capabilities.isLoading && capabilities.canAny(['alerts.read']);
  const canAssets = !capabilities.isLoading && capabilities.canAny(['assets.read']);
  const canTerminal = !capabilities.isLoading && capabilities.canAny(['devices.launcher.write']);

  const stats = useDashboardStats();
  const alerts = useGetAlertsSummary({ query: { enabled: canAlerts, refetchInterval: 30_000 } });
  const inbox = useGetDeviceInbox(
    { status: 'pending', limit: 5 },
    { query: { enabled: canInbox, refetchInterval: 30_000 } },
  );
  const updates = useUpdateStatus({ enabled: canUpdatesWrite });
  const fleet = useDevices({ limit: 200 });

  const total = stats.data?.total_devices ?? 0;
  const online = stats.data?.online_devices ?? 0;
  const pending = inbox.data?.requests?.length ?? 0;

  const latestVersion = updates.data?.latest?.version ?? null;
  const staleDevices = latestVersion
    ? (fleet.data?.devices ?? []).filter(
        (device) => device.app_version && isOlderVersion(device.app_version, latestVersion),
      ).length
    : 0;
  const [dismissedRelease, setDismissedRelease] = useState<string | null>(() =>
    readDismissedRelease(currentUser.id),
  );
  const showReleaseBanner =
    canUpdatesWrite &&
    Boolean(latestVersion) &&
    staleDevices > 0 &&
    dismissedRelease !== latestVersion;

  const name = firstName(user.name);
  const title = name ? `${greeting()}, ${name}.` : `${greeting()}.`;
  const roleLabel = role
    ? t(roleLabelKey(role), { defaultValue: role.replace('_', ' ') })
    : null;
  const estateLine =
    total === 0
      ? 'No phones yet. Install the agent on one, then approve it here.'
      : `${online} of ${total} ${total === 1 ? 'phone' : 'phones'} online`;
  const subTitle = [estateLine, organizationName, roleLabel].filter(Boolean).join(' · ');

  if (capabilities.isLoading) {
    return (
      <Page title={title} subTitle="One moment.">
        <LoadingPlaceholder text="Reading your account…" />
      </Page>
    );
  }

  if (!capabilities.hasOrganization) {
    return (
      <Page
        title={`Welcome, ${name ?? 'there'}.`}
        subTitle="Your account is ready. One step before the console opens."
      >
        <OrgOnboarding />
      </Page>
    );
  }

  if (!capabilities.hasDevices) {
    return (
      <Page
        title={title}
        subTitle={`No devices in ${organizationName ?? 'this organisation'} yet — enrol the first phone.`}
      >
        <AgentOnboarding />
      </Page>
    );
  }

  const nextSteps = (
    <NextSteps
      devices={total}
      online={online}
      alertRules={alerts.data?.rules_enabled ?? 0}
      canAlerts={canAlerts}
      canEnrol={canApprove}
      canTelemetry={canTelemetry}
    />
  );

  return (
    <Page
      title={title}
      subTitle={subTitle}
      actions={
        <div className={styles.actions}>
          {roleLabel ? <Tag name={roleLabel} icon="users" /> : null}
          {canTerminal ? (
            <Button
              variant="secondary"
              size="sm"
              icon="terminal"
              onClick={() => void navigate({ to: '/app/terminal' } as never)}
            >
              Terminal
            </Button>
          ) : null}
          {canApprove ? (
            <Button
              variant="primary"
              size="sm"
              icon="plus"
              onClick={() => void navigate({ to: '/app/get-started/agent' } as never)}
            >
              Add a device
            </Button>
          ) : canDevices ? (
            <Button
              variant="primary"
              size="sm"
              icon="smartphone"
              onClick={() => void navigate({ to: '/app/devices' } as never)}
            >
              View devices
            </Button>
          ) : null}
        </div>
      }
    >
      <div className={styles.stack}>
        {showReleaseBanner && latestVersion ? (
          <ReleaseBanner
            latestVersion={latestVersion}
            staleDevices={staleDevices}
            onDismiss={() => {
              dismissRelease(currentUser.id, latestVersion);
              setDismissedRelease(latestVersion);
            }}
          />
        ) : null}

        <EstateVitals
          stats={stats.data}
          alerts={alerts.data}
          pendingRequests={pending}
          canInbox={canInbox}
          canAlerts={canAlerts}
          onOpenInbox={() => setDevicesTab('inbox')}
        />

        {total === 0 ? (
          <>
            <FirstRun />
            {nextSteps}
          </>
        ) : null}

        <div className={styles.columns}>
          <DevicesPanel tab={devicesTab} onTabChange={setDevicesTab} />
          {canAlerts || canAssets ? <SignalsPanel canAlerts={canAlerts} canAssets={canAssets} /> : null}
        </div>

        {total > 0 ? nextSteps : null}

        <RecentActivity />
      </div>
    </Page>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(3),
  }),
  columns: css({
    display: 'grid',
    gap: theme.spacing(2),
    gridTemplateColumns: 'minmax(0, 1fr)',
    [theme.breakpoints.up('lg')]: {
      gridTemplateColumns: 'repeat(2, minmax(0, 1fr))',
    },
  }),
  actions: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
  }),
});
