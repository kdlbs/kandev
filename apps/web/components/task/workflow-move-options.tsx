"use client";

import { useCallback, useId, useState, type ReactNode } from "react";
import { IconInfoCircle } from "@tabler/icons-react";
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
import type {
  WorkflowMoveEntryOptions,
  WorkflowMovePreviewDefaults,
} from "@/lib/api/domains/kanban-api";
import type { WorkflowMovePreviewState } from "@/hooks/domains/kanban/use-workflow-move-preview";

import { useWorkflowMoveSubmit, workflowMoveShortcutLabel } from "./use-workflow-move-submit";
import { keepMoveOpenForPromptSuggestions } from "./workflow-move-surface";
import {
  EMPTY_STEP_SETTINGS,
  stepSettingsPayload,
  type WorkflowMoveStepSettingsDraft,
} from "./workflow-move-step-settings-model";
import {
  useWorkflowMovePreviewForTarget,
  type WorkflowMovePreviewTarget,
} from "./workflow-move-preview-footer";
import { WorkflowMovePreviewDisclosure } from "./workflow-move-preview";
import { WorkflowMoveStepSettings } from "./workflow-move-step-settings";

export type WorkflowMoveOptionsDraft = {
  resetContext: boolean;
  instructions: string;
  skipStepPrompt: boolean;
  stepSettings?: WorkflowMoveStepSettingsDraft;
};

const EMPTY_DRAFT: WorkflowMoveOptionsDraft = {
  resetContext: false,
  instructions: "",
  skipStepPrompt: false,
  stepSettings: EMPTY_STEP_SETTINGS,
};

