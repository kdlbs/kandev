import { useWorkflowMovePreview } from "@/hooks/domains/kanban/use-workflow-move-preview";
import { useWorkflowMovePreviewRevision } from "@/hooks/domains/kanban/use-workflow-move-preview-revision";
import { useRefreshPreviewAfterMoveError, useWorkflowMoveSubmit } from "./use-workflow-move-submit";
import {
  type WorkflowMoveOptionsDraft,
  editAnswersMoveError,
  useWorkflowMoveOptionsForm,
  workflowMoveOptionsPayload,
} from "./workflow-move-options";
import type { DisclosureMove } from "./workflow-step-disclosure";

/** Draft, preview, and submission shared by the stepper's per-step move controls. */
export function useStepMoveForm({
  taskId,
  workflowId,
  stepId,
  isMoving,
  previewEnabled,
  onMove,
}: {
  taskId?: string | null;
  workflowId?: string | null;
  stepId: string;
  isMoving: boolean;
  previewEnabled: boolean;
  onMove: DisclosureMove;
}) {
  const { draft, patchDraft, resetDraft } = useWorkflowMoveOptionsForm();
  const entryOptions = workflowMoveOptionsPayload(draft);
  const stepAgentProfileId = draft.stepAgentProfileId;
  const submission = useWorkflowMoveSubmit(isMoving, () =>
    stepAgentProfileId !== undefined
      ? onMove(stepId, entryOptions, stepAgentProfileId)
      : onMove(stepId, entryOptions),
  );
  const invalidationKey = useWorkflowMovePreviewRevision(
    taskId,
    workflowId,
    stepId,
    stepAgentProfileId,
  );
  const previewState = useWorkflowMovePreview({
    taskId,
    workflowId,
    workflowStepId: stepId,
    entryOptions,
    stepAgentProfileId,
    enabled: previewEnabled,
    invalidationKey,
  });
  useRefreshPreviewAfterMoveError(submission.error, previewState.retry);

  const editDraft = (patch: Partial<WorkflowMoveOptionsDraft>) => {
    if (editAnswersMoveError(patch, submission.error)) submission.clearError();
    patchDraft(patch);
  };
  const discardDraft = () => {
    submission.clearError();
    resetDraft();
  };
  return { draft, editDraft, discardDraft, previewState, submission };
}
