"use client";

import { useWorkspaceRunningTaskCountsController } from "@/hooks/domains/workspace/use-workspace-running-task-counts";

/**
 * Mounts the shared running-task count reader at the app shell so it runs
 * regardless of route. Renders nothing; mirrors WebSocketConnector and the
 * other app-shell bridges.
 */
export function WorkspaceRunningCountsBridge() {
  useWorkspaceRunningTaskCountsController();
  return null;
}
