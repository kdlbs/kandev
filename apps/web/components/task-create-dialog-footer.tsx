"use client";

import { memo, useId, useRef, useState } from "react";
import type { PointerEvent } from "react";
import { cn } from "@/lib/utils";
import {
  computeFooterState,
  resolveDisabledReason,
  REASON_PROVIDER,
  REASON_BRANCH_ERROR,
  REASON_TITLE,
  REASON_PROMPT,
  type TaskCreateDialogFooterProps,
} from "./task-create-dialog-footer-state";
import {
  IconAlertCircle,
  IconArrowUp,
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
import { SHORTCUTS } from "@/lib/keyboard/constants";
import { KeyboardShortcutTooltip } from "@/components/keyboard-shortcut-tooltip";
import { useTranslation } from "react-i18next";
import { TaskCreateDialogSupportingNotice } from "@/components/task-create-dialog-supporting-notice";

export {
  isNativeSubmitDisabled,
  type TaskCreateDialogFooterProps,
} from "./task-create-dialog-footer-state";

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
      className="phone-action w-full cursor-pointer gap-1.5 md:w-auto"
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
  reasonId?: string;
  isCreatingTask: boolean;
  disabled: boolean;
  isEditMode: boolean;
  onAltAction: () => void;
  onPlanModeAction?: () => void;
  compactPhone?: boolean;
};

type StartTaskMobileOptionsProps = Pick<
  StartTaskSplitButtonProps,
  "isEditMode" | "onAltAction" | "onPlanModeAction"
> & { altDisabled: boolean };

function StartTaskMobileOptions({
  altDisabled,
  isEditMode,
  onAltAction,
  onPlanModeAction,
}: StartTaskMobileOptionsProps) {
  const { t } = useTranslation();
  return (
    <div className={isEditMode ? "contents" : "flex flex-wrap gap-2 md:hidden"}>
      {onPlanModeAction && (
        <Button
          type="button"
          variant="outline"
          className={cn(
            "phone-action cursor-pointer gap-1.5 md:hidden",
            isEditMode ? "w-full" : "flex-1",
          )}
          disabled={altDisabled}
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
        className={cn(
          "phone-action cursor-pointer gap-1.5 md:hidden",
          isEditMode ? "w-full" : "flex-1",
        )}
        disabled={altDisabled}
        onClick={onAltAction}
        data-testid="mobile-create-without-agent"
      >
        <IconPlus className="h-3.5 w-3.5" />
        {isEditMode ? t("task:updateTask") : t("task:createOnly")}
      </Button>
    </div>
  );
}

function StartTaskOverflowOptions({
  disabled,
  isEditMode,
  onAltAction,
  onPlanModeAction,
  compactPhone,
}: Pick<
  StartTaskSplitButtonProps,
  "disabled" | "isEditMode" | "onAltAction" | "onPlanModeAction" | "compactPhone"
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
              ? "phone-action ml-1 flex h-11 w-11 flex-none cursor-pointer items-center justify-center border-l border-primary-foreground/20 p-0"
              : "-ml-px hidden h-auto cursor-pointer rounded-l-none border-l border-primary-foreground/20 px-2 md:flex"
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
            onClick={onPlanModeAction}
            className="cursor-pointer whitespace-nowrap focus:bg-muted/80 hover:bg-muted/80"
            data-testid="submit-plan-mode"
          >
            <IconFileInvoice className="h-3.5 w-3.5 mr-1.5" />
            {t("task:startTaskInPlanMode")}
          </DropdownMenuItem>
        )}
        <DropdownMenuItem
          onClick={onAltAction}
          className="cursor-pointer whitespace-nowrap focus:bg-muted/80 hover:bg-muted/80"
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
  reasonId,
  isCreatingTask,
  disabled,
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
          : "flex w-full md:inline-flex md:w-auto md:self-start"
      }
    >
      <Button
        type="submit"
        aria-describedby={reasonId}
        variant="default"
        className="phone-action min-w-0 flex-1 cursor-pointer gap-1.5 max-md:whitespace-normal md:rounded-r-none md:border-r-0"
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
        disabled={disabled}
        isEditMode={isEditMode}
        onAltAction={onAltAction}
        onPlanModeAction={onPlanModeAction}
        compactPhone={compactPhone}
      />
    </div>
  );
}

