"use client";

import { useRef, useState, type ReactNode } from "react";
import { IconAdjustments, IconArrowRight } from "@tabler/icons-react";
import { ContextMenuItem, ContextMenuSub, ContextMenuSubTrigger } from "./task-action-sheet-items";
import { TaskContextMenuSubContent as ContextMenuSubContent } from "./task-context-menu-sub-content";
import { cn } from "@/lib/utils";
import { useTranslation } from "react-i18next";
import { useWorkflowMove } from "@/hooks/domains/kanban/use-workflow-move";
import { useToast } from "@/components/toast-provider";
import {
  WorkflowMoveDialog,
  WorkflowMoveOptions,
  WorkflowMoveOptionsForm,
  type WorkflowMoveOptionsSubmit,
} from "./workflow-move-options";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import type { WorkflowMoveEntryOptions, WorkflowMoveResponse } from "@/lib/api/domains/kanban-api";
import type { WorkflowStepProgress } from "@/hooks/domains/kanban/use-workflow-step-progress";
import { StepProgressDetails } from "./workflow-step-progress-details";
import { keepMoveOpenForPromptSuggestions } from "./workflow-move-surface";
import type { WorkflowMovePreviewTarget } from "./workflow-move-preview-footer";

/** Move destination lists prefer 20rem and stay inside the viewport. */
export const TASK_MOVE_MENU_WIDTH = "w-[min(20rem,calc(100vw-1rem))]";

export type TaskMoveStep = {
  id: string;
  title: string;
  task_id?: string | null;
  color?: string | null;
  workflow_id?: string | null;
  agent_profile_id?: string | null;
  events?: { on_enter?: Array<{ type: string; config?: Record<string, unknown> }> };
};

/** The task and workflow an options form previews moving into one of its steps. */
export type TaskMovePreviewTask = { taskId: string; workflowId: string };

/** The move an options surface previews; none until the step names its task and workflow. */
export function taskMovePreviewTarget(
  step: TaskMoveStep | null,
  previewTask?: TaskMovePreviewTask,
): WorkflowMovePreviewTarget | undefined {
  const taskId = step?.task_id ?? previewTask?.taskId;
  const workflowId = step?.workflow_id ?? previewTask?.workflowId;
  if (!step || !taskId || !workflowId) return undefined;
  return { taskId, workflowId, workflowStepId: step.id };
}

export type TaskMoveWorkflow = {
  id: string;
  name: string;
  hidden?: boolean;
};

export function useTaskMoveOptions({
  taskId,
  workflowId,
  steps,
  closeMenu,
  onMoveCommitted,
}: {
  taskId: string;
  workflowId?: string | null;
  steps?: TaskMoveStep[];
  closeMenu?: () => void;
  onMoveCommitted?: (response: WorkflowMoveResponse) => void;
}) {
  const [moveOptionsStep, setMoveOptionsStep] = useState<TaskMoveStep | null>(null);
  const { move, isMoving } = useWorkflowMove();
  const { toast } = useToast();
  const { t } = useTranslation();

  const openMoveOptionsStep = (targetStep: TaskMoveStep) => {
    setMoveOptionsStep({ ...targetStep, task_id: targetStep.task_id ?? taskId });
  };

  const openMoveOptions = (targetStepId: string) => {
    const targetStep = steps?.find((step) => step.id === targetStepId);
    if (!targetStep) return;
    openMoveOptionsStep({ ...targetStep, workflow_id: workflowId ?? undefined });
  };

  const runMove = async (
    targetStepId: string,
    entryOptions: WorkflowMoveEntryOptions | undefined,
    targetWorkflowId = workflowId,
  ) => {
    if (!targetWorkflowId) return false;
    const result = await move(taskId, {
      workflow_id: targetWorkflowId,
      workflow_step_id: targetStepId,
      position: 0,
      entry_options: entryOptions,
    });
    if (result.disposition === "failed") {
      const error = result.error;
      toast({
        title: t("task:failedToMoveTask"),
        description: error instanceof Error ? error.message : t("task:failedToMoveTask"),
        variant: "error",
      });
      return false;
    }
    onMoveCommitted?.(result.response);
    closeMenu?.();
    return true;
  };

  const submitMoveOptions = async (entryOptions: WorkflowMoveEntryOptions | undefined) => {
    if (!moveOptionsStep) return false;
    const ok = await runMove(
      moveOptionsStep.id,
      entryOptions,
      moveOptionsStep.workflow_id ?? workflowId,
    );
    if (ok) setMoveOptionsStep(null);
    return ok;
  };

  // Move a specific step directly, used by the fine-pointer inline options form
  // rendered in the "Move to" submenu (no intermediate dialog/drawer surface).
  const submitMoveOptionsForStep = (
    targetStepId: string,
    entryOptions: WorkflowMoveEntryOptions | undefined,
  ) => runMove(targetStepId, entryOptions);

  return {
    moveOptionsStep,
    isMoving,
    openMoveOptions,
    openMoveOptionsStep,
    submitMoveOptions,
    submitMoveOptionsForStep,
    moveImmediately: (step: TaskMoveStep) =>
      runMove(step.id, undefined, step.workflow_id ?? workflowId),
    closeMoveOptions: () => {
      setMoveOptionsStep(null);
    },
  };
}

