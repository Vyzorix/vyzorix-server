import { useQuery } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import {
  Activity,
  ThermometerSun,
  Volume2,
  Wifi,
  Clock,
  ShieldAlert,
  Cpu,
  AudioLines,
} from "lucide-react";
import type { JSX } from "react";
import { useEffect, useState } from "react";
import {
  ResponsiveContainer,
  LineChart,
  Line,
  CartesianGrid,
  XAxis,
  YAxis,
  Tooltip,
  ReferenceLine,
} from "recharts";
import { toast } from "sonner";

import SpinningBlocksLoader from "@/components/auth/SpinningBlocksLoader";
import AppLayout from "@/components/layout/AppLayout";
import { MetricSkeleton } from "@/components/loading/page-skeleton";
import { StatusBadge, type DeviceHealth } from "@/components/status-badge";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Progress } from "@/components/ui/progress";
import { useServerHealth } from "@/hooks/use-server-health";
import { useDashboardData } from "@/lib/api/graphql";
import { useStream } from "@/lib/device-stream-context";
import { formatRelative, formatUptime } from "@/lib/format";
import { getDeviceStatus, getVersion } from "@/lib/vyzorix-api";
import { useVyzorixConfig } from "@/lib/vyzorix-config";

// GraphQL imports

const tip = {
  background: "var(--popover)",
  border: "1px solid var(--border)",
  borderRadius: 8,
  fontSize: 12,
};

const deriveHealth = (
  online: boolean,
  riskScore: number | undefined,
  thermal: number | undefined,
  th: { riskWarn: number; riskCrit: number; thermalWarn: number; thermalCrit: number },
): DeviceHealth => {
  if (!online) return "offline";
  if ((riskScore ?? 0) >= th.riskCrit || (thermal ?? 0) >= th.thermalCrit) return "critical";
  if ((riskScore ?? 0) >= th.riskWarn || (thermal ?? 0) >= th.thermalWarn) return "warning";
  return "online";
};