type DefaultSubmitButtonProps = {
  reasonId?: string;
  isCreatingSession: boolean;
  isCreatingTask: boolean;
  isSessionMode: boolean;
  isCreateMode: boolean;
  isEditMode: boolean;
  hasDescription: boolean;
  disabled: boolean;
};

function DefaultSubmitButton({
  reasonId,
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
      ? "bg-blue-600 md:border-blue-500 text-white hover:bg-blue-700 hover:text-white"
      : "";

  return (
    <Button
      type="submit"
      aria-describedby={reasonId}
      variant="default"
      className={`phone-action w-full cursor-pointer gap-1.5 max-md:whitespace-normal md:w-auto ${planModeStyle}`}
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

type SubmitActionProps = {
  reasonId?: string;
  props: TaskCreateDialogFooterProps;
  showStartTask: boolean;
  splitDisabled: boolean;
  defaultDisabled: boolean;
};

function SubmitAction({
  reasonId,
  props,
  showStartTask,
  splitDisabled,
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
        reasonId={reasonId}
        isCreatingTask={props.isCreatingTask}
        disabled={splitDisabled}
        isEditMode={props.isEditMode}
        onAltAction={props.isEditMode ? props.onUpdateWithoutAgent : props.onCreateWithoutAgent}
        onPlanModeAction={props.onCreateWithPlanMode}
        compactPhone={props.compactPhone}
      />
    );
  }
  return (
    <DefaultSubmitButton
      reasonId={reasonId}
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

function showRepository(button: HTMLButtonElement, key: string) {
  const controls = button.form?.elements;
  const manager = controls?.namedItem("taskRepositories");
  if (manager instanceof HTMLButtonElement) {
    manager.click();
    return;
  }
  const repo =
    controls?.namedItem(`taskRepositoryRetry-${key}`) ??
    controls?.namedItem(`taskRepository-${key}`);
  if (repo instanceof HTMLButtonElement) {
    repo.focus();
    repo.scrollIntoView({ block: "nearest" });
  }
}

function focusTaskTitle(button: HTMLButtonElement) {
  const title = button.form?.elements.namedItem("taskTitle");
  if (!(title instanceof HTMLInputElement)) return;
  title.focus({ preventScroll: true });
  title.scrollIntoView({ block: "nearest" });
}

function guidanceLiveMode(reason: string | null, mobile?: boolean) {
  const rowAlert = reason === REASON_PROVIDER || (reason === REASON_BRANCH_ERROR && !mobile);
  return rowAlert ? "off" : "polite";
}

function FooterGuidance({
  props,
  reasonId,
  reason,
  guidance,
}: {
  props: TaskCreateDialogFooterProps;
  reasonId: string;
  reason: string | null;
  guidance?: string;
}) {
  const { compactPhone, isMobileViewport, executorHint, executorSourceNotice } = props;
  if (props.isSessionMode || props.isTaskStarted) return null;
  const hideRoutineHint = isMobileViewport && guidance && !props.isScratchWorkspace;
  const notice = !compactPhone && (
    <TaskCreateDialogSupportingNotice
      executorHint={hideRoutineHint ? null : executorHint}
      executorSourceNotice={executorSourceNotice}
      className={props.isCreateMode ? undefined : "md:self-center"}
    />
  );
  if (!props.isCreateMode) return notice;
  let focus;
  if (reason === REASON_TITLE) focus = focusTaskTitle;
  if (reason === REASON_PROMPT) focus = props.onFocusPrompt;
  const row = props.blockedRemote;
  if (row && reason === props.branchBlockedReason) {
    focus = (button: HTMLButtonElement) => showRepository(button, row.key);
  }
  return (
    <div className="contents md:mr-auto md:flex md:min-w-0 md:flex-col md:justify-center md:gap-0.5">
      {notice}
      <div
        id={reasonId}
        role="status"
        aria-atomic="true"
        // The repository row already announces connection failures as alerts.
        aria-live={guidanceLiveMode(reason, isMobileViewport)}
        className="min-w-0 max-h-[calc(5lh+1rem)] overflow-y-auto overscroll-contain text-sm font-medium leading-5 [overflow-wrap:anywhere] empty:sr-only md:order-first"
      >
        {guidance && <GuidanceMessage text={guidance} focus={focus} />}
      </div>
    </div>
  );
}

function GuidanceMessage({
  text,
  focus,
}: {
  text: string;
  focus?: (button: HTMLButtonElement) => void;
}) {
  const style =
    "flex items-center gap-2 text-start max-md:rounded-lg max-md:bg-amber-500/10 max-md:px-3 max-md:py-2 max-md:text-amber-950 dark:max-md:text-amber-100";
  const message = (
    <>
      <IconAlertCircle
        aria-hidden
        className="size-[18px] shrink-0 text-amber-700 dark:text-amber-400"
      />
      <span className="min-w-0">{text}</span>
    </>
  );
  if (!focus) return <div className={style}>{message}</div>;
  return (
    <button
      type="button"
      className={cn(
        style,
        "cursor-pointer max-md:min-h-11 max-md:w-full hover:underline underline-offset-4 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
      )}
      onClick={(event) => focus(event.currentTarget)}
    >
      {message}
      <IconArrowUp
        aria-hidden
        className="ml-auto size-4 shrink-0 text-amber-700 dark:text-amber-400 md:hidden"
      />
    </button>
  );
}

function FooterActions({
  props,
  state,
  disabled,
  reasonId,
  disabledDescription,
}: {
  props: TaskCreateDialogFooterProps;
  state: ReturnType<typeof computeFooterState>;
  disabled: boolean;
  reasonId?: string;
  disabledDescription?: string;
}) {
  const { t } = useTranslation();
  const {
    isCreatingSession,
    isCreatingTask,
    onCancel,
    compactPhone,
    isMobileViewport = false,
  } = props;
  const { showStartTask, splitDisabled, defaultDisabled } = state;
  const phoneRow = compactPhone || (props.isCreateMode && isMobileViewport);

  return (
    <div className={phoneRow ? "flex min-w-0 items-center gap-2" : "contents"}>
      <DialogClose asChild>
        <Button
          type="button"
          variant="outline"
          onClick={onCancel}
          disabled={isCreatingSession || isCreatingTask}
          className={`phone-action cursor-pointer border-0 md:w-auto md:border ${phoneRow ? "w-auto shrink-0 px-3" : "w-full"}`}
          data-testid="submit-cancel"
        >
          {t("common:cancel")}
        </Button>
      </DialogClose>
      <KeyboardShortcutTooltip
        shortcut={SHORTCUTS.SUBMIT}
        description={props.isCreateMode ? undefined : disabledDescription}
        enabled={
          props.isCreateMode
            ? !isMobileViewport && !disabled
            : !isMobileViewport || Boolean(disabledDescription)
        }
        showShortcut={!isMobileViewport}
      >
        <span
          className={phoneRow ? "inline-flex min-w-0 flex-1" : "inline-flex w-full md:w-auto"}
          data-testid="submit-start-agent-wrapper"
        >
          <SubmitAction
            reasonId={reasonId}
            props={props}
            showStartTask={showStartTask}
            splitDisabled={splitDisabled}
            defaultDisabled={defaultDisabled}
          />
        </span>
      </KeyboardShortcutTooltip>
    </div>
  );
}

export const TaskCreateDialogFooter = memo(function TaskCreateDialogFooter(
  props: TaskCreateDialogFooterProps,
) {
  const { t } = useTranslation();
  const state = computeFooterState(props);
  const { disabledReason, showStartTask, altDisabled } = state;
  const disabledDescription = resolveDisabledReason(
    t,
    disabledReason,
    props.executorProfileName,
    props.selectedAgentProfileName,
    props.blockedRemote?.name,
  );

  const reasonId = useId();
  const disabled = showStartTask ? state.splitDisabled : state.defaultDisabled;
  const guidance = props.isCreateMode && disabled ? disabledDescription : undefined;
  return (
    <div
      className={props.isCreateMode ? "flex w-full min-w-0 flex-col gap-2 md:contents" : "contents"}
    >
      <FooterGuidance
        props={props}
        reasonId={reasonId}
        guidance={guidance}
        reason={disabledReason}
      />
      <FooterActions
        props={props}
        state={state}
        disabled={disabled}
        reasonId={guidance ? reasonId : undefined}
        disabledDescription={disabledDescription}
      />
      {showStartTask && !props.compactPhone && !props.isTaskStarted && (
        <StartTaskMobileOptions
          altDisabled={altDisabled}
          isEditMode={props.isEditMode}
          onAltAction={props.isEditMode ? props.onUpdateWithoutAgent : props.onCreateWithoutAgent}
          onPlanModeAction={props.onCreateWithPlanMode}
        />
      )}
    </div>
  );
});
