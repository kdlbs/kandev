"use client";

import { useRef } from "react";
import { useTranslation } from "react-i18next";
import { IconCheck, IconNetwork, IconPlus } from "@tabler/icons-react";
import { SheetHeader, SheetTitle } from "@kandev/ui/sheet";
import { DrawerHeader, DrawerTitle } from "@kandev/ui/drawer";
import { Button } from "@kandev/ui/button";
import { QuickChatSheetButton } from "./quick-chat-sheet-button";
import { MobileTaskMoveOptionsSurface, useMobileTaskMoveOptions } from "./mobile-task-move-options";
import { useTaskReadStatus } from "./session-task-switcher-sheet-read-status";
import { InlineTaskHeader } from "./task-picker-surface";
import { SidebarFilterBar } from "../sidebar-filter/sidebar-filter-bar";
import { WorkspaceSwitcher } from "../workspace-switcher";
import { PluginTaskLinkActionSurfaceProvider } from "../task-session-sidebar-link-actions";
import { MobileTaskList, type MobileTaskListProps } from "./mobile-task-list";
import { MobileTaskActionError } from "./mobile-task-action-error";
import { useMobileTaskRename } from "./use-mobile-task-rename";
import { useSidebarTaskEdit } from "../task-session-sidebar-edit";
import { useOptionalPortForwardingVisibility } from "../port-forwarding-visibility-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { TaskSearchInput } from "@/components/kanban/task-search-input";
import { useSheetData, useSheetActions } from "./session-task-switcher-sheet-hooks";
import type { MobileTaskLinking } from "./session-task-switcher-sheet";

function TaskSwitcherSurfaceHeader({
  workspaceId,
  workspaces,
  onWorkspaceChange,
  onQuickChat,
  onNewTask,
  presentation,
}: {
  workspaceId: string | null;
  workspaces: Array<{ id: string; name: string }>;
  onWorkspaceChange: (workspaceId: string) => void;
  onQuickChat: () => void;
  onNewTask: () => void;
  presentation: "sheet" | "drawer";
}) {
  const { t } = useTranslation();
  const content = (
    <>
      <div className="flex items-center justify-between">
        {presentation === "drawer" ? (
          <DrawerTitle className="text-base">{t("task:tasks")}</DrawerTitle>
        ) : (
          <SheetTitle className="text-base">{t("task:tasks")}</SheetTitle>
        )}
        <div className="flex items-center gap-2">
          {workspaceId && <QuickChatSheetButton workspaceId={workspaceId} onClick={onQuickChat} />}
          <Button
            variant="outline"
            className="phone-action gap-1 cursor-pointer"
            onClick={onNewTask}
          >
            <IconPlus className="h-4 w-4" />
            {t("task:new")}
          </Button>
        </div>
      </div>
      <div className="pt-2">
        <WorkspaceSwitcher
          workspaces={workspaces}
          activeWorkspaceId={workspaceId}
          onSelect={onWorkspaceChange}
        />
      </div>
    </>
  );
  if (presentation === "drawer") {
    return (
      <DrawerHeader className="shrink-0 border-b border-border p-4 pb-2 text-left">
        {content}
      </DrawerHeader>
    );
  }
  return <SheetHeader className="shrink-0 border-b border-border p-4 pb-2">{content}</SheetHeader>;
}

function surfaceAction<TArgs extends unknown[]>(
  presentation: "sheet" | "drawer",
  onOpenChange: (open: boolean) => void,
  action: (...args: TArgs) => unknown,
): (...args: TArgs) => void;
function surfaceAction<TArgs extends unknown[]>(
  presentation: "sheet" | "drawer",
  onOpenChange: (open: boolean) => void,
  action: ((...args: TArgs) => unknown) | undefined,
): ((...args: TArgs) => void) | undefined;
function surfaceAction<TArgs extends unknown[]>(
  presentation: "sheet" | "drawer",
  onOpenChange: (open: boolean) => void,
  action: ((...args: TArgs) => unknown) | undefined,
): ((...args: TArgs) => void) | undefined {
  if (!action || presentation === "sheet") return action;
  return (...args) => {
    onOpenChange(false);
    action(...args);
  };
}