export function TaskMoveOptionsSurface({
  focusReturnRef,
  step,
  isMoving,
  onClose,
  onSubmit,
  autoFocusInstructions,
}: {
  focusReturnRef?: React.RefObject<HTMLElement | null>;
  autoFocusInstructions?: boolean;
  step: TaskMoveStep | null;
  isMoving: boolean;
  onClose: () => void;
  onSubmit: WorkflowMoveOptionsSubmit;
}) {
  const usesTouchDrawer = useTouchDrawer();
  if (!step) return null;
  const optionsProps = {
    focusReturnRef,
    open: true,
    onOpenChange: (open: boolean) => {
      if (!open) onClose();
    },
    previewTarget: taskMovePreviewTarget(step),
    targetStepName: step.title,
    isMoving,
    onSubmit,
    autoFocusInstructions,
  };
  const Options = usesTouchDrawer ? WorkflowMoveOptions : WorkflowMoveDialog;
  return <Options {...optionsProps} />;
}

export function stepHasAutoStart(step: TaskMoveStep) {
  return step.events?.on_enter?.some((action) => action.type === "auto_start_agent") ?? false;
}

export function taskMoveOptions(
  currentWorkflowId: string | null | undefined,
  workflows: TaskMoveWorkflow[],
  stepsByWorkflowId: Record<string, TaskMoveStep[]>,
) {
  const currentSteps = currentWorkflowId ? (stepsByWorkflowId[currentWorkflowId] ?? []) : [];
  const targets = currentWorkflowId
    ? workflows.filter((workflow) => !workflow.hidden && workflow.id !== currentWorkflowId)
    : [];
  return { currentSteps, targets, canMove: currentSteps.length > 1, canSend: targets.length > 0 };
}

function StepMenuLabel({
  step,
  isCurrent,
  testIdPrefix,
}: {
  step: TaskMoveStep;
  isCurrent: boolean;
  testIdPrefix: string;
}) {
  const { t } = useTranslation();
  const hasAutoStart = stepHasAutoStart(step);
  return (
    <>
      <span className={cn("block h-2 w-2 rounded-full shrink-0", step.color ?? "")} />
      <span className="min-w-0 flex-1 whitespace-normal break-words">{step.title}</span>
      {(isCurrent || hasAutoStart) && (
        <span className="ml-auto flex items-center gap-1 text-[10px] text-muted-foreground">
          {isCurrent && (
            <span data-testid={`${testIdPrefix}-current-${step.id}`}>{t("task:current2")}</span>
          )}
          {hasAutoStart && (
            <span data-testid={`${testIdPrefix}-autostart-${step.id}`}>{t("task:autoStart")}</span>
          )}
        </span>
      )}
    </>
  );
}

