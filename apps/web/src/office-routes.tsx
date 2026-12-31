import { useEffect, useState } from "react";
import ProjectDetailPage from "@/app/office/projects/[id]/page";
import { AgentChatRoute } from "@/app/office/agents/[id]/chat/agent-chat";
import AgentDetailLayout from "@/app/office/agents/[id]/layout";
import AgentChannelsPage from "@/app/office/agents/[id]/channels/page";
import AgentConfigurationPage from "@/app/office/agents/[id]/configuration/page";
import AgentInstructionsPage from "@/app/office/agents/[id]/instructions/page";
import AgentMemoryPage from "@/app/office/agents/[id]/memory/page";
import AgentPermissionsPage from "@/app/office/agents/[id]/permissions/page";
import AgentSkillsPage from "@/app/office/agents/[id]/skills/page";
import { AgentsPageClient } from "@/app/office/agents/agents-page-client";
import { OfficeShell } from "@/app/office/components/office-shell";
import { InboxPageClient } from "@/app/office/inbox/inbox-page-client";
import { OfficePageClient } from "@/app/office/page-client";
import { ProjectsPageClient } from "@/app/office/projects/projects-page-client";
import { SetupWizard } from "@/app/office/setup/setup-wizard";
import {
  isTaskIdentifierParam,
  TaskIdentifierRedirect,
} from "@/app/office/tasks/[id]/task-identifier-redirect";
import { loadSetupRouteData } from "@/app/office/setup/setup-route-data";
import type { SetupWizardRouteProps } from "@/app/office/setup/setup-route-data";
import ProviderRoutingPage from "@/app/office/workspace/routing/page";
import { RoutinesPageClient } from "@/app/office/routines/routines-page-client";
import SettingsPage from "@/app/office/workspace/settings/page";
import ExportPage from "@/app/office/workspace/settings/export/page";
import SyncPage from "@/app/office/workspace/settings/sync/page";
import OrgPage from "@/app/office/workspace/org/page";
import IssueDetailPage from "@/app/office/tasks/[id]/page";
import { TasksPageClient as OfficeTasksPageClient } from "@/app/office/tasks/tasks-page-client";
import { ActivityPageClient } from "@/app/office/workspace/activity/activity-page-client";
import { CostsPageClient } from "@/app/office/workspace/costs/costs-page-client";
import { SkillsPageClient } from "@/app/office/workspace/skills/skills-page-client";
import { fetchUserSettings, listWorkspaces } from "@/lib/api";
import { getOnboardingState } from "@/lib/api/domains/office-api";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useRouter, useSearchParams } from "@/lib/routing/client-router";
import {
  LEGACY_OFFICE_ACTIVE_WORKSPACE_COOKIE,
  mapWorkspaceItem,
  promoteLegacyWorkspaceSelection,
  readActiveWorkspaceCookie,
  readScopedCookie,
  resolveOfficeWorkspaceId,
  type OfficeWorkspaceItem,
} from "@/lib/routing/route-bootstrap";
import type { WorkspaceState } from "@/lib/state/slices/workspace/types";
import { mapUserSettingsResponse } from "@/lib/ssr/user-settings";
import {
  AgentDashboardRoute,
  AgentRunDetailRoute,
  AgentRunsRoute,
} from "./office-agent-client-routes";
import { RoutineDetailRoute } from "./office-routine-client-routes";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { Trans, useTranslation } from "react-i18next";
import { SettingsSaveProvider } from "@/components/settings/settings-save-provider";
import { useOfficeOffGate } from "./office-off-gate";

type RouteRenderer = () => React.ReactNode;