function buildMobileTaskListSurfaceActions({
  presentation,
  onOpenChange,
  actions,
  rename,
  edit,
  linking,
}: Pick<
  TaskSwitcherSurfaceContentProps,
  "presentation" | "onOpenChange" | "actions" | "rename" | "edit" | "linking"
>): Pick<
  MobileTaskListProps,
  | "onEditTask"
  | "onRenameTask"
  | "onArchiveTask"
  | "onUnarchiveTask"
  | "onDeleteTask"
  | "onDetachTask"
  | "onLinkPullRequest"
  | "onLinkIssue"
  | "onLinkMergeRequest"
  | "onLinkJiraTicket"
  | "onLinkLinearIssue"
  | "onLinkSentryIssue"
> {
  return {
    onEditTask: surfaceAction(presentation, onOpenChange, edit.handleEditTask),
    onRenameTask: surfaceAction(presentation, onOpenChange, rename.handleRenameTask),
    onArchiveTask: surfaceAction(presentation, onOpenChange, actions.handleArchiveTask),
    // Unarchiving changes list membership but must keep the phone switcher open.
    onUnarchiveTask: actions.handleUnarchiveTask,
    onDeleteTask: surfaceAction(presentation, onOpenChange, actions.handleDeleteTask),
    onDetachTask: surfaceAction(presentation, onOpenChange, actions.handleDetachTask),
    onLinkPullRequest: surfaceAction(
      presentation,
      onOpenChange,
      linking.taskListHandlers.onLinkPullRequest,
    ),
    onLinkIssue: surfaceAction(presentation, onOpenChange, linking.taskListHandlers.onLinkIssue),
    onLinkMergeRequest: surfaceAction(
      presentation,
      onOpenChange,
      linking.taskListHandlers.onLinkMergeRequest,
    ),
    onLinkJiraTicket: surfaceAction(
      presentation,
      onOpenChange,
      linking.taskListHandlers.onLinkJiraTicket,
    ),
    onLinkLinearIssue: surfaceAction(
      presentation,
      onOpenChange,
      linking.taskListHandlers.onLinkLinearIssue,
    ),
    onLinkSentryIssue: surfaceAction(
      presentation,
      onOpenChange,
      linking.taskListHandlers.onLinkSentryIssue,
    ),
  };
}

type TaskSwitcherSurfaceContentProps = {
  open: boolean;
  presentation: "sheet" | "drawer";
  workspaceId: string | null;
  onOpenChange: (open: boolean) => void;
  onQuickChat: () => void;
  onNewTask: () => void;
  inline?: boolean;
  showInlineNewTask?: boolean;
  showInlineHeader?: boolean;
  showInlineSearch?: boolean;
  inlineSearchQuery: string;
  onInlineSearchQueryChange: (value: string) => void;
  fillInline?: boolean;
  showViewManagementActions?: boolean;
  expanded: boolean;
  onExpandedChange: (expanded: boolean) => void;
  onCreateSubtask: (taskId: string, taskTitle: string) => void;
  data: ReturnType<typeof useSheetData>;
  actions: ReturnType<typeof useSheetActions>;
  rename: ReturnType<typeof useMobileTaskRename>;
  edit: ReturnType<typeof useSidebarTaskEdit>;
  linking: MobileTaskLinking;
};

function mobileMoveActions(
  presentation: "sheet" | "drawer",
  moveOptions: ReturnType<typeof useMobileTaskMoveOptions>,
  onOpenChange: (open: boolean) => void,
) {
  if (presentation !== "drawer") return {};
  return {
    onMoveToStep: moveOptions.handleMove,
    onRequestMoveOptions: moveOptions.handleRequest,
    onBeforeMoveOptionsOpen: () => onOpenChange(false),
  };
}

