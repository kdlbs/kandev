import type { AppState } from "@/lib/state/store";
import {
  selectInboxCount,
  selectInboxHasMore,
  selectInboxIncomplete,
} from "@/lib/state/slices/inbox/selectors";
import { emptyPRAttentionWorkspace } from "@/lib/state/slices/pr-attention/pr-attention-slice";
const EMPTY = emptyPRAttentionWorkspace();
export function selectPRAttention(state: AppState) {
  return state.prAttention.byWorkspaceId[state.workspaces.activeId ?? ""] ?? EMPTY;
}
export function selectAttentionCount(state: AppState) {
  return selectInboxCount(state) + selectPRAttention(state).count;
}
export function selectAttentionIncomplete(state: AppState) {
  if (!state.workspaces.activeId) return false;
  const pr = selectPRAttention(state);
  return (
    selectInboxIncomplete(state) ||
    !pr.complete ||
    pr.status === "error" ||
    (selectAttentionCount(state) === 0 && selectAttentionTruncated(state)) ||
    (pr.health.state !== "ready" && pr.health.state !== "not_configured")
  );
}

export function selectAttentionTruncated(state: AppState) {
  if (!state.workspaces.activeId) return false;
  const pr = selectPRAttention(state);
  return selectInboxHasMore(state) || pr.hasMore;
}

export function formatAttentionCountLabel(
  count: number,
  incomplete: boolean,
  truncated = false,
): string | null {
  if (incomplete) return count > 0 ? `${count} !` : "!";
  if (count > 0) return truncated ? `${count}+` : `${count}`;
  return null;
}