const OFFICE_ROUTES: Record<string, RouteRenderer> = {
  "/office": () => <OfficePageClient initialDashboard={null} />,
  "/office/inbox": () => <InboxPageClient initialItems={[]} initialCount={0} />,
  "/office/tasks": () => <OfficeTasksPageClient initialIssues={[]} />,
  "/office/projects": () => <ProjectsPageClient initialProjects={[]} />,
  "/office/routines": () => <RoutinesPageClient initialRoutines={[]} />,
  "/office/agents": () => <AgentsPageClient initialAgents={[]} />,
  "/office/workspace/activity": () => <ActivityPageClient initialActivity={[]} />,
  "/office/workspace/costs": () => <CostsPageClient initialCostSummary={null} />,
  "/office/workspace/skills": () => <SkillsPageClient initialSkills={[]} />,
  "/office/workspace/routing": () => (
    <SettingsSaveProvider placement="content">
      <ProviderRoutingPage />
    </SettingsSaveProvider>
  ),
  "/office/workspace/settings": () => (
    <SettingsSaveProvider placement="content">
      <SettingsPage />
    </SettingsSaveProvider>
  ),
  "/office/workspace/settings/export": () => <ExportPage />,
  "/office/workspace/settings/sync": () => <SyncPage />,
  "/office/workspace/org": () => <OrgPage />,
};

export function OfficeRoutes({ pathname }: { pathname: string }) {
  const router = useRouter();
  const officeEnabled = useAppStore((state) => state.features.office);
  const workspaces = useAppStore((state) => state.workspaces);
  const normalizedPathname = normalizeOfficePath(pathname);
  const routeWorkspaceId = useSearchParams().get("workspaceId");
  const bootstrap = useOfficeRouteBootstrap(officeEnabled, routeWorkspaceId);
  const offGate = useOfficeOffGate({
    pathname: normalizedPathname,
    officeEnabled,
    bootstrapComplete: bootstrap.complete,
    routeWorkspaceId,
  });
  const setupRedirectHref = resolveOfficeHomeSetupRedirect(
    normalizedPathname,
    bootstrap.complete,
    bootstrap.onboardingComplete,
    workspaces.items,
  );

  useEffect(() => {
    if (!officeEnabled || !setupRedirectHref || offGate.status !== "pass") return;
    router.replace(setupRedirectHref);
  }, [officeEnabled, router, setupRedirectHref, offGate.status]);

  if (!officeEnabled) {
    return <OfficeUnavailable />;
  }

  if (normalizedPathname === "/office/setup") {
    return <OfficeSetupRoute />;
  }

  if (offGate.status === "identifier") {
    return <TaskIdentifierRedirect identifier={offGate.identifier} destination="task" />;
  }

  if (
    offGate.status === "redirect" ||
    offGate.status === "hold" ||
    setupRedirectHref ||
    shouldHoldTaskIdentifierRouteForBootstrap(normalizedPathname, bootstrap.complete) ||
    shouldHoldOfficeHomeForBootstrap(normalizedPathname, bootstrap.complete, workspaces)
  ) {
    return <OfficeRouteLoading />;
  }

  return (
    <TooltipProvider>
      <div className="relative flex h-full min-h-0 flex-col">
        <OfficeShell routePath={normalizedPathname}>
          {renderOfficeRoute(normalizedPathname)}
        </OfficeShell>
      </div>
    </TooltipProvider>
  );
}

export function officeRouteKey(pathname: string): string {
  return normalizeOfficePath(pathname);
}

export function resolveOfficeHomeSetupRedirect(
  pathname: string,
  bootstrapComplete: boolean,
  onboardingComplete: boolean | null,
  workspaceItems: WorkspaceState["items"],
): "/office/setup" | "/office/setup?mode=new" | null {
  if (pathname !== "/office" || !bootstrapComplete) return null;
  if (onboardingComplete === false) return "/office/setup";
  return hasOfficeWorkspace(workspaceItems) ? null : "/office/setup?mode=new";
}

