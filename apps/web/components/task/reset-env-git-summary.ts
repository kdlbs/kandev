import type { GitStatusEntry } from "@/lib/state/slices/session-runtime/types";

/**
 * What a reset would discard or could push; `null` while git status is unknown.
 * Counts the working-tree files the Changes panel lists; live entries may omit
 * the per-category path lists.
 */
export type ResetGitSummary = {
  uncommittedFiles: number | null;
  hasCommitsToPush: boolean | null;
};

function filesKnown(status: GitStatusEntry): boolean {
  return (status.status_state ?? "ready") === "ready" && status.files_complete !== false;
}

function detailsKnown(status: GitStatusEntry): boolean {
  return (
    (status.status_state ?? "ready") === "ready" &&
    status.detail_state !== "pending" &&
    status.detail_state !== "unavailable"
  );
}

/** Commits the upstream lacks, or every branch commit when the branch was never pushed. */
function commitsToPush(status: GitStatusEntry): number {
  return status.remote_branch ? (status.remote_ahead ?? 0) : (status.ahead ?? 0);
}

export function resetGitSummary(statuses: GitStatusEntry[]): ResetGitSummary {
  if (statuses.length === 0) return { uncommittedFiles: null, hasCommitsToPush: null };
  return {
    uncommittedFiles: statuses.every(filesKnown)
      ? statuses.reduce((count, status) => count + Object.keys(status.files ?? {}).length, 0)
      : null,
    hasCommitsToPush: statuses.every(detailsKnown)
      ? statuses.some((status) => commitsToPush(status) > 0)
      : null,
  };
}
