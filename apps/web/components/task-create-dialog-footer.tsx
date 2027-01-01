/* eslint-disable max-lines -- footer keeps split-button and status projection together. */
"use client";

import { memo, useRef, useState } from "react";
import type { PointerEvent } from "react";
import type { AgentCompatState } from "@/components/task-create-dialog-types";
import {
  IconLoader2,
  IconFileInvoice,
  IconSend,
  IconChevronDown,
  IconPlus,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { DialogClose } from "@kandev/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { useTaskCreateDialogPopoverContainer } from "@/hooks/use-task-create-dialog-popover-container";
import { cn } from "@/lib/utils";
import { SHORTCUTS } from "@/lib/keyboard/constants";
import { KeyboardShortcutTooltip } from "@/components/keyboard-shortcut-tooltip";
import { useTranslation } from "react-i18next";

type UpdateButtonProps = {
  isCreatingTask: boolean;
  hasTitle: boolean;
  editDependenciesReady?: boolean;
  editCanonicalReady?: boolean;
  onUpdate: () => void;
};

function UpdateButton({
  isCreatingTask,
  hasTitle,
  editDependenciesReady,
  editCanonicalReady,
  onUpdate,
}: UpdateButtonProps) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="default"
      className="w-full cursor-pointer gap-1.5 max-md:min-h-11 md:w-auto"
      disabled={
        isCreatingTask ||
        !hasTitle ||
        editDependenciesReady === false ||
        editCanonicalReady === false
      }
      onClick={onUpdate}
    >
      {isCreatingTask ? (
        <>
          <IconLoader2 className="h-3.5 w-3.5 animate-spin" />
          {t("task:updating2")}
        </>
      ) : (
        t("task:update")
      )}
    </Button>
  );
}

type StartTaskSplitButtonProps = {
  isCreatingTask: boolean;
  disabled: boolean;
  altDisabled: boolean;
  startBlocked?: boolean;
  isEditMode: boolean;
  onAltAction: () => void;
  onPlanModeAction?: () => void;
  compactPhone?: boolean;
};

type StartTaskMobileOptionsProps = Pick<
  StartTaskSplitButtonProps,
  | "altDisabled"
  | "startBlocked"
  | "compactPhone"
  | "isEditMode"
  | "onAltAction"
  | "onPlanModeAction"
>;

function StartTaskMobileOptions({
  altDisabled,
  startBlocked = false,
  compactPhone,
  isEditMode,
  onAltAction,
  onPlanModeAction,
}: StartTaskMobileOptionsProps) {
  const { t } = useTranslation();
  if (compactPhone) return null;
  return (
    <>
      {onPlanModeAction && (
        <Button
          type="button"
          variant="outline"
          className="min-h-11 w-full cursor-pointer gap-1.5 md:hidden"
          disabled={altDisabled || startBlocked}
          onClick={onPlanModeAction}
          data-testid="mobile-plan-mode"
        >
          <IconFileInvoice className="h-3.5 w-3.5" />
          {t("task:planMode")}
        </Button>
      )}
      <Button
        type="button"
        variant="outline"
        className="min-h-11 w-full cursor-pointer gap-1.5 md:hidden"
        disabled={altDisabled}
        onClick={onAltAction}
        data-testid="mobile-create-without-agent"
      >
        <IconPlus className="h-3.5 w-3.5" />
        {isEditMode ? t("task:updateTask") : t("task:createOnly")}
      </Button>
    </>
  );
}

