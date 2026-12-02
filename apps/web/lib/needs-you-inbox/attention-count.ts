import type { AppState } from "@/lib/state/store";
import {
  selectNeedsYouInboxCount,
  selectNeedsYouInboxHasMore,
  selectNeedsYouInboxLastAppliedOk,
} from "@/lib/state/slices/needs-you-inbox/selectors";
import { emptyPRAttentionWorkspace } from "@/lib/state/slices/pr-attention/pr-attention-slice";
const EMPTY = emptyPRAttentionWorkspace();
export function selectPRAttention(state: AppState) {
  return state.prAttention.byWorkspaceId[state.workspaces.activeId ?? ""] ?? EMPTY;
}
export function selectAttentionCount(state: AppState) {
  return selectNeedsYouInboxCount(state) + selectPRAttention(state).count;
}
export function selectAttentionIncomplete(state: AppState) {
  if (!state.workspaces.activeId) return false;
  const pr = selectPRAttention(state);
  return (
    !selectNeedsYouInboxLastAppliedOk(state) ||
    selectNeedsYouInboxHasMore(state) ||
    !pr.complete ||
    pr.hasMore ||
    pr.status === "error" ||
    pr.health.state !== "ready"
  );
}

export function formatAttentionCountLabel(count: number, incomplete: boolean): string | null {
  if (count > 0) return `${count}${incomplete ? " !" : ""}`;
  return incomplete ? "!" : null;
}