// The Next.js App Router page/layout convention passes route params as a
// Promise so async server components can `await` them. In this SPA we render
// those same components with `Promise.resolve({ id })`, but every render of
// `OfficeRoutes` would otherwise mint a fresh Promise identity. That makes
// `use(params)` in the consumer re-suspend forever, keeping the enclosing
// `<Suspense>` in fallback and hiding the office tree (`display: none`).
// Caching the resolved promise per id keeps identity stable across renders.
// Bound the cache so long-lived sessions in large workspaces (thousands of
// tasks/agents/projects) don't retain entries for every id ever visited. A
// simple FIFO eviction is enough — identity only needs to be stable across the
// renders that happen while a given route is mounted, and the current route's
// id is always re-inserted on render (which no-ops if it's already present).
const MAX_ID_PARAMS_PROMISE_CACHE = 500;
const idParamsPromiseCache = new Map<string, Promise<{ id: string }>>();
export function idParamsPromise(id: string): Promise<{ id: string }> {
  let promise = idParamsPromiseCache.get(id);
  if (!promise) {
    promise = Promise.resolve({ id });
    if (idParamsPromiseCache.size >= MAX_ID_PARAMS_PROMISE_CACHE) {
      const oldestKey = idParamsPromiseCache.keys().next().value;
      if (oldestKey !== undefined) idParamsPromiseCache.delete(oldestKey);
    }
    idParamsPromiseCache.set(id, promise);
  }
  return promise;
}

/** Test-only: reset the module-level cache so each test starts clean. */
export function __resetIdParamsPromiseCacheForTests(): void {
  idParamsPromiseCache.clear();
}

function renderOfficeRoute(pathname: string) {
  const agentRoute = matchAgentRoute(pathname);
  if (agentRoute) {
    return renderAgentRoute(agentRoute);
  }

  const projectId = matchSingle(pathname, /^\/office\/projects\/([^/]+)$/);
  if (projectId) {
    return <ProjectDetailPage params={idParamsPromise(projectId)} />;
  }

  const routineId = matchSingle(pathname, /^\/office\/routines\/([^/]+)$/);
  if (routineId) {
    return <RoutineDetailRoute routineId={routineId} />;
  }

  const taskId = matchSingle(pathname, /^\/office\/tasks\/([^/]+)$/);
  if (taskId) {
    return <IssueDetailPage params={idParamsPromise(taskId)} />;
  }

  return OFFICE_ROUTES[pathname]?.() ?? <OfficeRouteFallback pathname={pathname} />;
}

type OfficeBootstrapState = {
  complete: boolean;
  onboardingComplete: boolean | null;
};

export function useOfficeRouteBootstrap(
  officeEnabled: boolean,
  routeWorkspaceId: string | null,
): OfficeBootstrapState {
  const store = useAppStoreApi();
  const [bootstrap, setBootstrap] = useState<OfficeBootstrapState>({
    complete: false,
    onboardingComplete: null,
  });

  useEffect(() => {
    if (!officeEnabled) {
      setBootstrap({ complete: false, onboardingComplete: null });
      return;
    }
    let cancelled = false;
    setBootstrap({ complete: false, onboardingComplete: null });

    async function loadBootstrapState() {
      const [onboardingResponse, workspacesResponse, userSettingsResponse] = await Promise.all([
        getOnboardingState({ cache: "no-store" }).catch(() => ({ completed: true })),
        listWorkspaces({ cache: "no-store" }).catch(() => ({ workspaces: [] })),
        fetchUserSettings({ cache: "no-store" }).catch(() => null),
      ]);
      if (cancelled) return;

      const onboardingComplete = onboardingResponse.completed;
      if (!onboardingComplete) {
        setBootstrap({ complete: true, onboardingComplete: false });
        return;
      }

      const workspaceItems = workspacesResponse.workspaces.map(mapWorkspaceItem);
      promoteLegacyWorkspaceSelection(workspaceItems);
      const officeWorkspaceItems = workspaceItems.filter(
        (workspace) => workspace.office_workflow_id,
      );
      // Same one-time promotion as the generic boot, for the office family:
      // a validated legacy office selection is copied into its scoped name so
      // a ported instance stops falling back to the shared jar on every boot
      // (legacy name stays untouched — default-port instances' live cookie).
      promoteLegacyWorkspaceSelection(officeWorkspaceItems, LEGACY_OFFICE_ACTIVE_WORKSPACE_COOKIE);
      const activeWorkspaceId = resolveOfficeBootstrapWorkspaceId(
        officeWorkspaceItems,
        routeWorkspaceId,
        userSettingsResponse?.settings?.workspace_id ?? null,
      );

      const workspaceBeforeHydration = store.getState().workspaces.activeId;
      store.getState().hydrate({
        workspaces: { items: workspaceItems, activeId: workspaceBeforeHydration },
        userSettings: {
          ...mapUserSettingsResponse(userSettingsResponse),
          workspaceId: activeWorkspaceId,
        },
      });
      // Routing the actual switch through `setActiveWorkspace` (rather than
      // letting `hydrate` overwrite `activeId` directly) keeps
      // `activeIdRevision` accurate for consumers that key staleness off it,
      // such as the Failed-inbox cache.
      if (activeWorkspaceId !== workspaceBeforeHydration) {
        store.getState().setActiveWorkspace(activeWorkspaceId);
      }
      // Data loading is not this bootstrap's job: agents, projects, inbox and
      // meta follow the active workspace via `useOfficeWorkspaceData`, mounted
      // in the always-present `AppSidebar`. Setting the active workspace above
      // is what triggers that load.
      setBootstrap({ complete: true, onboardingComplete });
    }

    void loadBootstrapState().catch(() => {
      if (!cancelled) setBootstrap({ complete: true, onboardingComplete: true });
    });
    return () => {
      cancelled = true;
    };
  }, [officeEnabled, routeWorkspaceId, store]);

  return bootstrap;
}

