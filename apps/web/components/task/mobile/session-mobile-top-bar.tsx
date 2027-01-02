"use client";

import { useKanbanOff } from "@/hooks/use-workspace-apps";
import { memo, useState, type RefObject, type ReactNode } from "react";
import Link from "@/components/routing/app-link";
import {
  IconArrowLeft,
  IconCheck,
  IconChevronDown,
  IconMessageQuestion,
  IconShieldCheck,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { RemoteCloudTooltip } from "@/components/task/remote-cloud-tooltip";
import { ExecutorSettingsButton } from "@/components/task/executor-settings-button";
import { hasTaskCloudDisclosure } from "@/components/task/task-cloud-availability";
import {
  useSessionPendingInput,
  useTaskPendingInput,
  type PendingInputFallback,
} from "@/hooks/use-task-pending-input";
import {
  TaskTopBarPluginActions,
  useHasTaskTopBarPluginActions,
} from "@/components/task/task-top-bar-plugin-actions";
import { TaskUnarchiveButton } from "@/components/task/task-unarchive-button";
import { MRTaskLinkDialog, MRTopbarButton } from "@/components/gitlab/mr-topbar-button";
import { PortForwardButton } from "@/components/task/port-forward-dialog";
import { useOptionalAppStore } from "@/components/state-provider";
import { resolveHomeHref } from "@/lib/navigation/workspace-home";
import { FROM_CARD_PARAM, FROM_CARD_VALUE } from "@/lib/plugins/chat-card-origin";
import { useSearchParams } from "@/lib/routing/client-router";
import { PhoneTaskNavigation } from "./phone-task-navigation";
import { WorkspaceCollaborationAction } from "@/components/task/workspace-collaboration-action";
import { useWorkspaceCopilotLauncherSlotRegistration } from "@/hooks/domains/coordinator/workspace-copilot-context";
import { useTaskShellInteractive } from "@/components/task/task-shell-interactive-context";
import { useTranslation } from "react-i18next";
import { MobileSessionHeaderSummary } from "./mobile-sessions-picker";
import type { TaskTopbarRepository } from "../task-page-content-helpers";
import { useMobileTopBarOverflow } from "./use-mobile-top-bar-overflow";

type SessionMobileTopBarProps = {
  views?: ReactNode;
  taskId?: string | null;
  workspaceId?: string | null;
  taskTitle?: string;
  workflowStepTitle?: string;
  primarySessionId?: string | null;
  pendingInputFallback?: PendingInputFallback;
  /** `owner/repo` (or the repository name) of the task's primary repository. */
  repositoryLabel?: string | null;
  topbarRepository?: TaskTopbarRepository | null;
  sessionId?: string | null;
  baseBranch?: string;
  worktreeBranch?: string | null;
  onTaskPickerClick: () => void;
  taskPickerOpen: boolean;
  onContextClick?: () => void;
  contextDrawerOpen?: boolean;
  contextTriggerRef?: RefObject<HTMLButtonElement | null>;
  appMenuOpen?: boolean;
  onAppMenuOpenChange?: (open: boolean) => void;
  focusTaskActionsOnOpen?: boolean;
  showApproveButton?: boolean;
  onApprove?: () => void;
  isRemoteExecutor?: boolean;
  remoteExecutorType?: string | null;
  remoteExecutorName?: string | null;
  remoteState?: string | null;
  remoteCreatedAt?: string | null;
  remoteCheckedAt?: string | null;
  remoteStatusError?: string | null;
  isArchived?: boolean;
  onTaskUnarchived?: (taskId: string) => void;
};

function MobileTaskTitle({
  taskTitle,
  taskId,
  sessionId,
  workflowStepTitle,
  pendingInput,
  taskPickerOpen,
  onContextClick,
  contextDrawerOpen,
  triggerRef,
}: {
  taskTitle?: string;
  taskId?: string | null;
  sessionId?: string | null;
  workflowStepTitle?: string;
  pendingInput: { clarification: boolean; permission: boolean };
  taskPickerOpen: boolean;
  onContextClick: () => void;
  contextDrawerOpen: boolean;
  triggerRef?: RefObject<HTMLButtonElement | null>;
}) {
  const { t } = useTranslation();
  const sessionPendingInput = useSessionPendingInput(sessionId);
  const taskOnlyPendingInput = {
    permission: pendingInput.permission && !sessionPendingInput.permission,
    clarification:
      pendingInput.clarification &&
      !(sessionPendingInput.clarification && !sessionPendingInput.permission),
  };
  const requestLabels = [
    taskOnlyPendingInput.permission ? t("task:approval") : null,
    taskOnlyPendingInput.clarification ? t("task:question") : null,
  ].filter((label): label is string => Boolean(label));
  const accessibleRequestLabels = [
    sessionPendingInput.permission ? t("task:approval") : null,
    sessionPendingInput.clarification ? t("task:question") : null,
    ...requestLabels,
  ].filter((label): label is string => Boolean(label));
  const title = taskTitle ?? t("task:taskDetails");
  return (
    <button
      ref={triggerRef}
      type="button"
      className="flex h-11 min-w-11 flex-1 flex-col justify-center rounded-md text-left cursor-pointer hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring"
      onClick={(event) => {
        event.currentTarget.focus();
        onContextClick();
      }}
      aria-haspopup="dialog"
      aria-expanded={contextDrawerOpen}
      aria-label={[t("task:openTaskContextFor", { title }), ...accessibleRequestLabels].join(" ")}
      data-testid="mobile-task-picker-trigger"
      data-task-context-trigger="true"
      data-task-switcher-open={taskPickerOpen ? "true" : undefined}
      data-legacy-testid="mobile-session-menu"
    >
      <span className="flex w-full min-w-0 items-center gap-1">
        <span className="text-sm font-medium truncate">{title}</span>
        <IconChevronDown className="size-4 shrink-0" />
      </span>
      <span className="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
        {workflowStepTitle && <span className="min-w-0 truncate">{workflowStepTitle}</span>}
        {workflowStepTitle && sessionId && <span aria-hidden="true">·</span>}
        {sessionId && <MobileSessionHeaderSummary taskId={taskId ?? null} sessionId={sessionId} />}
        {requestLabels.map((label) => (
          <span
            key={label}
            className="flex shrink-0 items-center gap-1 text-foreground"
            data-testid={`mobile-task-request-${label.toLowerCase()}`}
          >
            {label === t("task:approval") ? (
              <IconShieldCheck aria-hidden="true" className="size-3" />
            ) : (
              <IconMessageQuestion aria-hidden="true" className="size-3" />
            )}
            {label}
          </span>
        ))}
      </span>
    </button>
  );
}

export function MobileRemoteExecutorIndicator({
  taskId,
  sessionId,
  remoteExecutorType,
  remoteExecutorName,
  remoteState,
  remoteCreatedAt,
  remoteCheckedAt,
  remoteStatusError,
}: {
  taskId?: string | null;
  sessionId?: string | null;
  remoteExecutorType?: string | null;
  remoteExecutorName?: string | null;
  remoteState?: string | null;
  remoteCreatedAt?: string | null;
  remoteCheckedAt?: string | null;
  remoteStatusError?: string | null;
}) {
  if (hasTaskCloudDisclosure(remoteExecutorType)) {
    return (
      <ExecutorSettingsButton
        taskId={taskId}
        sessionId={sessionId}
        remoteExecutorType={remoteExecutorType}
      />
    );
  }
  return (
    <RemoteCloudTooltip
      taskId={taskId ?? ""}
      sessionId={sessionId}
      executorType={remoteExecutorType}
      fallbackName={remoteExecutorName ?? remoteExecutorType}
      iconClassName="h-4 w-4"
      status={{
        remote_name: remoteExecutorName ?? undefined,
        remote_state: remoteState ?? undefined,
        remote_created_at: remoteCreatedAt ?? undefined,
        remote_checked_at: remoteCheckedAt ?? undefined,
        remote_status_error: remoteStatusError ?? undefined,
      }}
    />
  );
}

function ApproveButton({ onApprove }: { onApprove: () => void }) {
  const { t } = useTranslation();
  return (
    <Button
      size="sm"
      className="h-7 gap-1 px-2 cursor-pointer bg-emerald-600 hover:bg-emerald-700 text-white text-xs"
      onClick={onApprove}
    >
      <IconCheck className="h-3.5 w-3.5" />
      {t("task:approve")}
    </Button>
  );
}

/**
 * The workspace copilot launcher's header slot; collapses while it is empty.
 * An inert task shell (a newer task read loading over it) unregisters the slot
 * so the host falls back to the floating launcher instead of a hidden portal.
 */
function WorkspaceCopilotHeaderSlot() {
  const registerLauncherSlot = useWorkspaceCopilotLauncherSlotRegistration();
  const interactive = useTaskShellInteractive();
  if (!registerLauncherSlot || !interactive) return null;
  return (
    <div
      ref={registerLauncherSlot}
      className="empty:hidden"
      data-testid="workspace-copilot-header-slot"
    />
  );
}

type MobileTopBarActionsProps = {
  taskId?: string | null;
  workspaceId?: string | null;
  /** The identity controls are squeezed, so optional actions move to the app menu. */
  compact: boolean;
  isRemoteExecutor?: boolean;
  remoteExecutorType?: string | null;
  remoteExecutorName?: string | null;
  remoteState?: string | null;
  remoteCreatedAt?: string | null;
  remoteCheckedAt?: string | null;
  remoteStatusError?: string | null;
  showApproveButton: boolean;
  onApprove?: () => void;
  sessionId?: string | null;
  taskTitle?: string;
  isArchived?: boolean;
  onTaskUnarchived?: (taskId: string) => void;
  onTaskPickerClick?: () => void;
  appMenuOpen?: boolean;
  onAppMenuOpenChange?: (open: boolean) => void;
  focusTaskActionsOnOpen?: boolean;
};

/**
 * The MR control and port-forward shortcut; both leave the header while
 * compact. Port forwarding remains available in Views.
 */
function MobileOptionalHeaderActions({
  compact,
  isArchived,
  sessionId,
  onLinkRequested,
}: {
  compact: boolean;
  isArchived?: boolean;
  sessionId?: string | null;
  onLinkRequested: () => void;
}) {
  if (compact) return null;
  return (
    <>
      <MRTopbarButton compact mobile onLinkRequested={onLinkRequested} />
      {!isArchived && <PortForwardButton sessionId={sessionId} />}
    </>
  );
}

/**
 * Task status and approval controls that stay in the header at every width.
 */
function MobileStatusActions({
  taskId,
  isRemoteExecutor,
  remoteExecutorType,
  remoteExecutorName,
  remoteState,
  remoteCreatedAt,
  remoteCheckedAt,
  remoteStatusError,
  showApproveButton,
  onApprove,
  sessionId,
  isArchived,
  onTaskUnarchived,
}: Omit<MobileTopBarActionsProps, "workspaceId" | "compact" | "taskTitle" | "onTaskPickerClick">) {
  return (
    <>
      {isArchived && <TaskUnarchiveButton taskId={taskId} onUnarchived={onTaskUnarchived} mobile />}
      {isRemoteExecutor && (
        <MobileRemoteExecutorIndicator
          taskId={taskId}
          sessionId={sessionId}
          remoteExecutorType={remoteExecutorType}
          remoteExecutorName={remoteExecutorName}
          remoteState={remoteState}
          remoteCreatedAt={remoteCreatedAt}
          remoteCheckedAt={remoteCheckedAt}
          remoteStatusError={remoteStatusError}
        />
      )}
      {showApproveButton && onApprove && <ApproveButton onApprove={onApprove} />}
    </>
  );
}

type MobileTaskNavigationActions = ReactNode | ((close: () => void) => ReactNode);

function mobileTaskNavigationActions({
  compact,
  taskActions,
  onLinkRequested,
}: {
  compact: boolean;
  taskActions?: ReactNode;
  onLinkRequested: () => void;
}): MobileTaskNavigationActions {
  if (!compact) return taskActions;
  return (close) => (
    <>
      {taskActions}
      <div className="flex items-center gap-2" data-testid="mobile-topbar-overflow-actions">
        <MRTopbarButton
          compact
          mobile
          dropdownModal={false}
          onLinkRequested={() => {
            close();
            onLinkRequested();
          }}
          onReviewSelected={close}
        />
      </div>
    </>
  );
}

function MobileTopBarActions({
  taskId,
  workspaceId,
  compact,
  isRemoteExecutor,
  remoteExecutorType,
  remoteExecutorName,
  remoteState,
  remoteCreatedAt,
  remoteCheckedAt,
  remoteStatusError,
  showApproveButton,
  onApprove,
  sessionId,
  taskTitle,
  isArchived,
  onTaskUnarchived,
  onTaskPickerClick,
  appMenuOpen,
  onAppMenuOpenChange,
  focusTaskActionsOnOpen,
}: MobileTopBarActionsProps) {
  const [mrLinkOpen, setMrLinkOpen] = useState(false);
  const hasPluginActions = useHasTaskTopBarPluginActions();
  const pluginActions =
    !isArchived && hasPluginActions ? (
      <TaskTopBarPluginActions
        sessionId={sessionId ?? null}
        taskId={taskId ?? null}
        taskTitle={taskTitle}
        workspaceId={workspaceId ?? null}
        presentation="mobile"
      />
    ) : undefined;
  const taskActions =
    !isArchived && taskId && workspaceId ? (
      <WorkspaceCollaborationAction
        taskId={taskId}
        workspaceId={workspaceId}
        title={taskTitle}
        mobile
      />
    ) : undefined;
  const navigationTaskActions = mobileTaskNavigationActions({
    compact,
    taskActions,
    onLinkRequested: () => setMrLinkOpen(true),
  });
  return (
    <div className="flex shrink-0 items-center gap-1" data-testid="mobile-topbar-actions">
      <MobileOptionalHeaderActions
        compact={compact}
        isArchived={isArchived}
        sessionId={sessionId}
        onLinkRequested={() => setMrLinkOpen(true)}
      />
      <MobileStatusActions
        taskId={taskId}
        isRemoteExecutor={isRemoteExecutor}
        remoteExecutorType={remoteExecutorType}
        remoteExecutorName={remoteExecutorName}
        remoteState={remoteState}
        remoteCreatedAt={remoteCreatedAt}
        remoteCheckedAt={remoteCheckedAt}
        remoteStatusError={remoteStatusError}
        showApproveButton={showApproveButton}
        onApprove={onApprove}
        sessionId={sessionId}
        isArchived={isArchived}
        onTaskUnarchived={onTaskUnarchived}
      />
      <WorkspaceCopilotHeaderSlot />
      <PhoneTaskNavigation
        taskId={taskId}
        sessionId={sessionId}
        open={appMenuOpen}
        onOpenChange={onAppMenuOpenChange}
        focusTaskActionsOnOpen={focusTaskActionsOnOpen}
        onOpenTaskViews={onTaskPickerClick}
        pluginActions={pluginActions}
        taskActions={navigationTaskActions}
      />
      {mrLinkOpen && <MRTaskLinkDialog open onOpenChange={setMrLinkOpen} />}
    </div>
  );
}

export const SessionMobileTopBar = memo(function SessionMobileTopBar(
  props: SessionMobileTopBarProps,
) {
  const { t } = useTranslation();
  const pendingInput = useTaskPendingInput(props.primarySessionId, props.pendingInputFallback);
  const { identityRef, compact } = useMobileTopBarOverflow();
  const workbenchEnabled = useOptionalAppStore((state) => state.features.workbench, false);
  const searchParams = useSearchParams();
  const fromCard = workbenchEnabled && searchParams.get(FROM_CARD_PARAM) === FROM_CARD_VALUE;
  const kanbanOff = useKanbanOff(props.workspaceId);
  const onTaskPickerClick = kanbanOff ? undefined : props.onTaskPickerClick;
  const backHref = resolveHomeHref({
    intent: "overview",
    workspaceId: props.workspaceId,
    kanbanOff,
    ...(fromCard ? { skipWorkspaceStart: true } : {}),
  });
  const backLabel = fromCard ? t("plugins:chatCardBackHome") : t("task:taskOverview");
  return (
    <header
      className="flex items-center justify-between h-14 px-2 py-1 bg-background max-[359px]:px-1"
      data-compact={compact ? "true" : undefined}
    >
      <div
        ref={identityRef}
        className="flex items-center gap-1 min-w-0 flex-1"
        data-testid="mobile-task-identity"
      >
        {/* The margin keeps the 44px tap area off the title trigger. */}
        <Button
          variant="ghost"
          size="icon-sm"
          className="phone-hit-area z-10 mr-2 after:ml-0.5 max-[359px]:mr-3 max-[359px]:after:ml-1.5"
          asChild
        >
          <Link href={backHref} aria-label={backLabel}>
            <IconArrowLeft className="h-4 w-4" />
          </Link>
        </Button>
        <MobileTaskTitle
          taskTitle={props.taskTitle}
          taskId={props.taskId}
          sessionId={props.sessionId ?? null}
          workflowStepTitle={props.workflowStepTitle}
          pendingInput={pendingInput}
          taskPickerOpen={props.taskPickerOpen}
          onContextClick={props.onContextClick ?? props.onTaskPickerClick}
          contextDrawerOpen={props.contextDrawerOpen ?? props.taskPickerOpen}
          triggerRef={props.contextTriggerRef}
        />
      </div>
      {props.views}
      <MobileTopBarActions
        taskId={props.taskId}
        workspaceId={props.workspaceId}
        compact={compact}
        isRemoteExecutor={props.isRemoteExecutor}
        remoteExecutorType={props.remoteExecutorType}
        remoteExecutorName={props.remoteExecutorName}
        remoteState={props.remoteState}
        remoteCreatedAt={props.remoteCreatedAt}
        remoteCheckedAt={props.remoteCheckedAt}
        remoteStatusError={props.remoteStatusError}
        showApproveButton={props.showApproveButton ?? false}
        onApprove={props.onApprove}
        sessionId={props.sessionId}
        taskTitle={props.taskTitle}
        isArchived={props.isArchived}
        onTaskUnarchived={props.onTaskUnarchived}
        onTaskPickerClick={onTaskPickerClick}
        appMenuOpen={props.appMenuOpen}
        onAppMenuOpenChange={props.onAppMenuOpenChange}
        focusTaskActionsOnOpen={props.focusTaskActionsOnOpen}
      />
    </header>
  );
});