function StartTaskOverflowOptions({
  disabled,
  startBlocked = false,
  isEditMode,
  onAltAction,
  onPlanModeAction,
  compactPhone,
}: Pick<
  StartTaskSplitButtonProps,
  "disabled" | "startBlocked" | "isEditMode" | "onAltAction" | "onPlanModeAction" | "compactPhone"
>) {
  const { t } = useTranslation();
  const portalContainer = useTaskCreateDialogPopoverContainer();
  const [optionsOpen, setOptionsOpen] = useState(false);
  const pointerActivationRef = useRef(false);
  const handleTriggerPointerDown = (event: PointerEvent) => {
    if (!compactPhone || event.button !== 0 || event.ctrlKey) return;
    pointerActivationRef.current = true;
    event.preventDefault();
  };
  const handleTriggerClick = () => {
    if (!pointerActivationRef.current) return;
    pointerActivationRef.current = false;
    window.setTimeout(() => setOptionsOpen((open) => !open), 0);
  };

  return (
    <DropdownMenu modal={false} open={optionsOpen} onOpenChange={setOptionsOpen}>
      <DropdownMenuTrigger
        asChild
        onPointerDown={handleTriggerPointerDown}
        onPointerCancel={() => {
          pointerActivationRef.current = false;
        }}
        onClick={handleTriggerClick}
      >
        <Button
          type="button"
          variant="default"
          aria-label={t("kanban:moreOptions")}
          className={
            compactPhone
              ? "ml-1 flex size-11 flex-none cursor-pointer items-center justify-center p-0"
              : "-ml-px hidden h-full cursor-pointer rounded-l-none border-l border-primary-foreground/20 px-2 md:flex"
          }
          disabled={disabled}
          data-testid="submit-start-agent-chevron"
        >
          <IconChevronDown className="h-3.5 w-3.5" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        className="w-auto min-w-max"
        portalContainer={portalContainer}
      >
        {onPlanModeAction && (
          <DropdownMenuItem
            onClick={startBlocked ? undefined : onPlanModeAction}
            disabled={startBlocked}
            className={cn(
              "cursor-pointer whitespace-nowrap focus:bg-muted/80 hover:bg-muted/80",
              compactPhone && "min-h-11",
            )}
            data-testid="submit-plan-mode"
          >
            <IconFileInvoice className="h-3.5 w-3.5 mr-1.5" />
            {t("task:startTaskInPlanMode")}
          </DropdownMenuItem>
        )}
        <DropdownMenuItem
          onClick={onAltAction}
          className={cn(
            "cursor-pointer whitespace-nowrap focus:bg-muted/80 hover:bg-muted/80",
            compactPhone && "min-h-11",
          )}
          data-testid="submit-create-without-agent"
        >
          <IconPlus className="h-3.5 w-3.5 mr-1.5" />
          {isEditMode ? t("task:updateTask") : t("task:createWithoutStartingAgent")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function StartTaskSplitButton({
  isCreatingTask,
  disabled,
  altDisabled,
  startBlocked = false,
  isEditMode,
  onAltAction,
  onPlanModeAction,
  compactPhone,
}: StartTaskSplitButtonProps) {
  const { t } = useTranslation();

  return (
    <div
      className={
        compactPhone
          ? "flex min-w-0 flex-1 items-center"
          : "flex w-full flex-col gap-2 md:w-auto md:gap-0"
      }
    >
      <div
        className={compactPhone ? "flex min-w-0 flex-1" : "flex w-full md:inline-flex md:w-auto"}
      >
        <Button
          type="submit"
          variant="default"
          className={`min-w-0 flex-1 cursor-pointer gap-1.5 max-md:min-h-11 ${compactPhone ? "" : "md:rounded-r-none md:border-r-0"}`}
          disabled={disabled}
          data-testid="submit-start-agent"
        >
          {isCreatingTask ? (
            <IconLoader2 className="h-3.5 w-3.5 animate-spin" />
          ) : (
            <IconSend className="h-3.5 w-3.5" />
          )}
          {isCreatingTask ? t("task:starting") : t("task:startTask")}
        </Button>
        <StartTaskOverflowOptions
          disabled={disabled && !(startBlocked && !altDisabled)}
          startBlocked={startBlocked}
          isEditMode={isEditMode}
          onAltAction={onAltAction}
          onPlanModeAction={onPlanModeAction}
          compactPhone={compactPhone}
        />
      </div>
      <StartTaskMobileOptions
        altDisabled={altDisabled}
        startBlocked={startBlocked}
        compactPhone={compactPhone}
        isEditMode={isEditMode}
        onAltAction={onAltAction}
        onPlanModeAction={onPlanModeAction}
      />
    </div>
  );
}

type DefaultSubmitButtonProps = {
  isCreatingSession: boolean;
  isCreatingTask: boolean;
  isSessionMode: boolean;
  isCreateMode: boolean;
  isEditMode: boolean;
  hasDescription: boolean;
  disabled: boolean;
};

function DefaultSubmitButton({
  isCreatingSession,
  isCreatingTask,
  isSessionMode,
  isCreateMode,
  isEditMode,
  hasDescription,
  disabled,
}: DefaultSubmitButtonProps) {
  const { t } = useTranslation();
  const planModeStyle =
    isCreateMode && !hasDescription
      ? "bg-blue-600 text-white hover:bg-blue-700 hover:text-white"
      : "";

  return (
    <Button
      type="submit"
      variant="default"
      className={`w-full cursor-pointer gap-1.5 max-md:min-h-11 md:w-auto ${planModeStyle}`}
      disabled={
        disabled || isCreatingSession || isCreatingTask || (isSessionMode ? !hasDescription : false)
      }
    >
      {(() => {
        if (isCreatingSession || isCreatingTask) {
          return (
            <>
              <IconLoader2 className="h-3.5 w-3.5 animate-spin" />
              {isEditMode ? t("task:updating2") : t("task:starting")}
            </>
          );
        }
        if (isSessionMode) return t("task:createSession");
        if (isCreateMode) {
          return (
            <>
              <IconFileInvoice className="h-3.5 w-3.5" />
              {t("task:startPlanMode")}
            </>
          );
        }
        return t("task:updateTask");
      })()}
    </Button>
  );
}

export type TaskCreateDialogFooterProps = {
  isSessionMode: boolean;
  isCreateMode: boolean;
  isEditMode: boolean;
  autoTitle?: boolean;
  isTaskStarted: boolean;
  isCreatingSession: boolean;
  isCreatingTask: boolean;
  hasTitle: boolean;
  hasDescription: boolean;
  hasRepositorySelection: boolean;
  /**
   * True when every selected repo has a base branch picked (and the URL flow's
   * branch, if active). Was previously `branch: string` for the single-repo
   * primary; now aggregated upstream because each row has its own branch.
   */
  hasAllBranches: boolean;
  agentProfileId: string;
  workspaceId: string | null;
  effectiveWorkflowId: string | null;
  executorHint: string | null;
  executorSourceNotice?: string | null;
  compactPhone?: boolean;
  isMobileViewport?: boolean;
  noCompatibleAgent: boolean;
  agentCompatState: AgentCompatState;
  selectedAgentProfileName: string | null;
  executorProfileName: string | null;
  onCancel: () => void;
  onUpdateWithoutAgent: () => void;
  onCreateWithoutAgent: () => void;
  onCreateWithPlanMode?: () => void;
  /**
   * Externally-supplied reason that the submit buttons are disabled (e.g. an
   * async bootstrap step from a feature wrapper hasn't finished yet). When set,
   * every submit variant is disabled and the tooltip shows this string instead
   * of the usual missing-field reason.
   */
  submitBlockedReason?: string | null;
  /** Blocks starting an agent while keeping save-without-starting available. */
  startBlockedReason?: string | null;
  /** Edit-mode dependency projection and candidate list have loaded. */
  editDependenciesReady?: boolean;
  /** Edit-mode canonical task record is accepted and current. */
  editCanonicalReady?: boolean;
};

function isMissingWorkflowCtx(
  isCreateMode: boolean,
  workspaceId: string | null,
  effectiveWorkflowId: string | null,
) {
  return isCreateMode && (!workspaceId || !effectiveWorkflowId);
}

function computeBaseDisabled(props: TaskCreateDialogFooterProps) {
  const missingCtx = isMissingWorkflowCtx(
    props.isCreateMode,
    props.workspaceId,
    props.effectiveWorkflowId,
  );
  return (
    props.isCreatingTask ||
    (!props.autoTitle && !props.hasTitle) ||
    (props.autoTitle && !props.hasDescription) ||
    !props.hasRepositorySelection ||
    !props.hasAllBranches ||
    missingCtx ||
    props.noCompatibleAgent ||
    (props.isEditMode && props.editDependenciesReady === false) ||
    (props.isEditMode && props.editCanonicalReady === false)
  );
}

export type ButtonKind = "update" | "start-task" | "default";

// Catalog keys, not copy. `computeDisabledReason` is a pure helper with no
// access to `t`, so it returns the key and the component resolves it at render
// (the repo-wide pattern for module-scope tables). Keeping these as keys also
// preserves the identity comparisons in the unit tests.
export const REASON_TITLE = "task:reasonAddTaskTitle";
export const REASON_PROMPT = "task:reasonAddTaskPrompt";
export const REASON_REPO = "task:reasonSelectRepository";
export const REASON_BRANCH = "task:reasonSelectBranch";
export const REASON_WORKSPACE = "task:reasonSelectWorkspace";
export const REASON_WORKFLOW = "task:reasonSelectWorkflow";
export const REASON_AGENT = "task:reasonSelectAgent";
export const REASON_DESCRIPTION = "task:reasonAddSessionDescription";
export const REASON_NO_COMPATIBLE_AGENT = "task:noCompatibleAgentProfileFor";
export const REASON_SELECTED_AGENT_INCOMPATIBLE = "task:selectedAgentNotConfiguredFor";
export const REASON_SELECTED_AGENT_UNAVAILABLE = "task:selectedAgentProfileUnavailable";
export const REASON_LOADING_DEPENDENCIES = "task:loadingDependencies";
export const REASON_LOADING_FULL_TASK = "task:loadingFullTaskDetails";

/**
 * Resolve what `computeDisabledReason` returned. Reasons this component owns are
 * catalog keys; `submitBlockedReason` is human text supplied by the caller and
 * passes through untouched.
 */
export function resolveDisabledReason(
  t: (key: string, options?: Record<string, unknown>) => string,
  reason: string | null | undefined,
  executorProfileName: string | null,
  agentProfileName: string | null = null,
): string | undefined {
  if (!reason) return undefined;
  if (!reason.startsWith("task:")) return reason;
  return t(reason, {
    target: executorProfileName ? `“${executorProfileName}”` : t("task:thisExecutor"),
    agent: agentProfileName ?? t("task:selectedAgentProfileFallback"),
  });
}

/** The compatibility reason must name what the agent column shows. */
function compatReason(props: TaskCreateDialogFooterProps): string | null {
  if (props.agentCompatState === "selected-incompatible") {
    return REASON_SELECTED_AGENT_INCOMPATIBLE;
  }
  if (props.agentCompatState === "selected-unavailable") {
    return REASON_SELECTED_AGENT_UNAVAILABLE;
  }
  if (props.noCompatibleAgent) return REASON_NO_COMPATIBLE_AGENT;
  return null;
}

// eslint-disable-next-line complexity -- the dialog reports the first blocking field in one ordered contract.
function baseReason(props: TaskCreateDialogFooterProps): string | null {
  if (props.autoTitle && !props.hasDescription) return REASON_PROMPT;
  if (!props.autoTitle && !props.hasTitle) return REASON_TITLE;
  if (!props.hasRepositorySelection) return REASON_REPO;
  if (!props.hasAllBranches) return REASON_BRANCH;
  if (props.isCreateMode && !props.workspaceId) return REASON_WORKSPACE;
  if (props.isCreateMode && !props.effectiveWorkflowId) return REASON_WORKFLOW;
  const compat = compatReason(props);
  if (compat) return compat;
  if (props.isEditMode && props.editCanonicalReady === false) {
    return REASON_LOADING_FULL_TASK;
  }
  if (props.isEditMode && props.editDependenciesReady === false) {
    return REASON_LOADING_DEPENDENCIES;
  }
  return null;
}

function sessionDefaultReason(props: TaskCreateDialogFooterProps): string | null {
  const compat = compatReason(props);
  if (compat) return compat;
  if (!props.agentProfileId) return REASON_AGENT;
  if (!props.hasDescription) return REASON_DESCRIPTION;
  return null;
}

export // eslint-disable-next-line complexity -- ordered submit blocking contract.
function computeDisabledReason(
  props: TaskCreateDialogFooterProps,
  kind: ButtonKind,
): string | null {
  if (props.isCreatingTask) return null;
  if (props.submitBlockedReason) return props.submitBlockedReason;
  if (kind === "start-task" && props.startBlockedReason) {
    const baseBlocked = baseReason(props);
    if (baseBlocked) return baseBlocked;
    return props.startBlockedReason;
  }
  if (kind === "update") {
    if (props.isEditMode && props.editCanonicalReady === false) {
      return REASON_LOADING_FULL_TASK;
    }
    if (props.isEditMode && props.editDependenciesReady === false) {
      return REASON_LOADING_DEPENDENCIES;
    }
    return props.hasTitle ? null : REASON_TITLE;
  }
  if (kind === "default" && props.isSessionMode) return sessionDefaultReason(props);
  const base = baseReason(props);
  if (base) return base;
  if (kind === "start-task" && !props.agentProfileId) return REASON_AGENT;
  return null;
}

function resolveButtonKind(props: TaskCreateDialogFooterProps, showStartTask: boolean): ButtonKind {
  if (props.isTaskStarted) return "update";
  if (showStartTask) return "start-task";
  return "default";
}

function computeFooterState(props: TaskCreateDialogFooterProps) {
  const showStartTask =
    (props.isCreateMode && props.hasDescription) ||
    Boolean(props.isEditMode && props.agentProfileId);
  const blocked = Boolean(props.submitBlockedReason);
  const startBlocked = Boolean(props.startBlockedReason);
  const altDisabled = computeBaseDisabled(props) || blocked;
  const splitDisabled = altDisabled || startBlocked || !props.agentProfileId;
  // Session mode previously only gated on missing agent — it ignored
  // noCompatibleAgent, so a user who switched executor after picking an
  // agent could still submit a known-incompatible combination. The reason
  // text already surfaces REASON_NO_COMPATIBLE_AGENT in this branch (see
  // sessionDefaultReason), so the disable gate needs to match.
  const sessionDisabled = !props.agentProfileId || props.noCompatibleAgent;
  const defaultDisabled =
    (props.isSessionMode ? sessionDisabled : altDisabled) || blocked || startBlocked;

  const disabledReason = computeDisabledReason(props, resolveButtonKind(props, showStartTask));

  return { showStartTask, splitDisabled, altDisabled, defaultDisabled, disabledReason };
}

export function isNativeSubmitDisabled(props: TaskCreateDialogFooterProps): boolean {
  const { showStartTask, splitDisabled, defaultDisabled } = computeFooterState(props);
  if (props.isTaskStarted) {
    return (
      props.isCreatingTask ||
      !props.hasTitle ||
      (props.isEditMode && props.editDependenciesReady === false) ||
      (props.isEditMode && props.editCanonicalReady === false)
    );
  }
  return showStartTask ? splitDisabled : defaultDisabled;
}

type SubmitActionProps = {
  props: TaskCreateDialogFooterProps;
  showStartTask: boolean;
  splitDisabled: boolean;
  altDisabled: boolean;
  defaultDisabled: boolean;
};

function SubmitAction({
  props,
  showStartTask,
  splitDisabled,
  altDisabled,
  defaultDisabled,
}: SubmitActionProps) {
  if (props.isTaskStarted) {
    return (
      <UpdateButton
        isCreatingTask={props.isCreatingTask}
        hasTitle={props.hasTitle}
        editDependenciesReady={props.editDependenciesReady}
        editCanonicalReady={props.editCanonicalReady}
        onUpdate={props.onUpdateWithoutAgent}
      />
    );
  }
  if (showStartTask) {
    return (
      <StartTaskSplitButton
        isCreatingTask={props.isCreatingTask}
        disabled={splitDisabled}
        altDisabled={altDisabled}
        startBlocked={Boolean(props.startBlockedReason)}
        isEditMode={props.isEditMode}
        onAltAction={props.isEditMode ? props.onUpdateWithoutAgent : props.onCreateWithoutAgent}
        onPlanModeAction={props.onCreateWithPlanMode}
        compactPhone={props.compactPhone}
      />
    );
  }
  return (
    <DefaultSubmitButton
      isCreatingSession={props.isCreatingSession}
      isCreatingTask={props.isCreatingTask}
      isSessionMode={props.isSessionMode}
      isCreateMode={props.isCreateMode}
      isEditMode={props.isEditMode}
      hasDescription={props.hasDescription}
      disabled={defaultDisabled}
    />
  );
}

export const TaskCreateDialogFooter = memo(function TaskCreateDialogFooter(
  props: TaskCreateDialogFooterProps,
) {
  const { t } = useTranslation();
  const {
    isCreatingSession,
    isCreatingTask,
    onCancel,
    compactPhone,
    isMobileViewport = false,
  } = props;
  const { showStartTask, splitDisabled, altDisabled, defaultDisabled, disabledReason } =
    computeFooterState(props);
  const disabledDescription = resolveDisabledReason(
    t,
    disabledReason,
    props.executorProfileName,
    props.selectedAgentProfileName,
  );

  return (
    <>
      {isMobileViewport && disabledDescription && (
        <p
          className={`w-full text-xs ${props.submitBlockedReason || props.startBlockedReason ? "text-destructive" : "text-muted-foreground"}`}
          data-testid="task-create-disabled-reason"
        >
          {disabledDescription}
        </p>
      )}
      <div className={compactPhone ? "flex min-w-0 w-full items-center gap-2" : "contents"}>
        <DialogClose asChild>
          <Button
            type="button"
            variant="outline"
            onClick={onCancel}
            disabled={isCreatingSession || isCreatingTask}
            className={`cursor-pointer max-md:min-h-11 md:w-auto ${compactPhone ? "w-auto shrink-0 px-3" : "w-full"}`}
            data-testid="submit-cancel"
          >
            {t("common:cancel")}
          </Button>
        </DialogClose>
        <KeyboardShortcutTooltip
          shortcut={SHORTCUTS.SUBMIT}
          description={disabledDescription}
          enabled={!isMobileViewport || Boolean(disabledDescription)}
          showShortcut={!isMobileViewport}
        >
          <span
            className={compactPhone ? "inline-flex min-w-0 flex-1" : "inline-flex w-full md:w-auto"}
            data-testid="submit-start-agent-wrapper"
          >
            <SubmitAction
              props={props}
              showStartTask={showStartTask}
              splitDisabled={splitDisabled}
              altDisabled={altDisabled}
              defaultDisabled={defaultDisabled}
            />
          </span>
        </KeyboardShortcutTooltip>
      </div>
    </>
  );
});
