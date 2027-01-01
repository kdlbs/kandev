"use client";

import { useCallback, useEffect, useId, useState } from "react";
import { IconChevronRight, IconInfoCircle } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Checkbox } from "@kandev/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { TaskPromptReferenceEditor } from "@/components/task-prompt-reference-editor";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { cn } from "@/lib/utils";
import { useTranslation } from "react-i18next";
import { createFocusReturnHandler } from "@/lib/dialog-focus-return";
import type {
  WorkflowMoveEntryOptions,
  WorkflowMovePreviewStepAgent,
} from "@/lib/api/domains/kanban-api";
import { useWorkflowMovePreview } from "@/hooks/domains/kanban/use-workflow-move-preview";
import { useWorkflowMovePreviewRevision } from "@/hooks/domains/kanban/use-workflow-move-preview-revision";

import { isStepAgentMoveError } from "./task-move-error-message";
import {
  useRefreshPreviewAfterMoveError,
  useWorkflowMoveSubmit,
  workflowMoveShortcutLabel,
} from "./use-workflow-move-submit";
import { WorkflowMoveError } from "./workflow-move-error";
import { keepMoveOpenForPromptSuggestions } from "./workflow-move-surface";
import { WorkflowMovePreviewDisclosure } from "./workflow-move-preview";
import type { WorkflowMovePreviewTarget } from "./workflow-move-preview-footer";
import {
  WorkflowStepAgentField,
  type WorkflowStepAgentDraftValue,
} from "./workflow-step-agent-field";

export type WorkflowMoveOptionsDraft = {
  resetContext: boolean;
  instructions: string;
  skipStepPrompt: boolean;
  moreOptionsOpen?: boolean;
  /** undefined = untouched/omit, "" = reset, profile id = choose. */
  stepAgentProfileId?: string;
};

const EMPTY_DRAFT: WorkflowMoveOptionsDraft = {
  resetContext: false,
  instructions: "",
  skipStepPrompt: false,
  moreOptionsOpen: false,
  stepAgentProfileId: undefined,
};

export function workflowMoveOptionsPayload(
  draft: WorkflowMoveOptionsDraft,
): WorkflowMoveEntryOptions | undefined {
  const payload: WorkflowMoveEntryOptions = {};
  if (draft.resetContext) payload.reset_context = true;
  if (draft.skipStepPrompt) payload.skip_step_prompt = true;
  if (draft.instructions.trim()) payload.instructions = draft.instructions.trim();
  return Object.keys(payload).length > 0 ? payload : undefined;
}

/**
 * Whether a refused move is about the agent drafted here. The picker then shows
 * the reason; every other refusal is shown by `WorkflowMoveError`.
 */
export function draftedAgentRejected(draft: WorkflowMoveOptionsDraft, error: unknown): boolean {
  return Boolean(draft.stepAgentProfileId) && isStepAgentMoveError(error);
}

/**
 * Whether an edit can resolve the refusal on screen. Only another agent answers
 * an agent refusal, and opening More options changes nothing that is sent.
 */
export function editAnswersMoveError(
  patch: Partial<WorkflowMoveOptionsDraft>,
  error: unknown,
): boolean {
  if (isStepAgentMoveError(error)) return "stepAgentProfileId" in patch;
  return Object.keys(patch).some((key) => key !== "moreOptionsOpen");
}

/**
 * Draft state shared by every move-options surface (stepper disclosure,
 * proceed popover, dialog, drawer).
 */
export function useWorkflowMoveOptionsForm() {
  const [draft, setDraft] = useState<WorkflowMoveOptionsDraft>(EMPTY_DRAFT);

  const patchDraft = useCallback((patch: Partial<WorkflowMoveOptionsDraft>) => {
    setDraft((current) => ({ ...current, ...patch }));
  }, []);
  const resetDraft = useCallback(() => setDraft(EMPTY_DRAFT), []);

  return {
    draft,
    patchDraft,
    resetDraft,
  };
}

type WorkflowMoveOptionsFieldsProps = {
  draft: WorkflowMoveOptionsDraft;
  onDraftChange: (patch: Partial<WorkflowMoveOptionsDraft>) => void;
  isTouchSurface: boolean;
  instructionsRows?: number;
  autoFocusInstructions?: boolean;
  taskId?: string;
  previewState?: ReturnType<typeof useWorkflowMovePreview>;
  moveError?: unknown;
  onPickerOpenChange?: (open: boolean) => void;
};

