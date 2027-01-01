import type { AppState } from "@/lib/state/store";
import { emptyInboxWorkspace } from "./inbox-slice";

type InboxSelectorState = Pick<AppState, "inbox" | "workspaces">;

const EMPTY_WORKSPACE_STATE = emptyInboxWorkspace();

export function selectInboxWorkspaceState(state: InboxSelectorState) {
  const workspaceId = state.workspaces.activeId;
  if (!workspaceId) return EMPTY_WORKSPACE_STATE;
  return state.inbox.byWorkspaceId[workspaceId] ?? EMPTY_WORKSPACE_STATE;
}

export function selectInboxItems(state: InboxSelectorState) {
  return selectInboxWorkspaceState(state).items;
}

export function selectInboxHiddenItems(state: InboxSelectorState) {
  return selectInboxWorkspaceState(state).hiddenItems;
}

export function selectInboxCount(state: InboxSelectorState) {
  return selectInboxWorkspaceState(state).count;
}

export function selectInboxHasMore(state: InboxSelectorState) {
  return selectInboxWorkspaceState(state).hasMore;
}

export function selectInboxHiddenCount(state: InboxSelectorState) {
  return selectInboxWorkspaceState(state).hiddenTotal;
}

export function selectInboxStatus(state: InboxSelectorState) {
  return selectInboxWorkspaceState(state).status;
}

export function selectInboxHiddenStatus(state: InboxSelectorState) {
  return selectInboxWorkspaceState(state).hiddenStatus;
}

export function selectInboxSources(state: InboxSelectorState) {
  return selectInboxWorkspaceState(state).sources;
}

export function selectInboxHiddenSources(state: InboxSelectorState) {
  return selectInboxWorkspaceState(state).hiddenSources;
}

export function selectInboxLastAppliedOk(state: InboxSelectorState) {
  return selectInboxWorkspaceState(state).lastAppliedOk;
}

export function selectInboxIncomplete(state: InboxSelectorState) {
  const inbox = selectInboxWorkspaceState(state);
  return (
    !inbox.lastAppliedOk ||
    inbox.status === "error" ||
    Object.values(inbox.sources).some((source) => source.status !== "ok")
  );
}

export function selectInboxNextWakeAt(state: InboxSelectorState) {
  return selectInboxWorkspaceState(state).nextWakeAt;
}