const formatDeviceClass = (deviceClass: string | undefined): string => {
  if (!deviceClass) return "Unknown Device";
  return deviceClass.replace(/_/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
};

const getRiskHint = (
  riskScore: number | undefined,
  thresholds: { riskCrit: number; riskWarn: number },
): string => {
  if (riskScore == null) return "No data received";
  if (riskScore >= thresholds.riskCrit) return "Critical — soft reboot predicted";
  if (riskScore >= thresholds.riskWarn) return "Investigate";
  return "Healthy";
};

const getThermalHint = (
  thermalTemp: number | undefined,
  thresholds: { thermalCrit: number; thermalWarn: number },
): string => {
  if (thermalTemp == null) return "No data received";
  if (thermalTemp >= thresholds.thermalCrit) return "THROTTLE_HEAVY";
  if (thermalTemp >= thresholds.thermalWarn) return "THROTTLE_LIGHT";
  return "NONE";
};

const getSpeakerValue = (speakerOn: boolean | undefined | null): string => {
  if (speakerOn == null) return "—";
  return speakerOn ? "FORCED" : "OFF";
};

const Metric = ({
  icon: Icon,
  label,
  value,
  hint,
}: {
  icon: typeof Activity;
  label: string;
  value: string;
  hint?: string;
}): JSX.Element => {
  return (
    <div className="rounded-md border p-3">
      <div className="flex items-center justify-between text-xs text-muted-foreground">
        <span>{label}</span>
        <Icon className="h-3.5 w-3.5" />
      </div>
      <p className="mt-1 text-xl font-semibold">{value}</p>
      {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
    </div>
  );
};

const KV = ({ k, v }: { k: string; v: string }): JSX.Element => {
  return (
    <div className="flex items-center justify-between gap-3">
      <span className="text-xs text-muted-foreground">{k}</span>
      <span className="font-mono text-xs">{v}</span>
    </div>
  );
};

const ChartShell = ({
  data,
  thresholds,
}: {
  data: { i: number; v: number }[];
  thresholds?: number[];
}): JSX.Element => {
  if (data.length === 0) {
    return (
      <div className="flex h-48 items-center justify-center text-xs text-muted-foreground">
        No data available
      </div>
    );
  }
  return (
    <div className="h-48 w-full">
      <ResponsiveContainer width="100%" height="100%">
        <LineChart data={data} margin={{ top: 5, right: 10, left: -20, bottom: 0 }}>
          <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" />
          <XAxis dataKey="i" hide />
          <YAxis stroke="var(--muted-foreground)" fontSize={10} />
          <Tooltip contentStyle={tip} />
          {thresholds?.map((y) => (
            <ReferenceLine key={y} y={y} stroke="var(--muted-foreground)" strokeDasharray="3 3" />
          ))}
          <Line
            type="monotone"
            dataKey="v"
            stroke="var(--primary)"
            dot={false}
            strokeWidth={2}
            isAnimationActive={false}
          />
        </LineChart>
      </ResponsiveContainer>
    </div>
  );
};

const DashboardPage = (): JSX.Element => {
  const { serverUrl, deviceId, thresholds } = useVyzorixConfig();
  const health = useServerHealth(serverUrl);
  const stream = useStream();
  const t = stream.lastTelemetry;

  // Show spinning loader during initial hydration (minimum 2 seconds)
  const [showSpinner, setShowSpinner] = useState(true);

  useEffect(() => {
    // Force minimum spinner display time for UX
    const timer = setTimeout(() => {
      setShowSpinner(false);
    }, 2000);
    return () => clearTimeout(timer);
  }, []);

  // Handle OAuth success toast from cookie-based OAuth flow
  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const oauth = params.get("oauth");
    const isNew = params.get("new") === "true";

    if (oauth === "success") {
      if (isNew) {
        toast.success("Welcome! Your operator account has been created.");
      } else {
        toast.success("Welcome back!");
      }
      // Clean up URL
      window.history.replaceState({}, "", window.location.pathname);
    }
  }, []);

  const status = useQuery({
    queryKey: ["vyzorix", "status", serverUrl, deviceId],
    queryFn: () => getDeviceStatus(serverUrl, deviceId),
    enabled: Boolean(serverUrl) && Boolean(deviceId) && health.data?.ok === true,
    refetchInterval: 15_000,
    retry: false,
  });

  const version = useQuery({
    queryKey: ["vyzorix", "version", serverUrl],
    queryFn: () => getVersion(serverUrl),
    enabled: health.data?.ok === true,
    retry: false,
  });

  // GraphQL: Get devices and connections in a single query
  const { data: dashboardData, isLoading: _isLoadingDashboard } = useDashboardData(100, {
    queryKey: ["vyzorix", "dashboard", serverUrl],
    enabled: health.data?.ok === true,
    refetchInterval: 15_000,
  });

  // Map GraphQL devices to the format expected by the UI
  const devices =
    dashboardData?.devices.map((d) => ({
      deviceId: d.id,
      online: d.online,
      lastSeen: d.lastSeen ? new Date(d.lastSeen).getTime() : undefined,
      appVersion: d.version,
      deviceClass: d.deviceClass,
    })) ?? [];

  const online = status.data?.online ?? stream.state === "connected";
  const deviceHealth = deriveHealth(online, t?.riskScore, t?.thermalTemp, thresholds);

  const riskSeries = stream.telemetryHistory.map((f, i) => ({ i, v: f.riskScore ?? 0 }));
  const thermalSeries = stream.telemetryHistory.map((f, i) => ({ i, v: f.thermalTemp ?? 0 }));

  // Show spinning blocks loader during initial hydration
  if (showSpinner) {
    return (
      <div className="flex h-[calc(100vh-12rem)] items-center justify-center">
        <SpinningBlocksLoader />
      </div>
    );
  }

  return (
    <div className="space-y-4">
      {/* Connection banner */}
      {health.data?.ok === false || health.isError ? (
        <Card className="border-destructive/40">
          <CardContent className="flex items-start gap-3 py-4 text-sm">
            <ShieldAlert className="mt-0.5 h-4 w-4 text-destructive" />
            <div className="space-y-1">
              <p className="font-medium">Cannot reach update server</p>
              <p className="text-muted-foreground">
                Tried <code className="text-xs">{serverUrl}/healthz</code>. Start it with{" "}
                <code className="text-xs">go run .</code> or change the URL in Settings.
              </p>
            </div>
          </CardContent>
        </Card>
      ) : null}

      {/* Hero device card */}
      {status.isLoading || health.isLoading ? (
        <Card>
          <CardHeader>
            <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
              <div className="space-y-2">
                <div className="h-6 w-40 animate-pulse rounded-md bg-muted" />
                <div className="h-4 w-64 animate-pulse rounded-md bg-muted" />
              </div>
              <div className="h-6 w-20 animate-pulse rounded-full bg-muted" />
            </div>
          </CardHeader>
          <CardContent className="grid gap-3 md:grid-cols-4">
            {Array.from({ length: 4 }).map((_, i) => (
              <MetricSkeleton key={i} />
            ))}
          </CardContent>
        </Card>
      ) : (
        <Card>
          <CardHeader className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
            <div>
              <CardTitle className="flex items-center gap-2">
                {status.data?.deviceClass
                  ? formatDeviceClass(status.data.deviceClass)
                  : "No Device"}
                {deviceId && (
                  <span className="text-xs font-normal text-muted-foreground">· {deviceId}</span>
                )}
              </CardTitle>
              <CardDescription>
                {(status.data?.appVersion ?? version.data?.version)
                  ? `VyzorixAudioRouter daemon · ${status.data?.appVersion ?? version.data?.version}`
                  : "Not connected to device"}
              </CardDescription>
            </div>
            <div className="flex items-center gap-2">
              <StatusBadge status={deviceHealth} />
              <Badge variant="outline" className="gap-1.5">
                <Wifi className="h-3 w-3" />
                {stream.state}
              </Badge>
            </div>
          </CardHeader>
          <CardContent className="grid gap-3 md:grid-cols-4">
            <Metric
              icon={Activity}
              label="Risk score"
              value={t?.riskScore != null ? `${t.riskScore}` : "—"}
              hint={getRiskHint(t?.riskScore, thresholds)}
            />
            <Metric
              icon={ThermometerSun}
              label="Thermal"
              value={t?.thermalTemp != null ? `${t.thermalTemp.toFixed(1)}°C` : "—"}
              hint={getThermalHint(t?.thermalTemp, thresholds)}
            />
            <Metric
              icon={Clock}
              label="Uptime"
              value={formatUptime(t?.uptime)}
              hint={`Last seen ${formatRelative(status.data?.lastSeen)}`}
            />
            <Metric
              icon={Volume2}
              label="Speaker"
              value={getSpeakerValue(t?.speakerOn)}
              hint={t?.activeDevice ?? "—"}
            />
          </CardContent>
        </Card>
      )}

      {/* Live signals */}
      {status.isLoading || health.isLoading ? (
        <div className="grid gap-4 lg:grid-cols-2">
          {[0, 1].map((i) => (
            <Card key={i}>
              <CardHeader className="pb-2">
                <div className="h-4 w-32 animate-pulse rounded-md bg-muted" />
              </CardHeader>
              <CardContent>
                <div className="h-48 w-full animate-pulse rounded-md bg-muted" />
              </CardContent>
            </Card>
          ))}
        </div>
      ) : (
        <div className="grid gap-4 lg:grid-cols-2">
          <Card>
            <CardHeader className="pb-2">
              <CardTitle className="text-base">Risk score · live</CardTitle>
              <CardDescription>{stream.telemetryHistory.length} frames buffered</CardDescription>
            </CardHeader>
            <CardContent>
              <ChartShell
                data={riskSeries}
                thresholds={[thresholds.riskWarn, thresholds.riskCrit]}
              />
            </CardContent>
          </Card>
          <Card>
            <CardHeader className="pb-2">
              <CardTitle className="text-base">Thermal · live (°C)</CardTitle>
              <CardDescription>From DeviceSignal.thermalTemp</CardDescription>
            </CardHeader>
            <CardContent>
              <ChartShell
                data={thermalSeries}
                thresholds={[thresholds.thermalWarn, thresholds.thermalCrit]}
              />
            </CardContent>
          </Card>
        </div>
      )}

      {/* Route + capture summary */}
      {status.isLoading || health.isLoading ? (
        <div className="grid gap-4 lg:grid-cols-3">
          {[0, 1, 2].map((i) => (
            <Card key={i}>
              <CardHeader>
                <div className="h-4 w-28 animate-pulse rounded-md bg-muted" />
              </CardHeader>
              <CardContent className="space-y-2">
                {Array.from({ length: 3 }).map((_, j) => (
                  <div key={j} className="h-3 w-full animate-pulse rounded bg-muted" />
                ))}
              </CardContent>
            </Card>
          ))}
        </div>
      ) : (
        <div className="grid gap-4 lg:grid-cols-3">
          <Card>
            <CardHeader>
              <CardTitle className="text-base flex items-center gap-2">
                <AudioLines className="h-4 w-4" /> Route state
              </CardTitle>
            </CardHeader>
            <CardContent className="space-y-3 text-sm">
              <KV k="Active device" v={t?.activeDevice ?? "—"} />
              <KV k="Audio mode" v={t?.audioMode != null ? `${t.audioMode}` : "—"} />
              <KV k="Speaker" v={getSpeakerValue(t?.speakerOn)} />
            </CardContent>
          </Card>
          <Card>
            <CardHeader>
              <CardTitle className="text-base flex items-center gap-2">
                <Cpu className="h-4 w-4" /> Capture buffer
              </CardTitle>
            </CardHeader>
            <CardContent className="space-y-3">
              <Progress value={t?.bufferLevel ?? 0} />
              <p className="text-xs text-muted-foreground">
                {t?.bufferLevel ?? 0}% fill · underrun threshold {thresholds.bufferWarn}%
              </p>
            </CardContent>
          </Card>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">Update server</CardTitle>
            </CardHeader>
            <CardContent className="space-y-2 text-sm">
              <KV k="Latest version" v={version.data?.version ?? "—"} />
              <KV
                k="Version code"
                v={version.data?.version_code != null ? `${version.data.version_code}` : "—"}
              />
              <KV k="Health" v={health.data?.ok ? "ok" : "down"} />
              <KV k="Estate devices" v={`${dashboardData?.deviceCount ?? devices.length ?? 0}`} />
            </CardContent>
          </Card>
        </div>
      )}
    </div>
  );
};

export const Route = createFileRoute("/dashboard")({
  head: () => ({ meta: [{ title: "Dashboard — Vyzorix" }] }),
  component: () => (
    <AppLayout title="Dashboard">
      <DashboardPage />
    </AppLayout>
  ),
});