function useKnownStepAgent(
  taskId: string | undefined,
  liveStepAgent: WorkflowMovePreviewStepAgent | undefined,
) {
  const [known, setKnown] = useState<
    { taskId: string; stepAgent: WorkflowMovePreviewStepAgent } | undefined
  >();
  useEffect(() => {
    if (taskId && liveStepAgent) setKnown({ taskId, stepAgent: liveStepAgent });
  }, [taskId, liveStepAgent]);
  return liveStepAgent ?? (known && known.taskId === taskId ? known.stepAgent : undefined);
}

function WorkflowInstructionsField({
  draft,
  onDraftChange,
  isTouchSurface,
  instructionsRows,
  autoFocusInstructions,
}: Pick<
  WorkflowMoveOptionsFieldsProps,
  "draft" | "onDraftChange" | "isTouchSurface" | "instructionsRows" | "autoFocusInstructions"
>) {
  const { t } = useTranslation();
  return (
    <div className="grid min-w-0 gap-1.5">
      <span className="font-medium">
        {t("task:workflowMoveInstructionsLabel")}{" "}
        <span className="font-normal text-muted-foreground">
          {t("task:workflowMoveInstructionsOptional")}
        </span>
      </span>
      <TaskPromptReferenceEditor
        autoFocus={autoFocusInstructions}
        value={draft.instructions}
        onChange={(instructions) => onDraftChange({ instructions })}
        placeholder={t("task:workflowMoveInstructionsPlaceholder")}
        className={cn(
          "rounded-md border border-input bg-transparent focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50",
          instructionsRows === 3 && "min-h-20",
          isTouchSurface && "max-h-none overflow-visible text-base",
        )}
        promptSuggestions={{
          label: t("task:workflowMoveInstructions"),
          testId: "workflow-move-instructions",
          inline: isTouchSurface,
        }}
      />
    </div>
  );
}

function WorkflowMoreOptions({
  draft,
  onDraftChange,
  isTouchSurface,
}: Pick<WorkflowMoveOptionsFieldsProps, "draft" | "onDraftChange" | "isTouchSurface">) {
  const { t } = useTranslation();
  const resetContextId = useId();
  const skipStepPromptId = useId();
  const rowClass = isTouchSurface
    ? "flex items-center gap-2.5 min-h-11"
    : "flex items-start gap-2.5";
  const checkboxClass = cn(
    "shrink-0",
    isTouchSurface ? "after:-inset-x-3.5 after:-inset-y-3.5" : "mt-0.5",
  );
  const labelClass = cn(
    "cursor-pointer leading-snug",
    isTouchSurface && "flex min-h-11 min-w-0 flex-1 items-center",
  );
  const hintButtonClass = cn(
    "inline-flex shrink-0 cursor-pointer items-center justify-center rounded-sm text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
    isTouchSurface ? "size-11" : "mt-0.5 size-4",
  );
  const hasSelected = draft.resetContext || draft.skipStepPrompt;
  const open = Boolean(draft.moreOptionsOpen) || hasSelected;
  return (
    <div className="grid gap-3">
      <button
        type="button"
        className={cn(
          "inline-flex cursor-pointer items-center gap-1.5 self-start rounded-sm text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
          isTouchSurface && "min-h-11",
        )}
        aria-expanded={open}
        aria-controls={`${resetContextId}-more`}
        disabled={hasSelected}
        onClick={() => onDraftChange({ moreOptionsOpen: !draft.moreOptionsOpen })}
        data-testid="workflow-move-more-options"
      >
        <IconChevronRight
          aria-hidden="true"
          className={cn("size-3.5 transition-transform", open && "rotate-90")}
        />
        {t("task:workflowMoveMoreOptions")}
      </button>
      {open && (
        <div id={`${resetContextId}-more`} className="grid gap-3">
          <div className={rowClass}>
            <Checkbox
              className={checkboxClass}
              checked={draft.resetContext}
              onCheckedChange={(checked) => onDraftChange({ resetContext: checked === true })}
              id={resetContextId}
              data-testid="workflow-move-reset-context"
            />
            <label className={labelClass} htmlFor={resetContextId}>
              {t("task:workflowMoveResetContext")}
            </label>
          </div>
          <div className={rowClass}>
            <div
              className={cn(
                "flex min-w-0 flex-1 gap-2.5",
                isTouchSurface ? "items-center" : "items-start",
              )}
            >
              <Checkbox
                className={checkboxClass}
                checked={draft.skipStepPrompt}
                onCheckedChange={(checked) => onDraftChange({ skipStepPrompt: checked === true })}
                id={skipStepPromptId}
                data-testid="workflow-move-skip-step-prompt"
              />
              <label className={labelClass} htmlFor={skipStepPromptId}>
                {t("task:workflowMoveSkipStepPrompt")}
              </label>
            </div>
            <Tooltip>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  className={hintButtonClass}
                  aria-label={t("workflows:moreInformation")}
                  data-testid="workflow-move-skip-step-prompt-hint"
                >
                  <IconInfoCircle className="size-3.5" />
                </button>
              </TooltipTrigger>
              <TooltipContent side="top" className="max-w-xs leading-relaxed">
                {t("task:workflowMoveSkipStepPromptHint")}
              </TooltipContent>
            </Tooltip>
          </div>
        </div>
      )}
    </div>
  );
}

