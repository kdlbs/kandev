import type { AppState } from "@/lib/state/store";
import { selectInboxCount, selectInboxHasMore } from "@/lib/state/slices/inbox/selectors";
import { emptyPRAttentionWorkspace } from "@/lib/state/slices/pr-attention/pr-attention-slice";
import type { PRAttentionWorkspaceState } from "@/lib/state/slices/pr-attention/types";
const EMPTY = emptyPRAttentionWorkspace();
export function selectPRAttention(state: AppState) {
  return state.prAttention.byWorkspaceId[state.workspaces.activeId ?? ""] ?? EMPTY;
}
export function selectAttentionCount(state: AppState) {
  return selectInboxCount(state) + selectPRAttention(state).count;
}
/** True only when the user may need to act, not while status is merely unknown. */
export function hasPRAttentionProblem(pr: PRAttentionWorkspaceState) {
  const { state } = pr.health;
  return (
    pr.status === "error" ||
    state === "degraded" ||
    state === "auth_required" ||
    (state === "not_configured" && !pr.complete)
  );
}

export function selectAttentionTruncated(state: AppState) {
  if (!state.workspaces.activeId) return false;
  const pr = selectPRAttention(state);
  return selectInboxHasMore(state) || pr.hasMore;
}

export function formatAttentionCountLabel(
  count: number | undefined,
  truncated = false,
): string | null {
  if (!count || count <= 0) return null;
  return truncated ? `${count}+` : `${count}`;
}
