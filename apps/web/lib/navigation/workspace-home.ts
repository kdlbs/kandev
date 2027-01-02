import { linkToOfficeHome, linkToTask, linkToTasks, linkToThreads } from "@/lib/links";
import { findMostRecentTaskForWorkspace, type RecentTaskEntry } from "@/lib/recent-tasks";
import { isOfficeWorkspace, type ModeWorkspace } from "@/lib/state/slices/workspace/selectors";
import {
  resolveHomeTaskListingRedirect,
  type TaskListingView,
} from "@/lib/task-listing/view-preference";
import type { StartupPage } from "@/lib/types/http-user-settings";
import { WORKSPACE_APPS } from "./workspace-apps";

const [kanban] = WORKSPACE_APPS;

type HomeHrefInput = {
  workspaceId?: string | null;
  inOffice?: boolean;
  startupPage?: StartupPage;
  intent?: "home" | "overview" | "palette" | "entry" | "workspace-picker";
  returnHref?: string | null;
};

function fixedThreadsHref(startupPage: StartupPage, workspaceId?: string): string | null {
  return startupPage === "threads" && workspaceId ? linkToThreads(workspaceId) : null;
}

export function resolveHomeHref({
  workspaceId: scopedWorkspaceId,
  inOffice = false,
  startupPage = "task_overview",
  intent = "home",
  returnHref,
}: HomeHrefInput = {}): string {
  if (returnHref != null) return returnHref;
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

export function workspaceHomeHref(
  workspace: ModeWorkspace | undefined,
  startupPage?: StartupPage,
  returnHref?: string | null,
): string {
  return resolveHomeHref({
    workspaceId: workspace?.id,
    inOffice: isOfficeWorkspace(workspace),
    startupPage,
    returnHref,
  });
}

export function resolveWorkspacePickerHome({
  workspace,
  alreadySelected,
  officeEnabled,
  startupPage,
}: {
  workspace: ModeWorkspace;
  alreadySelected: boolean;
  officeEnabled: boolean;
  startupPage?: StartupPage;
}): { select: boolean; href: string | null } {
  const inOffice = isOfficeWorkspace(workspace);
  if (alreadySelected && (!officeEnabled || inOffice)) return { select: false, href: null };
  return {
    select: true,
    href:
      inOffice && !officeEnabled
        ? null
        : resolveHomeHref({
            workspaceId: workspace.id,
            inOffice,
            startupPage,
            intent: "workspace-picker",
          }),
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
