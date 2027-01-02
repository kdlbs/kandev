import type { StartupPage } from "./types/http-user-settings";
import type { TaskListingView } from "./task-listing/view-preference";
import { resolveHomeStartupListing } from "./navigation/workspace-home";

export { resolveStartupTaskId } from "./navigation/workspace-home";

export function readStartupHomeIntent(
  searchParams: URLSearchParams,
  initialTaskId?: string,
  initialSessionId?: string,
): "startup" | "overview" | "route-hint" {
  if (
    initialTaskId ||
    initialSessionId ||
    searchParams.get("taskId") ||
    searchParams.get("sessionId") ||
    searchParams.get("workflowId")
  ) {
    return "route-hint";
  }
  return searchParams.get("home") === "overview" ? "overview" : "startup";
}

export function isExplicitHomeDestination(
  searchParams: URLSearchParams,
  initialTaskId?: string,
  initialSessionId?: string,
): boolean {
  return readStartupHomeIntent(searchParams, initialTaskId, initialSessionId) !== "startup";
}

export function resolveStartupListingRedirect({
  startupPage,
  preferredView,
  workspaceId,
  searchParams,
  initialTaskId,
  initialSessionId,
}: {
  startupPage: StartupPage;
  preferredView: TaskListingView;
  workspaceId?: string;
  searchParams: URLSearchParams;
  initialTaskId?: string;
  initialSessionId?: string;
}): string | null {
  return resolveHomeStartupListing({
    startupPage,
    preferredView,
    workspaceId,
    intent: readStartupHomeIntent(searchParams, initialTaskId, initialSessionId),
  });
}
