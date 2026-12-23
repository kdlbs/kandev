import { useSearchParams } from "@/lib/routing/client-router";
import { routeOverrideWorkflowId } from "@/lib/kanban/workflow-selection-url";

/** The `workflowId` route override, ignoring a parameter the board wrote itself. */
export function useRouteWorkflowOverride(): string | null {
  const param = useSearchParams().get("workflowId");
  return routeOverrideWorkflowId(
    param,
    typeof window === "undefined" ? null : window.history.state,
  );
}
