import { ExecutorAvailabilityProvider } from "@/hooks/domains/system/use-executor-policy";
import { ShortcutTargetProvider } from "@/lib/keyboard/shortcut-targets";
import { StrictMode, useEffect } from "react";
import { createRoot } from "react-dom/client";
import "katex/dist/katex.min.css";
import "@/app/globals.css";
import { setOnUnauthorized } from "@/lib/api/client";
import { scheduleFrontendErrorReport } from "@/lib/api/domains/frontend-error-log-api";
import { setBackendReloadDiagnosticReporter } from "@/lib/platform/backend-reload-coordinator";
import { useAppStoreApi, StateProvider } from "@/components/state-provider";
import { SystemInfoQueryProvider } from "@/components/system-info-query-provider";
import { PluginBootBridge } from "@/lib/plugins/plugin-boot-bridge";
import { i18n, preloadLocale } from "@/lib/i18n";
import { resolveInitialLocale } from "@/lib/i18n/boot";
import { shouldInstallBrowserDemo } from "@/lib/browser-demo/mode";
import { AppShell } from "./app-shell";
import { prepareDesktopTaskLayout } from "@/components/task/desktop-layout-loader";
import { getCurrentResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { AuthGatedScreen, useAuthGateDecision } from "./auth-gate";
import { loadBootPayload } from "./boot-payload";
import type { BootPayload } from "./boot-payload";
import { RootErrorBoundary, RouteErrorBoundary } from "./app-error-boundary";
import { SpaRoutes } from "./spa-routes";
import { installVitePreloadRecovery } from "./vite-preload-recovery";
import { installBfcacheRestoreReload } from "./bfcache-restore-reload";
import { markRenderingEngine } from "@/lib/browser/rendering-engine";
import { applyTitlePrefix } from "@/lib/browser/document-title";
import { registerServiceWorker } from "@/lib/pwa/register-sw";
import { useServiceWorkerNavigation } from "@/lib/pwa/sw-messages";

installVitePreloadRecovery();
installBfcacheRestoreReload();
registerServiceWorker();
markRenderingEngine(document.documentElement);
setBackendReloadDiagnosticReporter((source) => {
  scheduleFrontendErrorReport({ source: "backend-reload", title: source });
});

const AUTH_ROUTE_PATHS = new Set(["/login", "/setup", "/invite"]);

/** Registers the 401 handler once: clear the auth slice and bounce to
 * /login, guarding against redirect loops when already on an auth page. */
function useUnauthorizedRedirect() {
  const store = useAppStoreApi();
  useEffect(() => {
    setOnUnauthorized(() => {
      store.getState().clearAuthenticated();
      if (!AUTH_ROUTE_PATHS.has(window.location.pathname)) {
        window.location.assign("/login");
      }
    });
    return () => setOnUnauthorized(null);
  }, [store]);
}

function AppBody({ payload }: { payload: BootPayload }) {
  useUnauthorizedRedirect();
  useServiceWorkerNavigation();
  const decision = useAuthGateDecision();
  if (decision !== "app") {
    return <AuthGatedScreen decision={decision} />;
  }
  return (
    <SystemInfoQueryProvider bootId={payload.runtime?.bootId}>
      <ExecutorAvailabilityProvider>
        <PluginBootBridge plugins={payload.plugins} sidebarGroupings={payload.sidebarGroupings} />
        <ShortcutTargetProvider>
          <AppShell>
            <RouteErrorBoundary>
              <SpaRoutes routeData={payload.routeData} />
            </RouteErrorBoundary>
          </AppShell>
        </ShortcutTargetProvider>
      </ExecutorAvailabilityProvider>
    </SystemInfoQueryProvider>
  );
}

function App({ payload }: { payload: BootPayload }) {
  return (
    <StateProvider initialState={payload.initialState ?? {}}>
      <AppBody payload={payload} />
    </StateProvider>
  );
}

const root = document.getElementById("root");

if (!root) {
  throw new Error("Missing #root element");
}

const buildEnv =
  (
    import.meta as ImportMeta & {
      env?: { DEV?: boolean; VITE_KANDEV_BROWSER_DEMO?: string };
    }
  ).env ?? {};
const demoReady = shouldInstallBrowserDemo({
  env: buildEnv,
  pathname: window.location.pathname,
  getStorage: () => window.sessionStorage,
})
  ? import("@/lib/browser-demo/install").then(({ installBrowserDemo }) => installBrowserDemo())
  : Promise.resolve();

void demoReady
  .then(() => loadBootPayload())
  .then(async (payload) => {
    // The Go shell already rewrote <title>; this is the /api/v1/app-state boot
    // path, which never renders through it.
    applyTitlePrefix(payload.runtime?.titlePrefix, document);

    // Only `en` ships in the entry chunk, so a non-English boot has to fetch its
    // catalogs. Awaited HERE, in the promise the mount already waited on, rather
    // than after mounting: with `returnNull: false` a missing key renders as the
    // key itself, so rendering first would paint a frame of raw `common:save`
    // strings. Resolves immediately for `en` — the common case is unchanged.
    await Promise.all([
      preloadLocale(resolveInitialLocale(payload)),
      payload.routeData?.taskDetail && getCurrentResponsiveBreakpoint().usesDesktopWorkbench
        ? // Optional: on failure the lazy component still loads inside the route boundary.
          prepareDesktopTaskLayout().catch(() => undefined)
        : undefined,
    ]);

    createRoot(root).render(
      <StrictMode>
        <RootErrorBoundary>
          <App payload={payload} />
        </RootErrorBoundary>
      </StrictMode>,
    );
  })
  .catch((error: unknown) => {
    console.error("Application boot failed", error);
    createRoot(root).render(<p role="alert">{i18n.t("common:failedToLoadRoute")}</p>);
  });