function TaskSwitcherSurfaceHeaderArea({
  inline,
  showInlineHeader,
  showInlineNewTask,
  expanded,
  onExpandedChange,
  onNewTask,
  onOpenChange,
  presentation,
  workspaceId,
  data,
  actions,
  onQuickChat,
}: Pick<
  TaskSwitcherSurfaceContentProps,
  | "inline"
  | "showInlineHeader"
  | "showInlineNewTask"
  | "expanded"
  | "onExpandedChange"
  | "onNewTask"
  | "onOpenChange"
  | "presentation"
  | "workspaceId"
  | "data"
  | "actions"
  | "onQuickChat"
>) {
  if (inline) {
    if (!showInlineHeader) return null;
    return (
      <InlineTaskHeader
        showNewTask={showInlineNewTask}
        expanded={expanded}
        onExpandedChange={onExpandedChange}
        onNewTask={onNewTask}
        onEscape={() => onOpenChange(false)}
      />
    );
  }
  return (
    <TaskSwitcherSurfaceHeader
      presentation={presentation}
      workspaceId={workspaceId}
      workspaces={data.workspaces.map((workspace) => ({ id: workspace.id, name: workspace.name }))}
      onWorkspaceChange={actions.handleWorkspaceChange}
      onQuickChat={onQuickChat}
      onNewTask={onNewTask}
    />
  );
}

function taskSwitcherBodyClassName(inline: boolean, fillInline: boolean) {
  if (!inline || fillInline) return "flex min-h-0 flex-1 flex-col";
  return undefined;
}

function taskSwitcherListClassName(inline: boolean, fillInline: boolean) {
  if (!inline) return "flex-1 min-h-0 overflow-y-auto p-2";
  if (fillInline) return "min-h-0 flex-1 overflow-y-auto p-2";
  return "p-2";
}

type ActiveMobileTaskMoveOptions = ReturnType<typeof useMobileTaskMoveOptions> & {
  moveOptionsStep: NonNullable<ReturnType<typeof useMobileTaskMoveOptions>["moveOptionsStep"]>;
  request: NonNullable<ReturnType<typeof useMobileTaskMoveOptions>["request"]>;
};

function hasMobileTaskMoveOptions(
  moveOptions: ReturnType<typeof useMobileTaskMoveOptions>,
): moveOptions is ActiveMobileTaskMoveOptions {
  return Boolean(moveOptions.moveOptionsStep && moveOptions.request);
}

function InlineTaskSearch({
  visible,
  value,
  onChange,
  isLoading,
}: {
  visible: boolean;
  value: string;
  onChange: (value: string) => void;
  isLoading: boolean;
}) {
  const { t } = useTranslation();
  if (!visible) return null;
  return (
    <div className="shrink-0 px-3 py-2" data-testid="phone-wide-task-search">
      <TaskSearchInput
        value={value}
        onChange={onChange}
        placeholder={t("kanban:searchTasksPlaceholder")}
        isLoading={isLoading}
        inputTestId="phone-wide-task-search-input"
        clearButtonLabel={t("tasks:clearSearch")}
        className="min-w-0 [&_[data-slot=input]]:h-11 [&_[data-slot=input]]:text-base"
        clearButtonClassName="right-0 size-11"
      />
    </div>
  );
}

