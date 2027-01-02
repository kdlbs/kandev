"use client";

import { isKanbanOff } from "@/lib/navigation/workspace-apps";
import { guardPendingSave } from "@/lib/settings/display-settings-payload";
import {
  readJourneyRepositoryInventory,
  readJourneyWorkspaces,
  readJourneyWorkflows,
  readJourneyUserSettings,
} from "@/hooks/journey-metadata-resources";

import { useEffect, useMemo, useState } from "react";
import { useShallow } from "zustand/react/shallow";
import { WorkspaceHomeWithoutWorkspace } from "@/components/workspace-home";
import { rememberWorkspaceSelection } from "@/components/app-sidebar/app-sidebar-workspace-navigation";
import { PageClient } from "@/app/page-client";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { resolveKanbanHomeRedirect, type HomeRouteScope } from "@/lib/navigation/workspace-home";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { resolveDesiredWorkflowId } from "@/lib/kanban/resolve-workflow";
import { hasHydratedKanbanRouteState } from "@/lib/routing/kanban-route-hydration";
import {
  mapWorkflowItem,
  mapWorkspaceItem,
  promoteLegacyWorkspaceSelection,
  readActiveWorkspaceCookie,
} from "@/lib/routing/route-bootstrap";
import { useRouter } from "@/lib/routing/client-router";
import { mapUserSettingsResponse } from "@/lib/ssr/user-settings";
import {
  classifyWorkspaceContextReadError,
  isCurrentWorkspaceContext,
  retryAfterMilliseconds,
} from "@/lib/state/workspace-context";
import { isOfficeWorkspace } from "@/lib/state/slices/workspace/selectors";
import type { WorkspaceState } from "@/lib/state/slices/workspace/types";
import { generateUUID } from "@/lib/utils";

export type KanbanRouteSelection = HomeRouteScope;

/**
 * Honours an explicitly named workspace — route param, cookie, stored
 * preference — whatever its type, so an Office workspace named by any of them
 * reaches the store and the mismatch redirect below can act on it. Only the
 * no-signal fallback prefers a kanban workspace.
 *
 * Resolving explicit candidates against kanban workspaces alone is what made
 * "go Home from Office" silently reassign the active workspace: the office id
 * matched nothing, so the list fell through to some unrelated board.
 */
export function resolveKanbanRouteWorkspaceId(
  items: WorkspaceState["items"],
  ...preferredIds: (string | null | undefined)[]
): string | null {
  for (const id of preferredIds) {
    if (!id) continue;
    const match = items.find((workspace) => workspace.id === id);
    if (match) return match.id;
  }
  return items.find((workspace) => !workspace.office_workflow_id)?.id ?? items[0]?.id ?? null;
}

/**
 * The kanban board for a workspace that turns out to be an Office workspace is
 * a mismatch between the URL and the thing the URL is about. The workspace
 * wins: the URL goes to that workspace's Office home, rather than the app
 * quietly activating some other workspace whose board it can render.
 *
 * The check reads resolved store state rather than living inside the bootstrap
 * fetch, because a server-booted load hydrates kanban state up front and
 * `hasHydratedKanbanRouteState` then skips the bootstrap entirely — a check in
 * there would never fire on the common path.
 */
function useKanbanWorkspaceMismatchRedirect(route: KanbanRouteSelection): string | null {
  const router = useRouter();
  const officeEnabled = useFeature("office");
  const { items: workspaceItems, activeId: activeWorkspaceId } = useAppStore(
    useShallow((state) => state.workspaces),
  );
  const targetId = route.workspaceId ?? activeWorkspaceId;
  const targetWorkspace = workspaceItems.find((workspace) => workspace.id === targetId);
  const redirectHref = resolveKanbanHomeRedirect(targetWorkspace, officeEnabled);

  // eslint-disable-next-line max-lines-per-function -- bootstrap keeps its cancellation guard with its effect
  useEffect(() => {
    if (redirectHref) router.replace(redirectHref);
  }, [redirectHref, router]);

  return redirectHref;
}

/**
 * Hydrates workspaces, workflows and repositories for a board-backed route.
 * Exported because Threads renders the same workspace data from a different
 * arrangement, and a second bootstrap would be a second source of truth for
 * which workspace is active.
 */