export function StepMenuItem({
  step,
  currentStepId,
  onSelect,
  onSelectWithOptions,
  onSubmitWithOptions,
  isMoving,
  progress,
  agentLabelsByProfileId,
  previewTask,
  testIdPrefix = "task-context-step",
}: {
  step: TaskMoveStep;
  currentStepId?: string | null;
  onSelect: (stepId: string) => void;
  onSelectWithOptions?: (stepId: string) => void;
  onSubmitWithOptions?: (
    stepId: string,
    entryOptions: WorkflowMoveEntryOptions | undefined,
  ) => Promise<boolean>;
  isMoving?: boolean;
  progress?: WorkflowStepProgress;
  agentLabelsByProfileId?: Readonly<Record<string, string>>;
  previewTask?: TaskMovePreviewTask;
  testIdPrefix?: string;
}) {
  const isCurrent = step.id === currentStepId;
  const content = (
    <StepMenuContent
      step={step}
      isCurrent={isCurrent}
      progress={progress}
      agentLabelsByProfileId={agentLabelsByProfileId}
      testIdPrefix={testIdPrefix}
    />
  );

  if (!onSelectWithOptions && !onSubmitWithOptions) {
    return (
      <ContextMenuItem
        className="[@media(pointer:coarse)]:min-h-11"
        data-testid={`${testIdPrefix}-${step.id}`}
        disabled={isCurrent}
        onSelect={(event) => {
          event.preventDefault();
          if (!isCurrent) onSelect(step.id);
        }}
      >
        {content}
      </ContextMenuItem>
    );
  }

  return (
    <StepMenuSubItem
      step={step}
      isCurrent={isCurrent}
      onSelect={onSelect}
      onSelectWithOptions={onSelectWithOptions}
      onSubmitWithOptions={onSubmitWithOptions}
      isMoving={isMoving}
      content={content}
      previewTask={previewTask}
      testIdPrefix={testIdPrefix}
    />
  );
}

function StepMenuSubItem({
  step,
  isCurrent,
  onSelect,
  onSelectWithOptions,
  onSubmitWithOptions,
  isMoving,
  content,
  previewTask,
  testIdPrefix,
}: {
  step: TaskMoveStep;
  isCurrent: boolean;
  onSelect: (stepId: string) => void;
  onSelectWithOptions?: (stepId: string) => void;
  onSubmitWithOptions?: (
    stepId: string,
    entryOptions: WorkflowMoveEntryOptions | undefined,
  ) => Promise<boolean>;
  isMoving?: boolean;
  content: ReactNode;
  previewTask?: TaskMovePreviewTask;
  testIdPrefix: string;
}) {
  const { t } = useTranslation();
  const pointerTypeRef = useRef<string | null>(null);
  return (
    <ContextMenuSub>
      <ContextMenuSubTrigger
        className="[@media(pointer:coarse)]:min-h-11"
        data-testid={`${testIdPrefix}-${step.id}`}
        disabled={isCurrent}
        phonePrimaryAction={() => onSelect(step.id)}
        phoneOptionsLabel={t("task:moveWithOptions")}
        onPointerDown={(event) => {
          pointerTypeRef.current = event.pointerType;
        }}
        onPointerCancel={() => {
          pointerTypeRef.current = null;
        }}
        onClick={(event) => {
          const pointerType = pointerTypeRef.current;
          pointerTypeRef.current = null;
          const rect = event.currentTarget.getBoundingClientRect();
          const tappedChevron =
            (pointerType === "touch" || pointerType === "pen") &&
            rect.width > 0 &&
            event.clientX >= rect.right - 32;
          if (!tappedChevron) {
            event.preventDefault();
            if (!isCurrent) onSelect(step.id);
          }
        }}
        onKeyDown={(event) => {
          if (!isCurrent && (event.key === "Enter" || event.key === " ")) {
            event.preventDefault();
            onSelect(step.id);
          }
        }}
      >
        {content}
      </ContextMenuSubTrigger>
      <ContextMenuSubContent
        className={onSubmitWithOptions ? "w-80" : TASK_MOVE_MENU_WIDTH}
        onEscapeKeyDown={keepMoveOpenForPromptSuggestions}
      >
        {onSubmitWithOptions ? (
          // Interactive fields live inside a Radix menu popup. Stop key events at
          // this wrapper (bubble phase, after the field handled them) so the
          // menu's typeahead never yanks focus off the instructions field or the
          // agent-profile combobox search while the user is typing.
          <div className="p-2" onKeyDown={(event) => event.stopPropagation()}>
            <WorkflowMoveOptionsForm
              previewTarget={taskMovePreviewTarget(step, previewTask)}
              isMoving={isMoving ?? false}
              isTouchSurface={false}
              instructionsRows={3}
              onSubmit={(entryOptions) => onSubmitWithOptions(step.id, entryOptions)}
            />
          </div>
        ) : (
          <ContextMenuItem
            className="[@media(pointer:coarse)]:min-h-11"
            data-testid={`task-context-step-options-${step.id}`}
            onSelect={(event) => {
              event.preventDefault();
              onSelectWithOptions?.(step.id);
            }}
          >
            <IconAdjustments className="mr-2 h-4 w-4" />
            {t("task:moveWithOptions")}
          </ContextMenuItem>
        )}
      </ContextMenuSubContent>
    </ContextMenuSub>
  );
}

