import type { KanbanState } from "@/lib/state/slices/kanban/types";

type KanbanTask = KanbanState["tasks"][number];

function hasNewerLiveAutoStartFailed(
  existing: KanbanTask,
  fetchStart: KanbanTask | undefined,
): boolean {
  if (!fetchStart) return true;
  return existing.autoStartFailed !== fetchStart.autoStartFailed;
}

function hasNewerLiveInterrupted(
  existing: KanbanTask,
  fetchStart: KanbanTask | undefined,
): boolean {
  if (!fetchStart) return true;
  if (
    existing.interruptedGeneration !== undefined ||
    fetchStart.interruptedGeneration !== undefined
  ) {
    return existing.interruptedGeneration !== fetchStart.interruptedGeneration;
  }
  return (
    existing.interrupted !== fetchStart.interrupted ||
    existing.interruptionStamp !== fetchStart.interruptionStamp
  );
}

function hasNewerLiveWorkspaceOrphaned(
  existing: KanbanTask,
  fetchStart: KanbanTask | undefined,
): boolean {
  if (!fetchStart) return true;
  return existing.workspaceOrphaned !== fetchStart.workspaceOrphaned;
}

/** Keeps live warning markers when a snapshot fetch overlaps a newer event. */
export function preserveLiveMarkerFields(
  merged: KanbanTask,
  existing: KanbanTask,
  fetchStart: KanbanTask | undefined,
): void {
  const interruptionChanged = hasNewerLiveInterrupted(existing, fetchStart);
  if (merged.interrupted === undefined || interruptionChanged) {
    merged.interrupted = existing.interrupted;
  }
  if (merged.interruptionStamp === undefined || interruptionChanged) {
    merged.interruptionStamp = existing.interruptionStamp;
  }
  if (existing.interruptedGeneration !== undefined) {
    merged.interruptedGeneration = existing.interruptedGeneration;
  }
  if (merged.autoStartFailed === undefined || hasNewerLiveAutoStartFailed(existing, fetchStart)) {
    merged.autoStartFailed = existing.autoStartFailed;
  }
  if (
    merged.workspaceOrphaned === undefined ||
    hasNewerLiveWorkspaceOrphaned(existing, fetchStart)
  ) {
    merged.workspaceOrphaned = existing.workspaceOrphaned;
  }
}