export function workflowMoveOptionsPayload(
  draft: WorkflowMoveOptionsDraft,
): WorkflowMoveEntryOptions | undefined {
  const payload: WorkflowMoveEntryOptions = draft.stepSettings
    ? stepSettingsPayload(draft.stepSettings)
    : {};
  if (draft.resetContext) payload.reset_context = true;
  if (draft.skipStepPrompt) payload.skip_step_prompt = true;
  if (draft.instructions.trim()) payload.instructions = draft.instructions.trim();
  return Object.keys(payload).length > 0 ? payload : undefined;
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

/** Task and predicted defaults that scope the one-off step settings. */
export type WorkflowMoveStepSettingsContext = {
  taskId: string;
  defaults?: WorkflowMovePreviewDefaults;
  pending: boolean;
  /** The task has no session, so the entry is a first start. */
  sessionless?: boolean;
};

type WorkflowMoveOptionsFieldsProps = {
  draft: WorkflowMoveOptionsDraft;
  stepSettingsContext?: WorkflowMoveStepSettingsContext;
  onDraftChange: (patch: Partial<WorkflowMoveOptionsDraft>) => void;
  isTouchSurface: boolean;
  instructionsRows?: number;
  autoFocusInstructions?: boolean;
};

/**
 * Move fields own their typography because portaled menus do not share the
 * dialog/popover text baseline. Touch surfaces retain larger labels and targets.
 */
export function WorkflowMoveOptionsFields({
  draft,
  stepSettingsContext,
  onDraftChange,
  isTouchSurface,
  instructionsRows = 4,
  autoFocusInstructions,
}: WorkflowMoveOptionsFieldsProps) {
  const { t } = useTranslation();
  const resetContextId = useId();
  const skipStepPromptId = useId();
  const rowClass = isTouchSurface
    ? "flex items-center gap-2.5 min-h-11"
    : "flex items-start gap-2.5";
  const checkboxClass = cn("shrink-0", !isTouchSurface && "mt-0.5");
  const hintButtonClass = cn(
    "inline-flex shrink-0 cursor-pointer items-center justify-center rounded-sm text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
    isTouchSurface ? "size-11" : "mt-0.5 size-4",
  );
  return (
    <div className={cn("grid min-w-0 gap-3 text-xs/relaxed", isTouchSurface && "text-sm/relaxed")}>
      <div className={rowClass}>
        <Checkbox
          className={checkboxClass}
          checked={draft.resetContext}
          onCheckedChange={(checked) => onDraftChange({ resetContext: checked === true })}
          id={resetContextId}
          data-testid="workflow-move-reset-context"
        />
        <label className="cursor-pointer leading-snug" htmlFor={resetContextId}>
          {t("task:workflowMoveResetContext")}
        </label>
      </div>
      <div className={rowClass}>
        <div className="flex min-w-0 flex-1 items-start gap-2.5">
          <Checkbox
            className={checkboxClass}
            checked={draft.skipStepPrompt}
            onCheckedChange={(checked) => onDraftChange({ skipStepPrompt: checked === true })}
            id={skipStepPromptId}
            data-testid="workflow-move-skip-step-prompt"
          />
          <label className="cursor-pointer leading-snug" htmlFor={skipStepPromptId}>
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
      <div className="grid min-w-0 gap-1.5">
        <span className="font-medium">{t("task:workflowMoveInstructions")}</span>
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
      {stepSettingsContext && (
        <WorkflowMoveStepSettings
          taskId={stepSettingsContext.taskId}
          defaults={stepSettingsContext.defaults}
          pending={stepSettingsContext.pending}
          sessionless={stepSettingsContext.sessionless}
          settings={draft.stepSettings ?? EMPTY_STEP_SETTINGS}
          onChange={(patch) =>
            onDraftChange({
              stepSettings: { ...(draft.stepSettings ?? EMPTY_STEP_SETTINGS), ...patch },
            })
          }
          isTouchSurface={isTouchSurface}
        />
      )}
    </div>
  );
}

/** Step settings need a task; the preview supplies each control's default. */
export function workflowMoveStepSettingsContext(
  taskId: string | null | undefined,
  state: Pick<WorkflowMovePreviewState, "status" | "preview">,
): WorkflowMoveStepSettingsContext | undefined {
  if (!taskId) return undefined;
  return {
    taskId,
    defaults: state.preview?.defaults,
    pending: state.status !== "success",
    sessionless: state.status === "success" && !state.preview?.source_session_id,
  };
}

/** Result contract for move-options submits: `false` keeps the form open. */
export type WorkflowMoveOptionsSubmit = (
  options: WorkflowMoveEntryOptions | undefined,
) => boolean | void | Promise<boolean | void>;

type WorkflowMoveOptionsFormProps = {
  previewTarget?: WorkflowMovePreviewTarget;
  isMoving: boolean;
  isTouchSurface: boolean;
  instructionsRows?: number;
  autoFocusInstructions?: boolean;
  onSubmit: WorkflowMoveOptionsSubmit;
  onCancel?: () => void;
};

type WorkflowMoveOptionsStateProps = {
  onSubmit: WorkflowMoveOptionsSubmit;
  isMoving: boolean;
};

function useWorkflowMoveOptionsFormState({ onSubmit, isMoving }: WorkflowMoveOptionsStateProps) {
  const { draft, patchDraft, resetDraft } = useWorkflowMoveOptionsForm();
  const submission = useWorkflowMoveSubmit(isMoving, async () => {
    const result = await onSubmit(workflowMoveOptionsPayload(draft));
    if (result !== false) resetDraft();
  });
  return { draft, patchDraft, ...submission };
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
    <div className="flex justify-end gap-2">
      {onCancel && (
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
        className={touchTargetClass}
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
 * A submit that resolves to `false` (failed move) keeps the draft and the
 * form open so nothing the user typed is lost.
 */
export function WorkflowMoveOptionsForm({
  previewTarget,
  isMoving,
  isTouchSurface,
  instructionsRows,
  autoFocusInstructions,
  onSubmit,
  onCancel,
}: WorkflowMoveOptionsFormProps) {
  const { draft, patchDraft, busy, submit, onKeyDown } = useWorkflowMoveOptionsFormState({
    onSubmit,
    isMoving,
  });
  const layout = (stepSettingsContext?: WorkflowMoveStepSettingsContext, preview?: ReactNode) => (
    <div className="grid gap-4" onKeyDownCapture={onKeyDown}>
      <WorkflowMoveOptionsFields
        draft={draft}
        stepSettingsContext={stepSettingsContext}
        onDraftChange={patchDraft}
        isTouchSurface={isTouchSurface}
        instructionsRows={instructionsRows}
        autoFocusInstructions={autoFocusInstructions}
      />
      <WorkflowMoveOptionsActions
        busy={busy}
        isTouchSurface={isTouchSurface}
        onCancel={onCancel}
        onSubmit={() => void submit()}
      />
      {preview}
    </div>
  );
  if (!previewTarget) return layout();
  return (
    <PreviewedMoveOptions
      target={previewTarget}
      entryOptions={workflowMoveOptionsPayload(draft)}
      isTouchSurface={isTouchSurface}
      render={layout}
    />
  );
}

/** Live preview for a known target; its recipient scopes the step settings. */
function PreviewedMoveOptions({
  target,
  entryOptions,
  isTouchSurface,
  render,
}: {
  target: WorkflowMovePreviewTarget;
  entryOptions?: WorkflowMoveEntryOptions;
  isTouchSurface: boolean;
  render: (stepSettingsContext?: WorkflowMoveStepSettingsContext, preview?: ReactNode) => ReactNode;
}) {
  const state = useWorkflowMovePreviewForTarget(target, entryOptions);
  return render(
    workflowMoveStepSettingsContext(target.taskId, state),
    <WorkflowMovePreviewDisclosure state={state} isTouchSurface={isTouchSurface} />,
  );
}

type WorkflowMoveOptionsProps = {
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
  open,
  onOpenChange,
  targetStepName,
  autoFocusInstructions,
  isMoving = false,
  onSubmit,
}: WorkflowMoveOptionsProps) {
  const { t } = useTranslation();
  const usesTouchDrawer = useTouchDrawer();
  if (!usesTouchDrawer) return null;
  return (
    <Drawer open={open} onOpenChange={onOpenChange}>
      <DrawerContent
        className="!top-0 !bottom-auto !mt-0 !h-dvh !max-h-dvh min-h-0 overflow-hidden pb-[env(safe-area-inset-bottom,0px)]"
        onEscapeKeyDown={keepMoveOpenForPromptSuggestions}
      >
        <DrawerHeader className="shrink-0 text-left">
          <DrawerTitle>{t("task:workflowMoveOptionsTitle", { step: targetStepName })}</DrawerTitle>
          <DrawerDescription>{t("task:workflowMoveOptionsDescription")}</DrawerDescription>
        </DrawerHeader>
        <div
          className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4"
          data-vaul-no-drag
          data-testid="workflow-move-options"
        >
          <WorkflowMoveOptionsForm
            autoFocusInstructions={autoFocusInstructions}
            previewTarget={previewTarget}
            isMoving={isMoving}
            isTouchSurface
            onSubmit={onSubmit}
            onCancel={() => onOpenChange(false)}
          />
        </div>
      </DrawerContent>
    </Drawer>
  );
}
