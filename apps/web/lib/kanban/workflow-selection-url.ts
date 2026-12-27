/** History-entry marker for a `workflowId` the board wrote itself (not a route override). */
export const WORKFLOW_SELECTION_URL_STATE_KEY = "workflowSelectionUrl";

export function appWrittenWorkflowUrlState(base: unknown = null): Record<string, unknown> {
  const state = base && typeof base === "object" ? (base as Record<string, unknown>) : {};
  return { ...state, [WORKFLOW_SELECTION_URL_STATE_KEY]: true };
}

export function isAppWrittenWorkflowUrl(historyState: unknown): boolean {
  return Boolean(
    historyState &&
    typeof historyState === "object" &&
    (historyState as Record<string, unknown>)[WORKFLOW_SELECTION_URL_STATE_KEY] === true,
  );
}

/** The `workflowId` parameter when it is a route override: present and not app-written. */
export function routeOverrideWorkflowId(
  param: string | null,
  historyState: unknown,
): string | null {
  return param && !isAppWrittenWorkflowUrl(historyState) ? param : null;
}
