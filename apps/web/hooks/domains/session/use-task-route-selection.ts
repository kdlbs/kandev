import { useCallback, useLayoutEffect, useRef } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { isRestoredTaskSession } from "@/lib/routing/client-router";
import type { AppState } from "@/lib/state/store";
import { storeReadScopeIdentity } from "@/lib/state/shared-resource-reads";
import {
  admitExplicitTaskNavigationSelection,
  type TaskNavigationSelectionOwner,
} from "@/lib/state/task-navigation-selection";

/** Reopening a remembered session keeps the panel the user left selected. */
function focusOptions(tasks: AppState["tasks"], sessionId: string | undefined) {
  const { activeTaskId } = tasks;
  return {
    requestFocus: !activeTaskId || !sessionId || !isRestoredTaskSession(activeTaskId, sessionId),
  };
}

type DeferredRoute = { tasks: AppState["tasks"]; scope: string };

/** A pending workflow delays an explicit route; only committed selection supersedes it. */
export function useTaskRouteSelection(
  requestedSessionId: string | undefined,
  owner: TaskNavigationSelectionOwner | undefined,
) {
  const store = useAppStoreApi();
  const workflow = useAppStore((state) =>
    requestedSessionId && owner ? state.workflowSessionFocus : null,
  );
  const pending = useRef<DeferredRoute | null>(null);
  useLayoutEffect(() => {
    pending.current = null;
    return () => {
      pending.current = null;
    };
  }, [store, requestedSessionId, owner]);

  useLayoutEffect(() => {
    const candidate = pending.current;
    if (!candidate) return;
    pending.current = null;
    if (candidate.scope !== storeReadScopeIdentity(store)) return;
    const result = admitExplicitTaskNavigationSelection(
      store,
      {
        tasks: candidate.tasks,
        taskSessionsByTask: store.getState().taskSessionsByTask,
      },
      requestedSessionId,
      owner,
      focusOptions(candidate.tasks, requestedSessionId),
    );
    if (result === "deferred") pending.current = candidate;
  }, [store, requestedSessionId, owner, workflow]);

  return useCallback(
    (incoming: Partial<AppState>) => {
      if (!incoming.tasks) return;
      const result = admitExplicitTaskNavigationSelection(
        store,
        incoming,
        requestedSessionId,
        owner,
        focusOptions(incoming.tasks, requestedSessionId),
      );
      pending.current =
        result === "deferred"
          ? { tasks: incoming.tasks, scope: storeReadScopeIdentity(store) }
          : null;
    },
    [store, requestedSessionId, owner],
  );
}
