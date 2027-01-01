import { linkToOfficeHome, linkToTask, linkToTasks, linkToThreads } from "@/lib/links";
import { findMostRecentTaskForWorkspace, type RecentTaskEntry } from "@/lib/recent-tasks";
import { isOfficeWorkspace, type ModeWorkspace } from "@/lib/state/slices/workspace/selectors";
import {
  resolveHomeTaskListingRedirect,
  type TaskListingView,
} from "@/lib/task-listing/view-preference";
import type { AppState } from "@/lib/state/store";
import type { StartupPage } from "@/lib/types/http-user-settings";
import { isKanbanOff, WORKSPACE_APPS } from "./workspace-apps";

const [kanban] = WORKSPACE_APPS;

type HomeHrefInput = {
  kanbanOff?: boolean;
  workspaceId?: string | null;
  inOffice?: boolean;
  startupPage?: StartupPage;
  intent?: "home" | "overview" | "palette" | "entry" | "workspace-picker";
  returnHref?: string | null;
  skipWorkspaceStart?: boolean;
};

function fixedThreadsHref(startupPage: StartupPage, workspaceId?: string): string | null {
  return startupPage === "threads" && workspaceId ? linkToThreads(workspaceId) : null;
}

export function resolveHomeHref(input: HomeHrefInput = {}): string {
  if (input.returnHref != null) return input.returnHref;
  if (input.kanbanOff && input.workspaceId) {
    const search = new URLSearchParams({ workspaceId: input.workspaceId });
    if (input.skipWorkspaceStart) search.set("workspaceStart", "home");
    return `/?${search.toString()}`;
  }
  return resolveLegacyHomeHref(input);
}

function resolveLegacyHomeHref({
  workspaceId: scopedWorkspaceId,
  inOffice = false,
  startupPage = "task_overview",
  intent = "home",
}: HomeHrefInput): string {
  const workspaceId = scopedWorkspaceId ?? undefined;
  if (intent === "entry") return kanban.start.path;
  if (intent === "overview") return kanban.start.href(workspaceId);
  // The palette opens an unscoped overview unless the fixed Threads choice applies.
  if (intent === "palette" && startupPage !== "threads") return kanban.start.href();
  if (!kanban.isEligible({ inOffice })) {
    // The workspace picker uses the literal Office workspace identifier in its URL.
    if (intent === "workspace-picker") return `/office?workspaceId=${workspaceId}`;
    return linkToOfficeHome({ workspaceId });
  }
  return fixedThreadsHref(startupPage, workspaceId) ?? kanban.start.href(workspaceId);
}

export function workspaceOverviewReturnHref(
  state: Pick<AppState, "workspaces" | "features"> | undefined,
  workspaceId?: string | null,
): string {
  const targetId = workspaceId ?? state?.workspaces?.activeId;
  const target = state?.workspaces?.items?.find((workspace) => workspace.id === targetId);
  const kanbanOff = isKanbanOff(target, state?.features?.office ?? false);
  return resolveHomeHref({
    intent: "overview",
    workspaceId: kanbanOff ? targetId : workspaceId,
    kanbanOff,
  });
}

export function workspaceHomeHref(
  workspace: ModeWorkspace | undefined,
  startupPage?: StartupPage,
  returnHref?: string | null,
  officeEnabled = true,
  startPageId?: string,
): string {
  if (returnHref != null) return returnHref;
  if (workspace?.id && startPageId) return chatCardPageStartHref(startPageId);
  return resolveHomeHref({
    workspaceId: workspace?.id,
    kanbanOff: isKanbanOff(workspace, officeEnabled),
    inOffice: isOfficeWorkspace(workspace),
    startupPage,
    returnHref,
  });
}

export function chatCardPageStartHref(id: string): string {
  return `/pages/${encodeURIComponent(id)}?workspaceStart=1`;
}

export function workspaceStartPageHref(
  startPageId: string | undefined,
  pathname: string,
  query: URLSearchParams,
): string | null {
  const hasRouteHint =
    query.has("taskId") ||
    query.has("sessionId") ||
    query.has("workflowId") ||
    query.get("home") === "overview";
  if (!startPageId || pathname !== "/" || query.get("workspaceStart") === "home" || hasRouteHint) {
    return null;
  }
  return chatCardPageStartHref(startPageId);
}