// eslint-disable-next-line max-lines-per-function -- this surface keeps the existing mobile scroll owner intact
export function TaskSwitcherSurfaceContent({
  open,
  presentation,
  workspaceId,
  onOpenChange,
  onQuickChat,
  onNewTask,
  onCreateSubtask,
  data,
  actions,
  rename,
  edit,
  linking,
  inline = false,
  showInlineNewTask = true,
  showInlineHeader = true,
  showInlineSearch = false,
  inlineSearchQuery,
  onInlineSearchQueryChange,
  fillInline = false,
  showViewManagementActions,
  expanded,
  onExpandedChange,
}: TaskSwitcherSurfaceContentProps) {
  const { t } = useTranslation();
  const listScrollRef = useRef<HTMLDivElement | null>(null);
  const { taskLoadError, retryTaskLoad } = useTaskReadStatus(data);
  const moveOptions = useMobileTaskMoveOptions({
    open,
    activeTaskId: data.activeTaskId,
    stepsByWorkflowId: data.stepsByWorkflowId,
  });
  if (hasMobileTaskMoveOptions(moveOptions)) {
    return (
      <MobileTaskMoveOptionsSurface
        presentation={presentation}
        step={moveOptions.moveOptionsStep}
        isMoving={moveOptions.isMoving}
        onBack={moveOptions.handleClose}
        onSubmit={moveOptions.handleSubmit}
      />
    );
  }
  const taskListActions = buildMobileTaskListSurfaceActions({
    presentation,
    onOpenChange,
    actions,
    rename,
    edit,
    linking,
  });
  return (
    <>
      <TaskSwitcherSurfaceHeaderArea
        inline={inline}
        showInlineHeader={showInlineHeader}
        showInlineNewTask={showInlineNewTask}
        expanded={expanded}
        onExpandedChange={onExpandedChange}
        onNewTask={onNewTask}
        onOpenChange={onOpenChange}
        presentation={presentation}
        workspaceId={workspaceId}
        data={data}
        actions={actions}
        onQuickChat={onQuickChat}
      />
      <MobileTaskActionError
        show={inline}
        message={actions.actionError}
        onDismiss={actions.clearActionError}
      />
      <div
        id={inline ? "mobile-navigation-task-body" : undefined}
        hidden={inline && !expanded}
        className={taskSwitcherBodyClassName(inline, fillInline)}
      >
        {data.activeTaskId && (
          <PortForwardingTaskAction
            onClose={() => onOpenChange(false)}
            activeTaskId={data.activeTaskId}
          />
        )}
        <InlineTaskSearch
          visible={inline && showInlineSearch}
          value={inlineSearchQuery}
          onChange={onInlineSearchQueryChange}
          isLoading={data.tasksLoading}
        />
        <div className="shrink-0">
          <SidebarFilterBar
            groupingSurface={inline ? "inline" : presentation}
            showViewManagementActions={showViewManagementActions}
          />
        </div>
        <MobileTaskActionError
          show={!inline}
          message={actions.actionError}
          onDismiss={actions.clearActionError}
        />
        <div
          className={taskSwitcherListClassName(inline, fillInline)}
          data-testid="mobile-task-switcher-list"
          ref={listScrollRef}
        >
          <PluginTaskLinkActionSurfaceProvider
            beforePluginRun={presentation === "drawer" ? () => onOpenChange(false) : undefined}
          >
            <MobileTaskList
              tasks={data.tasksWithRepositories}
              workflows={data.workflows}
              stepsByWorkflowId={data.stepsByWorkflowId}
              activeTaskId={data.activeTaskId}
              selectedTaskId={data.selectedTaskId}
              onSelectTask={actions.handleSelectTask}
              {...mobileMoveActions(presentation, moveOptions, onOpenChange)}
              {...taskListActions}
              unarchivingTaskIds={actions.unarchivingTaskIds}
              onCreateSubtask={onCreateSubtask}
              onNestTask={actions.handleNestTask}
              deletingTaskId={actions.deletingTaskId}
              isLoading={
                data.tasksLoading ||
                (data.workspaceContextPending && data.tasksWithRepositories.length === 0)
              }
              loadError={taskLoadError}
              onRetryLoad={retryTaskLoad}
              retryLabel={t("sidebar:retry")}
              pageEntries={data.pageEntries}
              page={data.page.response}
              pagePending={data.page.requestedPage !== null}
              pageTransitioning={data.page.isDisclosureTransition}
              pageError={data.page.error}
              pageCanRetry={data.page.canRetry}
              onPageChange={data.page.goToPage}
              onPageRetry={data.page.retry}
              scrollContainerRef={listScrollRef}
            />
          </PluginTaskLinkActionSurfaceProvider>
        </div>
      </div>
    </>
  );
}

function PortForwardingTaskAction({
  activeTaskId,
  onClose,
}: {
  activeTaskId: string;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const visibility = useOptionalPortForwardingVisibility();
  const { isMobile } = useResponsiveBreakpoint();
  if (!visibility || isMobile) return null;
  const { enabled, canToggle, isUpdating, togglePortForwarding } = visibility;

  return (
    <div className="shrink-0 border-b border-border px-2 py-1">
      <Button
        variant="ghost"
        className="min-h-11 w-full justify-start gap-3 px-3 text-sm"
        data-testid="mobile-port-forwarding-toggle"
        aria-pressed={enabled}
        disabled={!canToggle || isUpdating || !activeTaskId}
        onClick={() => {
          onClose();
          void togglePortForwarding({ openDialogOnEnable: true });
        }}
      >
        <IconNetwork className="h-4 w-4 shrink-0" />
        <span className="min-w-0 flex-1 text-left">{t("task:portForwarding")}</span>
        {enabled && <IconCheck className="h-4 w-4 shrink-0" />}
      </Button>
    </div>
  );
}
