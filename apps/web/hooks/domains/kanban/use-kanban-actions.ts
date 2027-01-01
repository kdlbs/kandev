"use client";

import { useCallback } from "react";
import { useRouter } from "@/lib/routing/client-router";
import { useAppStoreApi } from "@/components/state-provider";
import { useTaskCRUD } from "@/hooks/use-task-crud";
import type { Task as BackendTask } from "@/lib/types/http";
import type { KanbanState, WorkspaceState, WorkflowsState } from "@/lib/state/slices";
import { linkToTask, linkToTaskOverview } from "@/lib/links";
import { toKanbanTask } from "@/lib/kanban/map-task";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";

type UseKanbanActionsOptions = {
  workspaceState: WorkspaceState;
  workflowsState: WorkflowsState;
};

type KanbanTask = KanbanState["tasks"][number];
type CreatedTaskSuccessMeta = {
  autoFocus?: boolean;
  willNavigate?: boolean;
  startedAgent?: boolean;
};

function shouldOpenCreatedTask(meta?: CreatedTaskSuccessMeta) {
  return Boolean(meta?.startedAgent && meta.autoFocus !== false && !meta.willNavigate);
}

function isTaskDetailPath(): boolean {
  if (typeof window === "undefined") return false;
  return /^\/(?:t|tasks)\/[^/]+\/?$/.test(window.location.pathname);
}

function kanbanWorkspaceHref(workspaceId: string): string {
  if (typeof window === "undefined") return linkToTaskOverview({ workspaceId });
  const current = new URLSearchParams(window.location.search);
  const workflowId = current.get("workflowId");
  return linkToTaskOverview({ workspaceId, workflowId: workflowId ?? undefined });
}

/** Handle creating a new task in the kanban board, merging with any WS-provided data. */
function hydrateCreatedTask(
  store: ReturnType<typeof useAppStoreApi>,
  task: BackendTask,
  currentKanban: KanbanState,
) {
  const repoId = task.repositories?.[0]?.repository_id ?? undefined;
  const existing = currentKanban.tasks.find((t: KanbanTask) => t.id === task.id);
  if (existing) {
    if (repoId && !existing.repositoryId) {
      store.getState().hydrate({
        kanban: {
          ...currentKanban,
          tasks: currentKanban.tasks.map((t: KanbanTask) =>
            t.id === task.id ? { ...t, repositoryId: repoId } : t,
          ),
        },
      });
    }
  } else {
    store.getState().hydrate({
      kanban: {
        ...currentKanban,
        tasks: [
          ...currentKanban.tasks,
          {
            id: task.id,
            workflowId: task.workflow_id,
            workflowStepId: task.workflow_step_id,
            title: task.title,
            description: task.description ?? undefined,
            projection: "full",
            position: task.position ?? 0,
            state: task.state,
            repositoryId: repoId,
          },
        ],
      },
    });
  }
  if (task.workspace_id) {
    store.getState().invalidateRepositories(task.workspace_id);
  }
}

/** Handle editing an existing task - only update dialog-editable fields. */
export function hydrateEditedTask(
  store: ReturnType<typeof useAppStoreApi>,
  task: BackendTask,
  _currentKanban: KanbanState,
) {
  // The save response is one candidate canonical read, not an unconditional
  // board write. Reconciliation rejects it when a newer summary already won
  // and lets normalization project the accepted row back into the board.
  store.getState().retainTaskOverviews("edit", [toKanbanTask(task, { defaultProjection: "full" })]);
}

export function useKanbanActions({ workspaceState, workflowsState }: UseKanbanActionsOptions) {
  const router = useRouter();
  const store = useAppStoreApi();
  const { isMobile } = useResponsiveBreakpoint();

  // CRUD operations from existing hook
  const {
    isDialogOpen,
    editingTask,
    handleCreate,
    handleEdit,
    handleDelete,
    handleArchive,
    handleDialogOpenChange,
    setIsDialogOpen,
    setEditingTask,
    deletingTaskId,
    archivingTaskId,
  } = useTaskCRUD();

  // Handle task dialog success (create/update)
  // Read current kanban state at call time (not from closure) to avoid
  // overwriting WebSocket-driven updates that arrived while the dialog was open.
  const handleDialogSuccess = useCallback(
    (task: BackendTask, mode: "create" | "edit", meta?: CreatedTaskSuccessMeta) => {
      const currentKanban = store.getState().kanban;
      if (mode === "create") {
        hydrateCreatedTask(store, task, currentKanban);
        if (isMobile && meta?.autoFocus && task.workflow_id && task.workflow_step_id) {
          const { setMobileKanbanActiveStep, setMobileKanbanFollowedTask } = store.getState();
          setMobileKanbanActiveStep(task.workflow_id, task.workflow_step_id);
          setMobileKanbanFollowedTask({
            taskId: task.id,
            workflowId: task.workflow_id,
            stepId: task.workflow_step_id,
          });
        }
        if (shouldOpenCreatedTask(meta)) {
          router.push(linkToTask(task.id));
        }
        return;
      }
      hydrateEditedTask(store, task, currentKanban);
    },
    [isMobile, router, store],
  );

  // Handle workspace change with navigation
  const handleWorkspaceChange = useCallback(
    (nextWorkspaceId: string | null) => {
      if (nextWorkspaceId === workspaceState.activeId) {
        return;
      }
      store.getState().setActiveWorkspace(nextWorkspaceId);
      if (isTaskDetailPath()) {
        return;
      }
      if (nextWorkspaceId) {
        router.push(kanbanWorkspaceHref(nextWorkspaceId));
      } else {
        router.push(linkToTaskOverview());
      }
    },
    [router, store, workspaceState.activeId],
  );

  // Handle workflow change with navigation
  const handleWorkflowChange = useCallback(
    (nextWorkflowId: string | null) => {
      if (nextWorkflowId === workflowsState.activeId) {
        return;
      }
      store.getState().setActiveWorkflow(nextWorkflowId);
      if (isTaskDetailPath()) {
        return;
      }
      if (nextWorkflowId) {
        const workspaceId = workflowsState.items.find(
          (workflow: WorkflowsState["items"][number]) => workflow.id === nextWorkflowId,
        )?.workspaceId;
        router.push(
          linkToTaskOverview({ workspaceId: workspaceId ?? undefined, workflowId: nextWorkflowId }),
        );
      }
    },
    [router, store, workflowsState.activeId, workflowsState.items],
  );

  return {
    // CRUD state
    isDialogOpen,
    editingTask,
    setIsDialogOpen,
    setEditingTask,
    deletingTaskId,
    archivingTaskId,

    // CRUD actions
    handleCreate,
    handleEdit,
    handleDelete,
    handleArchive,
    handleDialogOpenChange,
    handleDialogSuccess,

    // Navigation actions
    handleWorkspaceChange,
    handleWorkflowChange,
  };
}
