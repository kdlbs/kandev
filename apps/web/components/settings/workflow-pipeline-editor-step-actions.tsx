"use client";

import { useTranslation } from "react-i18next";
import { Checkbox } from "@kandev/ui/checkbox";
import { Label } from "@kandev/ui/label";
import type { WorkflowStep, OnEnterAction, OnExitAction } from "@/lib/types/http";
import { HelpTip } from "./workflow-pipeline-editor-helpers";
import { hasCompletionMove } from "./workflow-step-rules";
import { isWorkflowStepValueDirty } from "./workflow-dirty-state";

// --- useStepActions hook ---

type UseStepActionsArgs = {
  step: WorkflowStep;
  onUpdate: (updates: Partial<WorkflowStep>) => void;
};

export function useStepActions({ step, onUpdate }: UseStepActionsArgs) {
  const toggleOnEnterAction = (type: string) => {
    const currentEvents = step.events ?? {};
    const onEnter = currentEvents.on_enter ?? [];
    const exists = onEnter.some((a) => a.type === type);
    const newOnEnter = exists
      ? onEnter.filter((a) => a.type !== type)
      : [...onEnter, { type } as OnEnterAction];
    onUpdate({ events: { ...currentEvents, on_enter: newOnEnter } });
  };

  const toggleOnExitAction = (type: string) => {
    const currentEvents = step.events ?? {};
    const onExit = currentEvents.on_exit ?? [];
    const exists = onExit.some((a) => a.type === type);
    const newOnExit = exists
      ? onExit.filter((a) => a.type !== type)
      : [...onExit, { type } as OnExitAction];
    onUpdate({ events: { ...currentEvents, on_exit: newOnExit } });
  };

  return {
    toggleOnEnterAction,
    toggleOnExitAction,
  };
}

type CompleteTaskOnEnterToggleProps = {
  step: WorkflowStep;
  savedStep?: WorkflowStep;
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  readOnly: boolean;
  isFinalStep: boolean;
};

export function CompleteTaskOnEnterToggle({
  step,
  savedStep,
  onUpdate,
  readOnly,
  isFinalStep,
}: CompleteTaskOnEnterToggleProps) {
  const { t } = useTranslation();
  if (!isFinalStep) return null;

  const checkboxId = `${step.id}-complete-task-on-enter`;
  return (
    <div
      className="flex flex-wrap items-center gap-2 pt-1"
      data-testid={`${step.id}-complete-task-on-enter-row`}
    >
      <Checkbox
        id={checkboxId}
        data-testid={`${step.id}-complete-task-on-enter-checkbox`}
        checked={step.complete_task_on_enter === true}
        onCheckedChange={(checked) => {
          if (readOnly) return;
          onUpdate({ complete_task_on_enter: checked === true });
        }}
        disabled={readOnly}
        data-settings-dirty={isWorkflowStepValueDirty(
          step,
          savedStep,
          (item) => item.complete_task_on_enter ?? false,
        )}
      />
      <Label
        htmlFor={checkboxId}
        data-testid={`${step.id}-complete-task-on-enter-label`}
        className="flex min-h-11 min-w-0 cursor-pointer items-center text-sm md:min-h-0"
      >
        {t("workflows:completeTaskOnEnter")}
      </Label>
      <HelpTip
        testId={`${step.id}-complete-task-on-enter-help`}
        ariaLabel={t("workflows:completeTaskOnEnterHelpAria")}
        text={t("workflows:completeTaskOnEnterHelp")}
        mobileTouchTarget
      />
    </div>
  );
}

type CancelCompletionToggleProps = {
  step: WorkflowStep;
  savedStep?: WorkflowStep;
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  readOnly: boolean;
};

export function CancelCompletionToggle({
  step,
  savedStep,
  onUpdate,
  readOnly,
}: CancelCompletionToggleProps) {
  const { t } = useTranslation();
  if (!hasCompletionMove(step)) return null;
  return (
    <div className="flex items-center gap-2 pt-1" data-testid={`${step.id}-cancel-completion-row`}>
      <Checkbox
        id={`${step.id}-cancel-completion`}
        data-testid={`${step.id}-cancel-completion-checkbox`}
        checked={step.cancel_triggers_turn_complete === true}
        onCheckedChange={(checked) => {
          if (readOnly) return;
          onUpdate({ cancel_triggers_turn_complete: checked === true });
        }}
        disabled={readOnly}
        data-settings-dirty={isWorkflowStepValueDirty(
          step,
          savedStep,
          (item) => item.cancel_triggers_turn_complete ?? false,
        )}
      />
      <Label
        htmlFor={`${step.id}-cancel-completion`}
        data-testid={`${step.id}-cancel-completion-label`}
        className="flex min-h-11 min-w-0 cursor-pointer items-center text-sm md:min-h-0"
      >
        {t("workflows:runCompletionActionsWhenTurnCancelled")}
      </Label>
      <HelpTip
        testId={`${step.id}-cancel-completion-help`}
        text={t("workflows:runCompletionActionsWhenTurnCancelledHelp")}
      />
    </div>
  );
}