/**
 * Move fields own their typography because portaled menus do not share the
 * dialog/popover text baseline. Touch surfaces retain larger labels and targets.
 */
export function WorkflowMoveOptionsFields({
  draft,
  onDraftChange,
  isTouchSurface,
  instructionsRows = 4,
  autoFocusInstructions,
  taskId,
  previewState,
  moveError,
  onPickerOpenChange,
}: WorkflowMoveOptionsFieldsProps) {
  const liveStepAgent = previewState?.preview?.step_agent;
  const stepAgent = useKnownStepAgent(taskId, liveStepAgent);
  const showAgentPicker = Boolean(taskId && stepAgent?.mode === "choice");
  return (
    <div className={cn("grid min-w-0 gap-3 text-xs/relaxed", isTouchSurface && "text-sm/relaxed")}>
      {showAgentPicker && stepAgent && taskId && (
        <WorkflowStepAgentField
          taskId={taskId}
          stepAgent={stepAgent}
          draftValue={draft.stepAgentProfileId as WorkflowStepAgentDraftValue}
          onDraftValueChange={(value) => onDraftChange({ stepAgentProfileId: value })}
          isTouchSurface={isTouchSurface}
          rejected={draftedAgentRejected(draft, moveError)}
          onPickerOpenChange={onPickerOpenChange}
        />
      )}
      <WorkflowInstructionsField
        draft={draft}
        onDraftChange={onDraftChange}
        isTouchSurface={isTouchSurface}
        instructionsRows={instructionsRows}
        autoFocusInstructions={autoFocusInstructions}
      />
      <WorkflowMoreOptions
        draft={draft}
        onDraftChange={onDraftChange}
        isTouchSurface={isTouchSurface}
      />
    </div>
  );
}

/**
 * Result contract for move-options submits. Rejecting keeps the form open and
 * shows the reason in it; `false` keeps it open without a reason.
 */
export type WorkflowMoveOptionsSubmit = (
  options: WorkflowMoveEntryOptions | undefined,
  stepAgentProfileId?: string,
) => boolean | void | Promise<boolean | void>;

type WorkflowMoveOptionsFormProps = {
  previewTarget?: WorkflowMovePreviewTarget;
  isMoving: boolean;
  isTouchSurface: boolean;
  instructionsRows?: number;
  autoFocusInstructions?: boolean;
  onSubmit: WorkflowMoveOptionsSubmit;
  onCancel?: () => void;
  onPickerOpenChange?: (open: boolean) => void;
};

type WorkflowMoveOptionsStateProps = {
  onSubmit: WorkflowMoveOptionsSubmit;
  isMoving: boolean;
};

function useWorkflowMoveOptionsFormState({ onSubmit, isMoving }: WorkflowMoveOptionsStateProps) {
  const { draft, patchDraft, resetDraft } = useWorkflowMoveOptionsForm();
  const submission = useWorkflowMoveSubmit(isMoving, async () => {
    const payload = workflowMoveOptionsPayload(draft);
    const agentProfileId = draft.stepAgentProfileId;
    const result =
      agentProfileId !== undefined
        ? await onSubmit(payload, agentProfileId)
        : await onSubmit(payload);
    if (result !== false) resetDraft();
  });
  const editDraft = (patch: Partial<WorkflowMoveOptionsDraft>) => {
    if (editAnswersMoveError(patch, submission.error)) submission.clearError();
    patchDraft(patch);
  };
  return { draft, patchDraft: editDraft, ...submission };
}

