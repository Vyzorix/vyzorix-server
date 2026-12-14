import { HeadContent, Navigate, Outlet, Scripts, createRootRoute, useRouterState } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { BrandingProvider, LoadingPlaceholder, OverlayProvider, resolveBranding } from "@vyzorix/ui";
import { QueryProvider } from "@/providers/query-provider";
import { ThemeProvider } from "@/providers/theme-provider";
import { VyzorI18nProvider } from "@/providers/vyzor-i18n-provider";
import { VyzorAnalyticsProvider } from "@/providers/vyzor-analytics-provider";
import { VyzorPageViewTracker } from "@/ui/components/analytics/vyzor-page-view-tracker";
import { ToastProvider } from "@/providers/toast-provider";
import { useInitConnectivity } from "@/hooks/connectivity/use-connectivity";
import { useSessionBootstrap } from "@/hooks/auth";
import { useOnboardingGate } from "@/hooks/onboarding";
import { LocalStoreCacheProvider } from "@/providers/local-store-cache-provider";
import { registerServiceWorker } from "@/lib/pwa/register";
import { useThemeScope } from "@/hooks/theme/use-theme-preference";
import { VyzorErrorBoundary } from "@/ui/components/error/vyzor-error-boundary";
import { StaleChunkGuard } from "@/ui/components/error/stale-chunk-guard";
import { VyzorRouteError } from "@/ui/components/error/vyzor-route-error";
import { VyzorConsentBanner } from "@/ui/components/analytics/vyzor-consent-banner";
import { OfflineBanner } from "@/ui/components/connectivity/offline-banner";
import { AppShell } from "@/ui/components/layout";
import { OrganisationGate } from "@/ui/components/layout/organisation-gate";
import { DeviceGate } from "@/ui/components/layout/device-gate";
import { LegalConsentGate } from "@/ui/components/layout/legal-consent-gate";
import { SessionIdleGuard } from "@/ui/components/layout/session-idle-guard";
import { StepUpProvider } from "@/providers/step-up-provider";
import { CacheInvalidationProvider } from "@/providers/cache-invalidation-provider";
import { RecoveryProvider } from "@/providers/recovery-provider";
import { useAuthStore } from "@/stores";
import { useOnboardingStore } from "@/stores/onboarding-store";
import { brandingSettings } from "@/lib/branding";

const branding = resolveBranding(brandingSettings);

function isPublicPath(pathname: string): boolean {
  return (
    pathname === "/" ||
    pathname === "/about" ||
    pathname === "/get-started" ||
    pathname === "/login" ||
    pathname === "/signup" ||
    pathname === "/forgot-password" ||
    pathname === "/reset-password" ||
    pathname === "/verify-email" ||
    pathname.startsWith("/verify-email/") ||
    pathname === "/auth/callback" ||
    pathname.startsWith("/invite/") ||
    pathname === "/legal" ||
    pathname.startsWith("/legal/") ||
    pathname === "/marketing" ||
    pathname.startsWith("/marketing/")
  );
}

const AUTH_ENTRY_PATHS = new Set([
  "/get-started",
  "/login",
  "/signup",
  "/forgot-password",
  "/reset-password",
]);

const DARK_THEME_IDS = ["dark", "burgundy", "matrix", "tron", "synthwave"];
const ANTI_FLASH = `(function(){try{
var id=localStorage.getItem('vyzorix.theme');
var follow=localStorage.getItem('vyzorix.theme.followSystem')==='true';
if(follow){id=(window.matchMedia&&window.matchMedia('(prefers-color-scheme: dark)').matches)?'dark':'light';}
var mode=(${JSON.stringify(DARK_THEME_IDS)}).indexOf(id)>=0?'dark':'light';
document.documentElement.style.colorScheme=mode;
document.documentElement.style.background=mode==='dark'?'#161616':'#ffffff';
}catch(e){}})();`;

const BOOT_MIN_MS = 3000;
const BOOT_SHOWN_KEY = "vyzorix.booted";
const BOOT_GIF = "/brand/vyzorix_boot_assemble.gif";

const BOOT_MARKUP = `<style>
#vyzorix-boot{position:fixed;inset:0;display:flex;align-items:center;justify-content:center;background:#161616;z-index:9999}
#vyzorix-boot img{width:min(440px,72vw);height:auto;display:block}
</style>
<div id="vyzorix-boot" role="status" aria-label="Loading">
<img src="${BOOT_GIF}" alt="" aria-hidden="true"/>
</div>`;

function prefersReducedMotion(): boolean {
  if (typeof window === "undefined") return false;
  try {
    const raw = window.localStorage.getItem("vyzorix-preferences");
    if (raw) {
      const parsed = JSON.parse(raw) as { state?: { reduceMotion?: boolean } };
      if (parsed?.state?.reduceMotion === true) return true;
    }
  } catch {
    void 0;
  }
  return (
    typeof window.matchMedia === "function" &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches
  );
}

function BootGate({ children }: { children: React.ReactNode }) {
  const pathname = useRouterState({ select: (state) => state.location.pathname });
  const isPublic = isPublicPath(pathname);
  const [ready, setReady] = useState(false);

  useEffect(() => {
    let alreadyShown = false;
    try {
      alreadyShown = window.sessionStorage.getItem(BOOT_SHOWN_KEY) === "true";
    } catch {
      void 0;
    }

    if (isPublic || alreadyShown || prefersReducedMotion()) {
      setReady(true);
      return;
    }

    try {
      window.sessionStorage.setItem(BOOT_SHOWN_KEY, "true");
    } catch {
      void 0;
    }

    const id = window.setTimeout(() => setReady(true), BOOT_MIN_MS);
    return () => window.clearTimeout(id);
  }, [isPublic]);

  return (
    <>
      {children}
      {!ready ? <div dangerouslySetInnerHTML={{ __html: BOOT_MARKUP }} /> : null}
    </>
  );
}