export function workspaceHomeFallbackHref(
  workspace: ModeWorkspace | undefined,
  startupPage?: StartupPage,
  officeEnabled = true,
): string {
  return resolveHomeHref({
    workspaceId: workspace?.id,
    kanbanOff: isKanbanOff(workspace, officeEnabled),
    inOffice: isOfficeWorkspace(workspace),
    startupPage,
    skipWorkspaceStart: true,
  });
}

export function resolveWorkspacePickerHome({
  workspace,
  alreadySelected,
  officeEnabled,
  startupPage,
  startPageId,
}: {
  workspace: ModeWorkspace;
  alreadySelected: boolean;
  officeEnabled: boolean;
  startupPage?: StartupPage;
  startPageId?: string;
}): { select: boolean; href: string | null } {
  const inOffice = isOfficeWorkspace(workspace);
  const kanbanOff = isKanbanOff(workspace, officeEnabled);
  if (alreadySelected && (!officeEnabled || inOffice)) return { select: false, href: null };
  let href: string | null;
  if (inOffice && !officeEnabled && !kanbanOff) href = null;
  else if (startPageId) href = chatCardPageStartHref(startPageId);
  else {
    href = resolveHomeHref({
      workspaceId: workspace.id,
      kanbanOff,
      inOffice,
      startupPage,
      intent: "workspace-picker",
    });
  }
  return {
    select: true,
    href,
  };
}

export function resolveKanbanHomeRedirect(
  workspace: ModeWorkspace | undefined,
  officeEnabled: boolean,
): string | null {
  const inOffice = officeEnabled && isOfficeWorkspace(workspace);
  return inOffice ? resolveHomeHref({ workspaceId: workspace?.id, inOffice }) : null;
}

export function resolveOfficeDeletionHomeHref(workspace: ModeWorkspace | null): string {
  return workspace ? workspaceHomeHref(workspace) : "/office/setup?mode=new";
}

export type HomeRouteScope = {
  workspaceId?: string;
  workflowId?: string;
  taskId?: string;
  sessionId?: string;
};

export function resolveHomeRoute(scope: HomeRouteScope) {
  return { kind: kanban.start.kind, ...scope };
}

type StartupTaskInput = {
  startupPage: StartupPage;
  workspaceId?: string;
  recentTasks: RecentTaskEntry[];
  hasExplicitDestination: boolean;
};

function canResumeStartupTask(startupPage: StartupPage, hasExplicitDestination: boolean) {
  return startupPage === "last_task" && !hasExplicitDestination;
}

export function resolveStartupTaskId({
  startupPage,
  workspaceId,
  recentTasks,
  hasExplicitDestination,
}: StartupTaskInput): string | null {
  if (!canResumeStartupTask(startupPage, hasExplicitDestination)) return null;
  return findMostRecentTaskForWorkspace(recentTasks, workspaceId)?.taskId ?? null;
}

type StartupListingInput = {
  startupPage: StartupPage;
  preferredView: TaskListingView;
  workspaceId?: string;
  intent: "startup" | "overview" | "route-hint";
};

export function resolveHomeStartupListing({
  startupPage,
  preferredView,
  workspaceId,
  intent,
}: StartupListingInput): string | null {
  if (intent === "route-hint") return null;
  if (intent === "startup" && startupPage === "threads") {
    return fixedThreadsHref(startupPage, workspaceId);
  }
  const routedView = resolveHomeTaskListingRedirect(preferredView, undefined, undefined);
  if (routedView === "threads") return linkToThreads(workspaceId);
  return routedView === "list" ? linkToTasks(workspaceId) : null;
}

export function resolveHomeStartup({
  recentTasks,
  ...listing
}: StartupListingInput & {
  recentTasks: RecentTaskEntry[] | null;
}): { href: string | null; openingLastTask: boolean } {
  const { startupPage, workspaceId, intent } = listing;
  const hasExplicitDestination = intent !== "startup";
  if (recentTasks === null && canResumeStartupTask(startupPage, hasExplicitDestination)) {
    return { href: null, openingLastTask: true };
  }
  const taskId = resolveStartupTaskId({
    workspaceId,
    startupPage,
    recentTasks: recentTasks ?? [],
    hasExplicitDestination,
  });
  return taskId
    ? { href: linkToTask(taskId), openingLastTask: true }
    : { href: resolveHomeStartupListing(listing), openingLastTask: false };
}
