"use client";

import { useState, type ReactNode } from "react";
import { useStepMoveForm } from "./use-step-move-form";
import type { DisclosureMove } from "./workflow-step-disclosure";
import { WorkflowMoveError } from "./workflow-move-error";
import { StepDisclosureRowActions } from "./workflow-step-disclosure-actions";
import { WorkflowMoveOptionsFields, draftedAgentRejected } from "./workflow-move-options";
import { CompactWorkflowMovePreview } from "./workflow-move-preview";

type StepDisclosureMoveControlsProps = {
  heading: ReactNode;
  stepId: string;
  taskId: string;
  workflowId: string;
  isMoving: boolean;
  movePending: boolean;
  isTouchSurface: boolean;
  previewEnabled: boolean;
  onMove: DisclosureMove;
  onPickerOpenChange?: (open: boolean) => void;
};

export function StepDisclosureMoveControls({
  heading,
  stepId,
  taskId,
  workflowId,
  isMoving,
  movePending,
  isTouchSurface,
  previewEnabled,
  onMove,
  onPickerOpenChange,
}: StepDisclosureMoveControlsProps) {
  const [showOptions, setShowOptions] = useState(false);
  const { draft, editDraft, discardDraft, previewState, submission } = useStepMoveForm({
    taskId,
    workflowId,
    stepId,
    isMoving: movePending,
    previewEnabled,
    onMove,
  });
  const buttonSizeClass = isTouchSurface ? "h-11" : "h-7 [@media(pointer:coarse)]:h-11";

  const toggleOptions = () => {
    if (showOptions) discardDraft();
    setShowOptions(!showOptions);
  };

  return (
    <>
      <div className="flex min-w-0 items-center gap-2">
        {heading}
        <StepDisclosureRowActions
          stepId={stepId}
          isMoving={isMoving}
          movePending={submission.busy}
          showOptions={showOptions}
          buttonSizeClass={buttonSizeClass}
          onToggleOptions={toggleOptions}
          onSubmit={submission.submit}
        />
      </div>
      <CompactWorkflowMovePreview
        state={previewState}
        isTouchSurface={isTouchSurface}
        expanded={showOptions}
      />
      {!draftedAgentRejected(draft, submission.error) && (
        <WorkflowMoveError
          error={submission.error}
          isTouchSurface={isTouchSurface}
          className="pl-4"
        />
      )}
      {showOptions && (
        <div
          className="pb-1 pl-4 pr-1"
          onKeyDownCapture={submission.onKeyDown}
          onKeyDown={(event) => event.stopPropagation()}
          data-testid={`workflow-step-disclosure-options-panel-${stepId}`}
        >
          <WorkflowMoveOptionsFields
            draft={draft}
            onDraftChange={editDraft}
            isTouchSurface={isTouchSurface}
            instructionsRows={3}
            taskId={taskId}
            previewState={previewState}
            moveError={submission.error}
            onPickerOpenChange={onPickerOpenChange}
          />
        </div>
      )}
    </>
  );
}
