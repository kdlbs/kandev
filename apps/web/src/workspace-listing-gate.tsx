import { selectWorkspaceStartPageId } from "@/lib/navigation/workspace-start-page";
import { useEffect, useState, type ReactNode } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { rememberWorkspaceSelection } from "@/components/app-sidebar/app-sidebar-workspace-navigation";
import { WorkspaceHome } from "@/components/workspace-home";
import { TasksWorkspaceError } from "@/app/tasks/tasks-workspace-error";
import { usePathname, useRouter, useSearchParams } from "@/lib/routing/client-router";
import { mapWorkspaceItem, readActiveWorkspaceCookie } from "@/lib/routing/route-bootstrap";
import { readJourneyUserSettings, readJourneyWorkspaces } from "@/hooks/journey-metadata-resources";
import { fetchTaskSession } from "@/lib/api/domains/session-api";
import { isKanbanOff } from "@/lib/navigation/workspace-apps";
import { resolveHomeHref, workspaceStartPageHref } from "@/lib/navigation/workspace-home";
import { linkToTask } from "@/lib/links";
import type { WorkspaceItem } from "@/lib/state/slices/workspace/selectors";
import { RouteLoading } from "./spa-route-chrome";

type ListingKind = "kanban" | "tasks" | "threads";
type ScopeRead = {
  request: string | null;
  workspaceId: string | null;
  status: "ready" | "missing" | "error";
};

function useListingWorkspace(kind: ListingKind, requested: string | null) {
  const store = useAppStoreApi();
  const { activeId, items } = useAppStore((state) => state.workspaces);
  const retryVersion = useAppStore((state) => state.workspaceContextRead.retryVersion);
  const [result, setResult] = useState<ScopeRead | null>(null);
  const known = items.find((workspace) => workspace.id === (requested ?? activeId));

  useEffect(() => {
    if (known) return;
    const controller = new AbortController();
    const options = { signal: controller.signal };
    void Promise.all([
      readJourneyWorkspaces(store, options).catch(() => null),
      readJourneyUserSettings(store, options).catch(() => null),
    ]).then(([response, settings]) => {
      if (controller.signal.aborted) return;
      if (!response) {
        setResult({ request: requested, workspaceId: null, status: "error" });
        return;
      }
      const readable = response.workspaces.map(mapWorkspaceItem);
      if (requested && !readable.some((workspace) => workspace.id === requested)) {
        setResult({ request: requested, workspaceId: null, status: "missing" });
        return;
      }
      const candidates = [
        requested,
        kind === "kanban" ? null : activeId,
        readActiveWorkspaceCookie(),
        settings?.settings.workspace_id,
      ];
      const first =
        kind === "kanban"
          ? (readable.find((workspace) => !workspace.office_workflow_id) ?? readable[0])
          : readable[0];
      const id = candidates.find((candidate) => readable.some((item) => item.id === candidate));
      const workspaceId = id ?? first?.id ?? null;
      const state = store.getState();
      state.hydrate({ workspaces: { items: readable, activeId: state.workspaces.activeId } });
      if (state.features.workbench && requested) {
        rememberWorkspaceSelection(readable.find((item) => item.id === workspaceId));
      }
      if (state.workspaces.activeId !== workspaceId) state.setActiveWorkspace(workspaceId);
      setResult({ request: requested, workspaceId, status: "ready" });
    });
    return () => controller.abort();
  }, [activeId, kind, known, requested, retryVersion, store]);

  if (known) return { status: "ready", workspace: known } as const;
  if (result?.request !== requested) return { status: "loading" } as const;
  if (result.status !== "ready") return { status: result.status } as const;
  return {
    status: "ready",
    workspace: items.find((item) => item.id === result.workspaceId),
  } as const;
}

function DisabledListing({
  workspace,
  preservePath,
  persistSelection,
}: {
  workspace: WorkspaceItem;
  preservePath: boolean;
  persistSelection: boolean;
}) {
  const store = useAppStoreApi();
  const router = useRouter();
  const pathname = usePathname();
  const query = useSearchParams();
  const taskId = query.get("taskId");
  const sessionId = query.get("sessionId");
  const retryVersion = useAppStore((state) => state.workspaceContextRead.retryVersion);
  const startPageId = useAppStore((state) => selectWorkspaceStartPageId(state, workspace.id));
  const current = pathname + (query.size > 0 ? `?${query.toString()}` : "");
  const home = resolveHomeHref({ workspaceId: workspace.id, kanbanOff: true });
  const startPageHref = workspaceStartPageHref(startPageId, pathname, query);
  const explicitHomeRoute = query.get("home") === "overview" || query.has("workflowId");
  const keepHome =
    !taskId &&
    !sessionId &&
    (query.get("workspaceStart") === "home" ||
      explicitHomeRoute ||
      preservePath ||
      current === home);
  const [unavailable, setUnavailable] = useState<{ href: string; retryVersion: number }>();

  useEffect(() => {
    const controller = new AbortController();
    const state = store.getState();
    if (state.features.workbench && persistSelection) rememberWorkspaceSelection(workspace);
    if (state.workspaces.activeId !== workspace.id) state.setActiveWorkspace(workspace.id);
    if (taskId) router.replace(linkToTask(taskId, { sessionId: sessionId ?? undefined }));
    else if (sessionId) {
      void fetchTaskSession(sessionId, { init: { signal: controller.signal } })
        .then(({ session }) => {
          if (!controller.signal.aborted)
            router.replace(linkToTask(session.task_id, { sessionId }));
        })
        .catch(() => {
          if (!controller.signal.aborted) setUnavailable({ href: current, retryVersion });
        });
    } else if (startPageHref) router.replace(startPageHref);
    else if (!keepHome) router.replace(home);
    return () => controller.abort();
  }, [
    current,
    home,
    keepHome,
    persistSelection,
    retryVersion,
    router,
    sessionId,
    startPageHref,
    store,
    taskId,
    workspace,
  ]);

  if (unavailable?.href === current && unavailable.retryVersion === retryVersion) {
    return <TasksWorkspaceError missing={false} />;
  }
  return keepHome ? (
    <WorkspaceHome workspaceId={workspace.id} />
  ) : (
    <RouteLoading routeNameKey="sidebar:home" />
  );
}

export function WorkspaceListingGate({
  kind,
  children,
}: {
  kind: ListingKind;
  children: ReactNode;
}) {
  const query = useSearchParams();
  const pathname = usePathname();
  const requested = query.get("workspaceId") ?? (kind === "kanban" ? null : query.get("workspace"));
  const officeEnabled = useAppStore((state) => state.features.office);
  const scope = useListingWorkspace(kind, requested);
  if (scope.status === "loading") return <RouteLoading routeNameKey="sidebar:home" />;
  if (scope.status !== "ready") return <TasksWorkspaceError missing={scope.status === "missing"} />;
  if (scope.workspace && isKanbanOff(scope.workspace, officeEnabled)) {
    return (
      <DisabledListing
        workspace={scope.workspace}
        preservePath={kind === "kanban" && pathname !== "/"}
        persistSelection={requested !== null}
      />
    );
  }
  return children;
}