function Shell() {
  const sessionChecked = useAuthStore((s) => s.sessionChecked);
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  const onboardingStatus = useOnboardingStore((s) => s.status);
  const pathname = useRouterState({ select: (state) => state.location.pathname });
  const isPublic = isPublicPath(pathname);
  const isConsole = pathname === "/app" || pathname.startsWith("/app/");
  const onboardingPending = onboardingStatus === "pending";

  if (!sessionChecked) return isPublic ? <Outlet /> : null;

  if (!isAuthenticated) {
    if (isPublic) return <Outlet />;
    return <Navigate to="/login" replace />;
  }

  if (onboardingStatus === "unknown") {
    if (isPublic && !AUTH_ENTRY_PATHS.has(pathname)) return <Outlet />;

    return (
      <div
        style={{
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          minHeight: "100vh",
        }}
      >
        <LoadingPlaceholder text="Preparing your workspace…" />
      </div>
    );
  }

  if (AUTH_ENTRY_PATHS.has(pathname)) {
    return <Navigate to={onboardingPending ? "/welcome" : "/app"} replace />;
  }
  if (pathname === "/welcome") return <Outlet />;
  if (isPublic) return <Outlet />;
  if (onboardingPending) return <Navigate to="/welcome" replace />;
  if (!isConsole) return <Navigate to="/app" replace />;

  return (
    <>
      <LegalConsentGate>
        <AppShell>
          <OrganisationGate>
            <DeviceGate>
              <Outlet />
            </DeviceGate>
          </OrganisationGate>
        </AppShell>
      </LegalConsentGate>
      <SessionIdleGuard />
    </>
  );
}

function ThemeScope() {
  useThemeScope();
  return null;
}

function RootComponent() {
  useSessionBootstrap();
  useOnboardingGate();
  useInitConnectivity();

  useEffect(() => {
    registerServiceWorker();
  }, []);

  return (
    <QueryProvider>
      <LocalStoreCacheProvider>
      <BrandingProvider settings={brandingSettings}>
        <ThemeProvider>
          <OverlayProvider mode="auto">
            <VyzorI18nProvider>
              <ThemeScope />
              <VyzorAnalyticsProvider>
                <VyzorPageViewTracker />
                <ToastProvider>
                  <VyzorErrorBoundary>
                    <BootGate>
                      <StaleChunkGuard />
                      <Shell />
                      <CacheInvalidationProvider />
                      <RecoveryProvider />
                      <StepUpProvider />
                      <OfflineBanner />
                      <VyzorConsentBanner />
                    </BootGate>
                  </VyzorErrorBoundary>
                </ToastProvider>
              </VyzorAnalyticsProvider>
            </VyzorI18nProvider>
          </OverlayProvider>
        </ThemeProvider>
      </BrandingProvider>
      </LocalStoreCacheProvider>
    </QueryProvider>
  );
}

function RootDocument({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <head>
        <meta charSet="utf-8" />
        <meta name="viewport" content="width=device-width, initial-scale=1" />
        <meta name="color-scheme" content="dark light" />
        {}
        <link rel="icon" type="image/svg+xml" href="/brand/icon.svg" sizes="any" />
        <link rel="icon" type="image/png" sizes="192x192" href="/brand/icon-192.png" />
        <link rel="icon" type="image/png" sizes="48x48" href="/brand/favicon-48.png" />
        <link rel="icon" href="/favicon.ico" sizes="any" />
        <link rel="icon" type="image/png" sizes="32x32" href={branding.favIcon} />
        <link rel="icon" type="image/png" sizes="16x16" href="/brand/favicon-16.png" />
        <link rel="apple-touch-icon" sizes="180x180" href={branding.appleTouchIcon} />
        <link rel="mask-icon" href={branding.maskIcon} color={branding.maskIconColor} />
        <meta name="theme-color" content={branding.maskIconColor} />
        <link rel="manifest" href="/manifest.webmanifest" />
        <meta name="apple-mobile-web-app-capable" content="yes" />
        <meta name="apple-mobile-web-app-status-bar-style" content="black-translucent" />
        <meta name="apple-mobile-web-app-title" content="Vyzorix" />
        <link rel="stylesheet" href="/fonts/fonts.css" />
        <script dangerouslySetInnerHTML={{ __html: ANTI_FLASH }} />
        <HeadContent />
      </head>
      <body>
        {children}
        <Scripts />
      </body>
    </html>
  );
}

export const Route = createRootRoute({
  component: RootComponent,
  shellComponent: RootDocument,
  head: () => ({
    meta: [
      { title: branding.appTitle },
      {
        name: "description",
        content:
          "Vyzorix is a self-hosted console for a small estate of Android phones: enrol a device, run commands, and watch telemetry, logs and updates from one dashboard.",
      },
      { property: "og:site_name", content: "Vyzorix" },
      { property: "og:type", content: "website" },
      { name: "twitter:card", content: "summary_large_image" },
    ],
  }),
  errorComponent: ({ error }) => <VyzorRouteError error={error} />,
});
