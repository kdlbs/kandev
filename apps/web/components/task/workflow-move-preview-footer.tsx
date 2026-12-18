"use client";

import type { WorkflowChangePayload, WorkflowMoveEntryOptions } from "@/lib/api";
import { useWorkflowMovePreview } from "@/hooks/domains/kanban/use-workflow-move-preview";
import { useWorkflowMovePreviewRevision } from "@/hooks/domains/kanban/use-workflow-move-preview-revision";
import { WorkflowMovePreviewDisclosure } from "./workflow-move-preview";

export type WorkflowMovePreviewTarget = {
  taskId: string;
  workflowId: string;
  workflowStepId: string;
};

/** Live move preview for a target; idle when no target is given. */
export function useWorkflowMovePreviewForTarget(
  target: WorkflowMovePreviewTarget | undefined,
  entryOptions?: WorkflowMoveEntryOptions,
  workflowChange?: WorkflowChangePayload,
) {
  const invalidationKey = useWorkflowMovePreviewRevision(
    target?.taskId,
    target?.workflowId,
    target?.workflowStepId,
  );
  return useWorkflowMovePreview({
    taskId: target?.taskId,
    workflowId: target?.workflowId,
    workflowStepId: target?.workflowStepId,
    entryOptions,
    workflowChange,
    invalidationKey,
    enabled: Boolean(target),
  });
}

export function WorkflowMovePreviewFooter({
  target,
  entryOptions,
  workflowChange,
  isTouchSurface,
}: {
  target: WorkflowMovePreviewTarget;
  entryOptions?: WorkflowMoveEntryOptions;
  workflowChange?: WorkflowChangePayload;
  isTouchSurface: boolean;
}) {
  const state = useWorkflowMovePreviewForTarget(target, entryOptions, workflowChange);
  return <WorkflowMovePreviewDisclosure state={state} isTouchSurface={isTouchSurface} />;
}