function WorkflowMoveOptionsActions({
  busy,
  isTouchSurface,
  onCancel,
  onSubmit,
}: {
  busy: boolean;
  isTouchSurface: boolean;
  onCancel?: () => void;
  onSubmit: () => void;
}) {
  const { t } = useTranslation();
  const touchTargetClass = isTouchSurface ? "min-h-11" : "h-7";
  return (
    <div className={cn("flex gap-2", isTouchSurface ? "w-full" : "justify-end")}>
      {onCancel && !isTouchSurface && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          className={touchTargetClass}
          onClick={onCancel}
        >
          {t("common:cancel")}
        </Button>
      )}
      <Button
        type="button"
        size="sm"
        className={cn(touchTargetClass, isTouchSurface && "w-full text-base")}
        disabled={busy}
        onClick={onSubmit}
        data-testid="workflow-move-submit"
      >
        {busy ? t("task:moving") : t("task:workflowMoveApply")}
        {!isTouchSurface && (
          <kbd className="ml-1 self-center font-sans text-[10px] leading-none opacity-60">
            {workflowMoveShortcutLabel()}
          </kbd>
        )}
      </Button>
    </div>
  );
}

/**
 * Complete self-contained options form: fields plus the Move submit action.
 * A failed move keeps the draft and the form open so nothing the user typed is
 * lost.
 */
function WorkflowMoveOptionsPreviewedFields({
  previewTarget,
  draft,
  patchDraft,
  isTouchSurface,
  instructionsRows,
  autoFocusInstructions,
  moveError,
  onPickerOpenChange,
}: {
  previewTarget: WorkflowMovePreviewTarget;
  draft: WorkflowMoveOptionsDraft;
  patchDraft: (patch: Partial<WorkflowMoveOptionsDraft>) => void;
  isTouchSurface: boolean;
  instructionsRows?: number;
  autoFocusInstructions?: boolean;
  moveError: unknown;
  onPickerOpenChange?: (open: boolean) => void;
}) {
  const entryOptions = workflowMoveOptionsPayload(draft);
  const stepAgentProfileId = draft.stepAgentProfileId;
  const invalidationKey = useWorkflowMovePreviewRevision(
    previewTarget.taskId,
    previewTarget.workflowId,
    previewTarget.workflowStepId,
    stepAgentProfileId,
  );
  const previewState = useWorkflowMovePreview({
    taskId: previewTarget.taskId,
    workflowId: previewTarget.workflowId,
    workflowStepId: previewTarget.workflowStepId,
    entryOptions,
    stepAgentProfileId,
    enabled: true,
    invalidationKey,
  });
  useRefreshPreviewAfterMoveError(moveError, previewState.retry);
  const [pickerOpen, setPickerOpen] = useState(false);
  const pickerShown = Boolean(
    previewState.preview?.step_agent?.mode === "choice" ||
    pickerOpen ||
    draft.stepAgentProfileId !== undefined,
  );
  return (
    <>
      <WorkflowMoveOptionsFields
        draft={draft}
        onDraftChange={patchDraft}
        isTouchSurface={isTouchSurface}
        instructionsRows={instructionsRows}
        autoFocusInstructions={autoFocusInstructions}
        taskId={previewTarget.taskId}
        previewState={previewState}
        moveError={moveError}
        onPickerOpenChange={(open) => {
          setPickerOpen(open);
          onPickerOpenChange?.(open);
        }}
      />
      <WorkflowMovePreviewDisclosure
        state={previewState}
        isTouchSurface={isTouchSurface}
        omitAgentName={pickerShown}
      />
    </>
  );
}

/**
 * Complete self-contained options form: fields plus the Move submit action.
 * A failed move keeps the draft and the form open so nothing the user typed is
 * lost.
 */