// eslint-disable-next-line max-lines-per-function, complexity -- route bootstrap owns one guarded async lifecycle
export function useKanbanRouteBootstrap(route: KanbanRouteSelection, skip: boolean) {
  const store = useAppStoreApi();
  const selection = useMemo(
    () => ({ workspaceId: route.workspaceId, workflowId: route.workflowId }),
    [route.workspaceId, route.workflowId],
  );
  const [completedSelection, setCompletedSelection] = useState<typeof selection | null>(null);
  const hydrated = useAppStore(
    (state) => state.userSettings.loaded && hasHydratedKanbanRouteState(state, selection),
  );
  const workspaceContextRetryVersion = useAppStore(
    (state) => state.workspaceContextRead.retryVersion,
  );

  // eslint-disable-next-line max-lines-per-function -- bootstrap keeps its cancellation guard with its effect
  useEffect(() => {
    promoteLegacyWorkspaceSelection(store.getState().workspaces.items);
    if (skip) return;
    if (
      workspaceContextRetryVersion === 0 &&
      store.getState().userSettings.loaded &&
      hasHydratedKanbanRouteState(store.getState(), selection)
    ) {
      persistKanbanQueryWorkspace(
        store.getState(),
        selection.workspaceId,
        selection.workspaceId,
        store.getState().workspaces.items,
      );
      setCompletedSelection(selection);
      return;
    }

    let cancelled = false;
    const controller = new AbortController();
    const requestIds = new Map<
      "workflows" | "repositories",
      { workspaceId: string; generation: number; requestId: string }
    >();

    // eslint-disable-next-line max-lines-per-function, complexity -- each branch preserves a distinct workspace read outcome
    async function bootstrap() {
      const [workspacesResponse, settingsResponse] = await Promise.all([
        readJourneyWorkspaces(store, { signal: controller.signal }).catch(() => null),
        readJourneyUserSettings(store, { signal: controller.signal }).catch(() => null),
      ]);
      if (cancelled) return;

      const settingsWorkspaceId = settingsResponse?.settings?.workspace_id || null;
      const settingsWorkflowId = settingsResponse?.settings?.workflow_filter_id || null;
      const workspaceItems = workspacesResponse
        ? workspacesResponse.workspaces.map(mapWorkspaceItem)
        : store.getState().workspaces.items;
      promoteLegacyWorkspaceSelection(workspaceItems);
      const activeWorkspaceId = resolveKanbanRouteWorkspaceId(
        workspaceItems,
        selection.workspaceId,
        readActiveWorkspaceCookie(),
        settingsWorkspaceId,
      );
      const workspaceBeforeHydration = store.getState().workspaces.activeId;

      store.getState().hydrate({
        workspaces: { items: workspaceItems, activeId: workspaceBeforeHydration },
        userSettings: guardPendingSave(
          { ...mapUserSettingsResponse(settingsResponse), workspaceId: activeWorkspaceId },
          store.getState().userSettings,
        ),
      });
      const workspace = workspaceItems.find((item) => item.id === activeWorkspaceId);
      persistKanbanQueryWorkspace(
        store.getState(),
        selection.workspaceId,
        activeWorkspaceId,
        workspaceItems,
      );
      if (activeWorkspaceId !== workspaceBeforeHydration) {
        store.getState().setActiveWorkspace(activeWorkspaceId);
      }
      if (!activeWorkspaceId || isKanbanOff(workspace, store.getState().features.office)) return;

      // The mismatch redirect above takes over once an Office workspace is
      // hydrated as active, so the board data below would be fetched for a
      // view that never renders.
      if (isOfficeWorkspace(workspace)) {
        return;
      }

      const generation = store.getState().workspaceContextGeneration;
      for (const collection of ["workflows", "repositories"] as const) {
        const requestId = generateUUID();
        requestIds.set(collection, {
          workspaceId: activeWorkspaceId,
          generation,
          requestId,
        });
        store
          .getState()
          .setWorkspaceContextRead(
            collection,
            activeWorkspaceId,
            generation,
            "pending",
            undefined,
            requestId,
          );
      }
      const [workflowsResult, repositoriesResult] = await Promise.all([
        settleKanbanRead(
          readJourneyWorkflows(store, activeWorkspaceId, {
            includeHidden: true,
            signal: controller.signal,
          }),
        ),
        settleKanbanRead(
          readJourneyRepositoryInventory(store, activeWorkspaceId, {
            signal: controller.signal,
            retryTransient: false,
          }),
        ),
      ]);
      if (
        cancelled ||
        !isCurrentWorkspaceContext(store.getState(), activeWorkspaceId, generation)
      ) {
        return;
      }

      const currentState = store.getState();
      for (const [collection, result] of [
        ["workflows", workflowsResult],
        ["repositories", repositoriesResult],
      ] as const) {
        const requestId = requestIds.get(collection)?.requestId;
        if (result.ok) {
          currentState.setWorkspaceContextRead(
            collection,
            activeWorkspaceId,
            generation,
            "success",
            undefined,
            requestId,
          );
        } else {
          currentState.setWorkspaceContextRead(
            collection,
            activeWorkspaceId,
            generation,
            classifyWorkspaceContextReadError(result.error),
            retryAfterMilliseconds(result.error),
            requestId,
          );
        }
      }

      const workspaceWorkflows = workflowsResult.ok
        ? workflowsResult.value.workflows
        : currentState.workflows.items.filter(
            (workflow) => workflow.workspaceId === activeWorkspaceId,
          );
      const workflowId = workflowsResult.ok
        ? resolveDesiredWorkflowId({
            activeWorkflowId: selection.workflowId ?? null,
            settingsWorkflowId,
            workspaceWorkflows,
          })
        : currentState.workflows.activeId;

      if (workflowsResult.ok) {
        store.getState().hydrate({
          userSettings: guardPendingSave(
            {
              ...mapUserSettingsResponse(settingsResponse),
              workspaceId: activeWorkspaceId,
              workflowId,
            },
            store.getState().userSettings,
          ),
          workflows: {
            items: workflowsResult.value.workflows.map(mapWorkflowItem),
            activeId: workflowId,
            hiddenLoadedByWorkspaceId: { [activeWorkspaceId]: true },
          },
        });
      }
    }

    void bootstrap().then(() => {
      if (!cancelled) setCompletedSelection(selection);
    });
    return () => {
      cancelled = true;
      controller.abort();
      const state = store.getState();
      for (const [collection, request] of requestIds) {
        state.setWorkspaceContextRead(
          collection,
          request.workspaceId,
          request.generation,
          "cancelled",
          undefined,
          request.requestId,
        );
      }
    };
  }, [selection, skip, store, workspaceContextRetryVersion]);

  // Completion is tied to this route request, including empty and failed fetches.
  return hydrated || completedSelection === selection;
}

