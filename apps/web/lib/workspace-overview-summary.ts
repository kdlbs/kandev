import type { WorkspaceRunningTaskCountsState } from "@/lib/state/slices/workspace/workspace-running-counts";

export type OverviewBoard = { id: string; name: string };

export type RunningTaskSummary = {
  status: "loading" | "ready" | "partial" | "unavailable";
  total: number;
  boardsWithRunning: OverviewBoard[];
  unavailableBoards: OverviewBoard[];
};

/**
 * Intersects the shell's running-task snapshot with the overview's eligible
 * Kanban boards. Missing or unavailable board rows stay unknown instead of
 * counting as zero.
 */
export function summarizeRunningTasks(
  boards: readonly OverviewBoard[],
  state: WorkspaceRunningTaskCountsState,
): RunningTaskSummary {
  if (!state.loaded) {
    return { status: "loading", total: 0, boardsWithRunning: [], unavailableBoards: [] };
  }
  let total = 0;
  const boardsWithRunning: OverviewBoard[] = [];
  const unavailableBoards: OverviewBoard[] = [];
  let readyBoards = 0;
  for (const board of boards) {
    const row = state.byWorkspaceId[board.id];
    if (row?.status !== "ready" || row.runningTasks === null) {
      unavailableBoards.push(board);
      continue;
    }
    readyBoards += 1;
    total += row.runningTasks;
    if (row.runningTasks > 0) boardsWithRunning.push(board);
  }
  let status: RunningTaskSummary["status"] = "ready";
  if (readyBoards === 0 && boards.length > 0) status = "unavailable";
  else if (unavailableBoards.length > 0) status = "partial";
  return { status, total, boardsWithRunning, unavailableBoards };
}
