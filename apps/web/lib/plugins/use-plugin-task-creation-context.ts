import { useEffect, useState } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import {
  readJourneyRepositoryInventory,
  readJourneyWorkflows,
  readJourneyWorkspaceWorkflowSteps,
} from "@/hooks/journey-metadata-resources";
import { isKanbanOff } from "@/lib/navigation/workspace-apps";
import { mapWorkflowItem } from "@/lib/routing/route-bootstrap";
import type { AppState } from "@/lib/state/store";
import { isCurrentWorkspaceContext } from "@/lib/state/workspace-context";
import { selectActiveWorkspace } from "@/lib/state/slices/workspace/selectors";

function workspaceNeedingCreationSteps(state: AppState): string | null {
  if (!state.features.workbench) return null;
  const workspace = selectActiveWorkspace(state);
  if (!workspace || !isKanbanOff(workspace, state.features.office)) return null;
  const { creationSteps, creationRevision = 0 } = state.workflows;
  return creationSteps?.workspaceId === workspace.id &&
    (creationSteps.revision ?? 0) === creationRevision
    ? null
    : workspace.id;
}

export function usePluginTaskCreationContextLoading(): boolean {
  const store = useAppStoreApi();
  const workspaceId = useAppStore(workspaceNeedingCreationSteps);
  const revision = useAppStore((state) => state.workflows.creationRevision ?? 0);
  const hasSteps = useAppStore(
    (state) => state.workflows.creationSteps?.workspaceId === workspaceId,
  );
  const generation = useAppStore((state) => state.workspaceContextGeneration);
  const [failedGeneration, setFailedGeneration] = useState<number>();

  useEffect(() => {
    if (!workspaceId) return;
    const controller = new AbortController();
    const options = { signal: controller.signal, refresh: revision > 0 };
    const state = store.getState();
    const repositories = state.repositories.loadedByWorkspaceId[workspaceId]
      ? Promise.resolve()
      : readJourneyRepositoryInventory(store, workspaceId, options).catch(() => undefined);
    void Promise.all([
      readJourneyWorkflows(store, workspaceId, { ...options, includeHidden: true }),
      readJourneyWorkspaceWorkflowSteps(store, workspaceId, options),
      repositories,
    ])
      .then(([workflows, { steps }]) => {
        const current = store.getState();
        if (
          controller.signal.aborted ||
          (current.workflows.creationRevision ?? 0) !== revision ||
          !isCurrentWorkspaceContext(current, workspaceId, generation) ||
          workspaceNeedingCreationSteps(current) !== workspaceId
        ) {
          return;
        }
        const officeWorkflowId = selectActiveWorkspace(current)?.office_workflow_id;
        const items = workflows.workflows
          .filter((workflow) => workflow.id !== officeWorkflowId)
          .map(mapWorkflowItem);
        const workflowIds = new Set(items.map((item) => item.id));
        current.hydrate({
          workflows: {
            items: [
              ...items,
              ...current.workflows.items.filter((item) => item.workspaceId !== workspaceId),
            ],
            activeId: current.workflows.activeId,
            hiddenLoadedByWorkspaceId: {
              ...current.workflows.hiddenLoadedByWorkspaceId,
              [workspaceId]: true,
            },
            creationSteps: {
              workspaceId,
              revision,
              items: (steps ?? []).filter((step) => workflowIds.has(step.workflow_id)),
            },
          },
        });
      })
      .catch(() => {
        if (!controller.signal.aborted) setFailedGeneration(generation);
      });
    return () => controller.abort();
  }, [generation, revision, store, workspaceId]);

  return workspaceId !== null && !hasSteps && failedGeneration !== generation;
}