/**
 * Resolves the office active workspace for the client bootstrap effect from
 * the live cookie jar: general family (scoped, then legacy) and office family
 * (scoped, then legacy), with the route override and settings as the other
 * candidates. Kept as one exported function so the effect's cookie reads are
 * unit-testable without rendering the hook.
 */
export function resolveOfficeBootstrapWorkspaceId(
  officeWorkspaceItems: OfficeWorkspaceItem[],
  routeWorkspaceId: string | null,
  settingsWorkspaceId: string | null,
): string | null {
  return resolveOfficeWorkspaceId(officeWorkspaceItems, {
    routeWorkspaceId,
    generalWorkspaceId: readActiveWorkspaceCookie(),
    officeWorkspaceId: readScopedCookie(LEGACY_OFFICE_ACTIVE_WORKSPACE_COOKIE),
    settingsWorkspaceId,
  });
}

type AgentRouteMatch = {
  id: string;
  tab: string;
  runId?: string;
  bare?: boolean;
};

function renderAgentRoute(route: AgentRouteMatch) {
  if (route.tab === "chat") return <AgentChatRoute agentId={route.id} />;
  const params = idParamsPromise(route.id);
  if (route.bare) {
    return (
      <AgentDetailLayout params={params}>
        <AgentBareRouteRedirect agentId={route.id} />
      </AgentDetailLayout>
    );
  }

  return (
    <AgentDetailLayout params={params}>{renderAgentRouteBody(route, params)}</AgentDetailLayout>
  );
}

function AgentBareRouteRedirect({ agentId }: { agentId: string }) {
  const router = useRouter();

  useEffect(() => {
    router.replace(`/office/agents/${encodeURIComponent(agentId)}/dashboard`);
  }, [agentId, router]);

  return <AgentDashboardRoute agentId={agentId} />;
}

function renderAgentRouteBody(route: AgentRouteMatch, params: Promise<{ id: string }>) {
  switch (route.tab) {
    case "dashboard":
      return <AgentDashboardRoute agentId={route.id} />;
    case "instructions":
      return <AgentInstructionsPage params={params} />;
    case "skills":
      return <AgentSkillsPage params={params} />;
    case "configuration":
      return <AgentConfigurationPage params={params} />;
    case "permissions":
      return <AgentPermissionsPage params={params} />;
    case "runs":
      if (route.runId) {
        return <AgentRunDetailRoute agentId={route.id} runId={route.runId} />;
      }
      return <AgentRunsRoute agentId={route.id} />;
    case "memory":
      return <AgentMemoryPage params={params} />;
    case "channels":
      return <AgentChannelsPage params={params} />;
    default:
      return <AgentDashboardRoute agentId={route.id} />;
  }
}