function persistKanbanQueryWorkspace(
  state: ReturnType<ReturnType<typeof useAppStoreApi>["getState"]>,
  requestedWorkspaceId: string | undefined,
  workspaceId: string | null | undefined,
  items: readonly ReturnType<typeof mapWorkspaceItem>[],
): void {
  if (!state.features.workbench || !requestedWorkspaceId || !workspaceId) return;
  const workspace = items.find((item) => item.id === workspaceId);
  if (workspace) rememberWorkspaceSelection(workspace);
}

type KanbanReadResult<T> = { ok: true; value: T } | { ok: false; error: unknown };

async function settleKanbanRead<T>(promise: Promise<T>): Promise<KanbanReadResult<T>> {
  try {
    return { ok: true, value: await promise };
  } catch (error) {
    return { ok: false, error };
  }
}

export function KanbanRoute({
  route,
  fallback,
}: {
  route: KanbanRouteSelection;
  /** Shown while the mismatch redirect above is in flight. */
  fallback: React.ReactNode;
}) {
  const redirectHref = useKanbanWorkspaceMismatchRedirect(route);
  const ready = useKanbanRouteBootstrap(route, redirectHref !== null);
  const activeWorkspaceId = useAppStore((state) => state.workspaces.activeId);
  const workbenchEnabled = useFeature("workbench");

  if (redirectHref || !ready) return <>{fallback}</>;
  if (
    workbenchEnabled &&
    !activeWorkspaceId &&
    !route.workspaceId &&
    !route.taskId &&
    !route.sessionId
  ) {
    return <WorkspaceHomeWithoutWorkspace />;
  }

  return (
    <PageClient
      workspaceId={activeWorkspaceId ?? undefined}
      initialTaskId={route.taskId}
      initialSessionId={route.sessionId}
    />
  );
}