export function WorkflowMoveOptionsForm({
  previewTarget,
  isMoving,
  isTouchSurface,
  instructionsRows,
  autoFocusInstructions,
  onSubmit,
  onCancel,
  onPickerOpenChange,
}: WorkflowMoveOptionsFormProps) {
  const { draft, patchDraft, busy, submit, onKeyDown, error } = useWorkflowMoveOptionsFormState({
    onSubmit,
    isMoving,
  });
  return (
    <div className="grid gap-3" onKeyDownCapture={onKeyDown}>
      {previewTarget ? (
        <WorkflowMoveOptionsPreviewedFields
          previewTarget={previewTarget}
          draft={draft}
          patchDraft={patchDraft}
          isTouchSurface={isTouchSurface}
          instructionsRows={instructionsRows}
          autoFocusInstructions={autoFocusInstructions}
          moveError={error}
          onPickerOpenChange={onPickerOpenChange}
        />
      ) : (
        <WorkflowMoveOptionsFields
          draft={draft}
          onDraftChange={patchDraft}
          isTouchSurface={isTouchSurface}
          instructionsRows={instructionsRows}
          autoFocusInstructions={autoFocusInstructions}
        />
      )}
      {!draftedAgentRejected(draft, error) && (
        <WorkflowMoveError error={error} isTouchSurface={isTouchSurface} />
      )}
      <WorkflowMoveOptionsActions
        busy={busy}
        isTouchSurface={isTouchSurface}
        onCancel={onCancel}
        onSubmit={() => void submit()}
      />
    </div>
  );
}

type WorkflowMoveOptionsProps = {
  focusReturnRef?: React.RefObject<HTMLElement | null>;
  previewTarget?: WorkflowMovePreviewTarget;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  targetStepName: string;
  autoFocusInstructions?: boolean;
  isMoving?: boolean;
  onSubmit: WorkflowMoveOptionsSubmit;
};

/** Fine-pointer Dialog wrapper around the shared form. */
export function WorkflowMoveDialog({
  previewTarget,
  focusReturnRef,
  open,
  onOpenChange,
  targetStepName,
  autoFocusInstructions,
  isMoving = false,
  onSubmit,
}: WorkflowMoveOptionsProps) {
  const { t } = useTranslation();
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        className="max-h-[calc(100dvh-2rem)] overflow-y-auto overscroll-contain sm:max-w-md"
        data-testid="workflow-move-options"
        onCloseAutoFocus={createFocusReturnHandler(focusReturnRef)}
        onEscapeKeyDown={keepMoveOpenForPromptSuggestions}
      >
        <DialogHeader>
          <DialogTitle>{t("task:workflowMoveOptionsTitle", { step: targetStepName })}</DialogTitle>
          <DialogDescription>{t("task:workflowMoveOptionsDescription")}</DialogDescription>
        </DialogHeader>
        <WorkflowMoveOptionsForm
          autoFocusInstructions={autoFocusInstructions}
          previewTarget={previewTarget}
          isMoving={isMoving}
          isTouchSurface={false}
          onSubmit={onSubmit}
          onCancel={() => onOpenChange(false)}
        />
      </DialogContent>
    </Dialog>
  );
}

/** Touch Drawer wrapper around the shared form. */
export function WorkflowMoveOptions({
  previewTarget,
  focusReturnRef,
  open,
  onOpenChange,
  targetStepName,
  autoFocusInstructions,
  isMoving = false,
  onSubmit,
}: WorkflowMoveOptionsProps) {
  const { t } = useTranslation();
  const usesTouchDrawer = useTouchDrawer();
  const descriptionId = useId();
  if (!usesTouchDrawer) return null;
  return (
    <Drawer open={open} onOpenChange={onOpenChange}>
      <DrawerContent
        className="!top-0 !bottom-auto !mt-0 !h-dvh !max-h-dvh min-h-0 overflow-hidden pb-[env(safe-area-inset-bottom,0px)]"
        onCloseAutoFocus={createFocusReturnHandler(focusReturnRef)}
        onEscapeKeyDown={keepMoveOpenForPromptSuggestions}
      >
        <DrawerHeader className="shrink-0 text-center">
          <DrawerTitle>{t("task:workflowMoveOptionsTitle", { step: targetStepName })}</DrawerTitle>
          <DrawerDescription id={descriptionId} className="sr-only">
            {t("task:workflowMoveOptionsDescription")}
          </DrawerDescription>
        </DrawerHeader>
        <div
          className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 pb-4"
          data-vaul-no-drag
          data-testid="workflow-move-options"
        >
          <WorkflowMoveOptionsForm
            autoFocusInstructions={autoFocusInstructions}
            previewTarget={previewTarget}
            isMoving={isMoving}
            isTouchSurface
            onSubmit={onSubmit}
          />
        </div>
      </DrawerContent>
    </Drawer>
  );
}