function StepMenuContent({
  step,
  isCurrent,
  progress,
  agentLabelsByProfileId,
  testIdPrefix,
}: {
  step: TaskMoveStep;
  isCurrent: boolean;
  progress?: WorkflowStepProgress;
  agentLabelsByProfileId?: Readonly<Record<string, string>>;
  testIdPrefix: string;
}) {
  return (
    <span className="flex min-w-0 flex-1 flex-col gap-0.5">
      <span className="flex min-w-0 items-center gap-2">
        <StepMenuLabel step={step} isCurrent={isCurrent} testIdPrefix={testIdPrefix} />
      </span>
      {progress && (
        <StepProgressDetails
          progress={progress}
          agentProfileId={step.agent_profile_id ?? undefined}
          agentLabelsByProfileId={agentLabelsByProfileId}
          testId={`${testIdPrefix}-progress-${step.id}`}
        />
      )}
    </span>
  );
}

export function MoveToCurrentWorkflowSubmenu({
  steps,
  currentStepId,
  disabled,
  onMoveToStep,
  onMoveToStepWithOptions,
  onSubmitWithOptions,
  isMoving,
  progressByStepId,
  agentLabelsByProfileId,
  previewTask,
  nested = false,
}: {
  steps: TaskMoveStep[];
  currentStepId?: string | null;
  disabled?: boolean;
  onMoveToStep?: (stepId: string) => void;
  onMoveToStepWithOptions?: (stepId: string) => void;
  onSubmitWithOptions?: (
    stepId: string,
    entryOptions: WorkflowMoveEntryOptions | undefined,
  ) => Promise<boolean>;
  isMoving?: boolean;
  progressByStepId?: Readonly<Record<string, WorkflowStepProgress>>;
  agentLabelsByProfileId?: Readonly<Record<string, string>>;
  previewTask?: TaskMovePreviewTask;
  /** Rendered as the `Workflow step` child of the single-task `Move to` group. */
  nested?: boolean;
}) {
  const { t } = useTranslation();
  if (!onMoveToStep || steps.length <= 1) return null;
  return (
    <ContextMenuSub>
      <ContextMenuSubTrigger
        className="[@media(pointer:coarse)]:min-h-11"
        data-testid={nested ? "task-context-move-step" : "task-context-move-to"}
        disabled={disabled}
      >
        <IconArrowRight className="mr-2 h-4 w-4" />
        {nested ? t("task:moveToWorkflowStep") : t("task:moveTo")}
      </ContextMenuSubTrigger>
      <ContextMenuSubContent className={TASK_MOVE_MENU_WIDTH}>
        {steps.map((step) => (
          <StepMenuItem
            key={step.id}
            step={step}
            currentStepId={currentStepId}
            onSelect={onMoveToStep}
            onSelectWithOptions={onMoveToStepWithOptions}
            onSubmitWithOptions={onSubmitWithOptions}
            isMoving={isMoving}
            progress={progressByStepId?.[step.id]}
            agentLabelsByProfileId={agentLabelsByProfileId}
            previewTask={previewTask}
          />
        ))}
      </ContextMenuSubContent>
    </ContextMenuSub>
  );
}