function matchAgentRoute(pathname: string): AgentRouteMatch | null {
  const match = pathname.match(/^\/office\/agents\/([^/]+)(?:\/([^/]+))?(?:\/([^/]+))?$/);
  if (!match?.[1]) return null;
  const id = decodeURIComponent(match[1]);
  const bare = !match[2];
  const tab = bare ? "dashboard" : decodeURIComponent(match[2]);
  const runId = tab === "runs" && match[3] ? decodeURIComponent(match[3]) : undefined;
  return { id, tab, runId, bare };
}

function OfficeUnavailable() {
  const { t } = useTranslation();
  return (
    <div className="flex h-full items-center justify-center p-6 text-sm text-muted-foreground">
      {t("common:officeIsNotEnabledForThis")}
    </div>
  );
}

function OfficeRouteLoading() {
  const { t } = useTranslation();
  return (
    <div className="flex h-full items-center justify-center">
      <span className="text-sm text-muted-foreground">{t("common:loadingEllipsis")}</span>
    </div>
  );
}

function shouldHoldOfficeHomeForBootstrap(
  pathname: string,
  bootstrapComplete: boolean,
  workspaces: WorkspaceState,
): boolean {
  return (
    pathname === "/office" &&
    !bootstrapComplete &&
    (!hasOfficeWorkspace(workspaces.items) || !workspaces.activeId)
  );
}

export function shouldHoldTaskIdentifierRouteForBootstrap(
  pathname: string,
  bootstrapComplete: boolean,
): boolean {
  const taskId = matchSingle(pathname, /^\/office\/tasks\/([^/]+)$/);
  return !bootstrapComplete && taskId !== null && isTaskIdentifierParam(taskId);
}

function hasOfficeWorkspace(workspaceItems: WorkspaceState["items"]): boolean {
  return workspaceItems.some((workspace) => Boolean(workspace.office_workflow_id));
}

type OfficeSetupState =
  | { status: "loading" }
  | { status: "ready"; props: SetupWizardRouteProps }
  | { status: "error"; message: string };

function OfficeSetupRoute() {
  const { t } = useTranslation();
  const router = useRouter();
  const searchParams = useSearchParams();
  const mode = searchParams.get("mode") ?? undefined;
  const [state, setState] = useState<OfficeSetupState>({ status: "loading" });

  useEffect(() => {
    let cancelled = false;

    async function load() {
      setState({ status: "loading" });
      try {
        const data = await loadSetupRouteData(mode);
        if (cancelled) return;
        if (data.kind === "redirect") {
          router.replace(data.href);
          return;
        }
        setState({ status: "ready", props: data.props });
      } catch (error) {
        if (cancelled) return;
        setState({
          status: "error",
          message: error instanceof Error ? error.message : t("common:failedToLoadSetup"),
        });
      }
    }

    void load();
    return () => {
      cancelled = true;
    };
  }, [mode, router]);

  if (state.status === "ready") {
    return <SetupWizard {...state.props} />;
  }

  if (state.status === "error") {
    return (
      <div className="flex h-full items-center justify-center p-6 text-sm text-destructive">
        {state.message}
      </div>
    );
  }

  return <OfficeRouteLoading />;
}

function OfficeRouteFallback({ pathname }: { pathname: string }) {
  return (
    <div className="p-6 text-sm text-muted-foreground">
      <Trans i18nKey="common:officeRouteNotPortedYet" values={{ pathname }}>
        This Office route is handled by the SPA shell, but its dedicated client page is still being
        ported: <span className="font-mono">{pathname}</span>
      </Trans>
    </div>
  );
}

function matchSingle(pathname: string, pattern: RegExp): string | null {
  const match = pathname.match(pattern);
  return match?.[1] ? decodeURIComponent(match[1]) : null;
}

function normalizeOfficePath(pathname: string): string {
  if (!pathname || pathname === "/office/") return "/office";
  return pathname.length > 1 && pathname.endsWith("/") ? pathname.slice(0, -1) : pathname;
}
