"use client";

import { useCallback, useEffect, useRef, useState, memo, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconCheck, IconNetwork, IconPlus } from "@tabler/icons-react";
import { SheetHeader, SheetTitle } from "@kandev/ui/sheet";
import { DrawerHeader, DrawerTitle } from "@kandev/ui/drawer";
import { useTaskSheetSelectionController } from "./task-sheet-selection-context";
export { useTaskSheetSelectionController } from "./task-sheet-selection-context";
import type { TaskSheetSelectionController } from "./session-task-switcher-sheet-selection";
import { useTaskReadStatus } from "./session-task-switcher-sheet-read-status";
import { TaskPickerSurface, InlineTaskHeader, useTaskSheetOpener } from "./task-picker-surface";
import { Button } from "@kandev/ui/button";
import { QuickChatSheetButton } from "./quick-chat-sheet-button";
import { MobileTaskMoveOptionsSurface, useMobileTaskMoveOptions } from "./mobile-task-move-options";
import { SidebarFilterBar } from "../sidebar-filter/sidebar-filter-bar";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useRepositories } from "@/hooks/domains/workspace/use-repositories";
import { WorkspaceSwitcher } from "../workspace-switcher";
import {
  PluginTaskLinkActionSurfaceProvider,
  useSidebarLinkActions,
} from "../task-session-sidebar-link-actions";
import { useSidebarTaskLinking } from "../task-session-sidebar-task-linking";
import { useSheetData, useSheetActions } from "./session-task-switcher-sheet-hooks";
import { handleTaskSheetOpenChange } from "./session-task-switcher-sheet-selection";
import { useQuickChatLauncher } from "@/hooks/use-quick-chat-launcher";
import { useMobileTaskRename } from "./use-mobile-task-rename";
import { useSidebarTaskEdit } from "../task-session-sidebar-edit";
import { useOptionalPortForwardingVisibility } from "../port-forwarding-visibility-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { MobileSubtaskTarget } from "./session-task-switcher-sheet-dialogs";
import { SessionTaskSwitcherDialogHost } from "./session-task-switcher-sheet-dialog-host";
import { flagFallbackSelector, useFlagDrawerHandoff } from "./use-flag-drawer-handoff";
import { TaskFlagEditorProvider } from "../task-flag-editor-provider";
import { MobileTaskList, type MobileTaskListProps } from "./mobile-task-list";
import { MobileTaskActionError } from "./mobile-task-action-error";
export { MobileTaskList, type MobileTaskListProps } from "./mobile-task-list";
type SessionTaskSwitcherSheetProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  workspaceId: string | null;
  workflowId: string | null;
  presentation?: "sheet" | "drawer";
  navigate?: (taskId: string, sessionId?: string) => void;
  onCloseAutoFocus?: (event: Event) => void;
  renderInline?: (body: ReactNode) => ReactNode;
  showInlineNewTask?: boolean;
  showViewManagementActions?: boolean;
  initiallyExpanded?: boolean;
  selection?: TaskSheetSelectionController;
};

export function useMobileTaskLinking(
  workspaceId: string | null,
  pageTasks: Parameters<typeof useSidebarLinkActions>[1] = [],
) {
  const store = useAppStoreApi();
  const actions = useSidebarLinkActions(store, pageTasks);
  const taskListHandlers = useSidebarTaskLinking(workspaceId, actions);
  const { repositories } = useRepositories(workspaceId);

  return {
    actions,
    repositories,
    taskListHandlers,
  };
}

export type MobileTaskLinking = ReturnType<typeof useMobileTaskLinking>;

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
  showViewManagementActions?: boolean;
  expanded: boolean;
  onExpandedChange: (expanded: boolean) => void;
  onCreateSubtask: (taskId: string, taskTitle: string) => void;
  data: ReturnType<typeof useSheetData>;
  actions: ReturnType<typeof useSheetActions>;
  rename: ReturnType<typeof useMobileTaskRename>;
  edit: ReturnType<typeof useSidebarTaskEdit>;
  linking: ReturnType<typeof useMobileTaskLinking>;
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

// eslint-disable-next-line max-lines-per-function -- this surface keeps the existing mobile scroll owner intact
function TaskSwitcherSurfaceContent({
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
  if (moveOptions.moveOptionsStep && moveOptions.request) {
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
      {inline ? (
        <InlineTaskHeader
          showNewTask={showInlineNewTask}
          expanded={expanded}
          onExpandedChange={onExpandedChange}
          onNewTask={onNewTask}
          onEscape={() => onOpenChange(false)}
        />
      ) : (
        <TaskSwitcherSurfaceHeader
          presentation={presentation}
          workspaceId={workspaceId}
          workspaces={data.workspaces.map((w) => ({ id: w.id, name: w.name }))}
          onWorkspaceChange={actions.handleWorkspaceChange}
          onQuickChat={onQuickChat}
          onNewTask={onNewTask}
        />
      )}
      <MobileTaskActionError
        show={inline}
        message={actions.actionError}
        onDismiss={actions.clearActionError}
      />
      <div
        id={inline ? "mobile-navigation-task-body" : undefined}
        hidden={inline && !expanded}
        className={inline ? undefined : "flex min-h-0 flex-1 flex-col"}
      >
        {data.activeTaskId && (
          <PortForwardingTaskAction
            onClose={() => onOpenChange(false)}
            activeTaskId={data.activeTaskId}
          />
        )}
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
          className={inline ? "p-2" : "flex-1 min-h-0 overflow-y-auto p-2"}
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

function useMobileTaskQuickChat(
  workspaceId: string | null | undefined,
  onOpenChange: (open: boolean) => void,
) {
  const openQuickChat = useQuickChatLauncher(workspaceId);
  return useCallback(() => {
    onOpenChange(false);
    openQuickChat();
  }, [onOpenChange, openQuickChat]);
}

function useMobileSubtaskTarget(
  tasks: ReturnType<typeof useSheetData>["allTasks"],
  onOpenChange: (open: boolean) => void,
) {
  const [subtaskTarget, setSubtaskTarget] = useState<MobileSubtaskTarget | null>(null);
  const handleCreateSubtask = useCallback(
    (taskId: string, taskTitle: string) => {
      onOpenChange(false);
      setSubtaskTarget({
        id: taskId,
        title: taskTitle,
        task: tasks.find((task) => task.id === taskId),
      });
    },
    [tasks, onOpenChange],
  );
  return { subtaskTarget, setSubtaskTarget, handleCreateSubtask };
}

export const SessionTaskSwitcherSheet = memo(function SessionTaskSwitcherSheet({
  open,
  onOpenChange,
  workspaceId,
  workflowId,
  presentation = "sheet",
  navigate,
  onCloseAutoFocus,
  renderInline,
  showInlineNewTask,
  showViewManagementActions = true,
  initiallyExpanded = true,
  selection,
}: SessionTaskSwitcherSheetProps) {
  const [dialogOpen, setDialogOpen] = useState(false);
  const [expanded, setExpanded] = useState(initiallyExpanded);
  useEffect(() => {
    if (presentation === "drawer") setExpanded(initiallyExpanded);
  }, [initiallyExpanded, presentation]);
  const opener = useTaskSheetOpener(open);
  const autoFocusNewTasks = useAppStore((state) => state.userSettings.autoFocusNewTasks) !== false;
  const data = useSheetData(workspaceId);
  const localSelection = useTaskSheetSelectionController();
  const selectionController = selection ?? localSelection;
  const handleOpenChange = useCallback(
    (nextOpen: boolean) => handleTaskSheetOpenChange(selectionController, nextOpen, onOpenChange),
    [onOpenChange, selectionController],
  );
  const flagDrawer = useFlagDrawerHandoff(handleOpenChange, onCloseAutoFocus);
  const actions = useSheetActions(workspaceId, handleOpenChange, selectionController, {
    navigate,
    pageTasks: data.tasksWithRepositories,
    surfaceOpen: open,
  });
  const rename = useMobileTaskRename();
  const edit = useSidebarTaskEdit(data.allTasks);
  const linking = useMobileTaskLinking(workspaceId, data.allTasks);
  const handleQuickChat = useMobileTaskQuickChat(workspaceId, handleOpenChange);
  const { subtaskTarget, setSubtaskTarget, handleCreateSubtask } = useMobileSubtaskTarget(
    data.allTasks,
    handleOpenChange,
  );

  return (
    <TaskFlagEditorProvider
      onHandoff={flagDrawer.onHandoff}
      focusFallback={opener}
      fallbackSelector={flagFallbackSelector(Boolean(renderInline))}
    >
      <SessionTaskSwitcherSurface
        open={open}
        onOpenChange={handleOpenChange}
        workspaceId={workspaceId}
        presentation={presentation}
        renderInline={renderInline}
        onCloseAutoFocus={flagDrawer.onPickerCloseAutoFocus}
        showInlineNewTask={showInlineNewTask}
        showViewManagementActions={showViewManagementActions}
        expanded={expanded}
        onExpandedChange={setExpanded}
        onQuickChat={handleQuickChat}
        onCreateSubtask={handleCreateSubtask}
        onNewTask={() => {
          if (presentation === "drawer") handleOpenChange(false);
          setDialogOpen(true);
        }}
        dialogOpen={dialogOpen}
        data={data}
        actions={actions}
        rename={rename}
        edit={edit}
        linking={linking}
      />
      <SessionTaskSwitcherDialogHost
        presentation={presentation}
        autoFocusNewTasks={autoFocusNewTasks}
        opener={opener}
        dialogOpen={dialogOpen}
        onDialogOpenChange={setDialogOpen}
        workspaceId={workspaceId}
        workflowId={workflowId}
        data={data}
        actions={actions}
        rename={rename}
        edit={edit}
        linking={linking}
        subtaskTarget={subtaskTarget}
        onSubtaskTargetChange={setSubtaskTarget}
      />
    </TaskFlagEditorProvider>
  );
});

function SessionTaskSwitcherSurface({
  open,
  onOpenChange,
  workspaceId,
  presentation,
  renderInline,
  onCloseAutoFocus,
  showInlineNewTask,
  showViewManagementActions,
  expanded,
  onExpandedChange,
  onQuickChat,
  onCreateSubtask,
  onNewTask,
  dialogOpen,
  data,
  actions,
  rename,
  edit,
  linking,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  workspaceId: string | null;
  presentation: "sheet" | "drawer";
  renderInline?: SessionTaskSwitcherSheetProps["renderInline"];
  onCloseAutoFocus?: (event: Event) => void;
  showInlineNewTask?: boolean;
  showViewManagementActions: boolean;
  expanded: boolean;
  onExpandedChange: (expanded: boolean) => void;
  onQuickChat: () => void;
  onCreateSubtask: (taskId: string, taskTitle: string) => void;
  onNewTask: () => void;
  dialogOpen: boolean;
  data: ReturnType<typeof useSheetData>;
  actions: ReturnType<typeof useSheetActions>;
  rename: ReturnType<typeof useMobileTaskRename>;
  edit: ReturnType<typeof useSidebarTaskEdit>;
  linking: ReturnType<typeof useMobileTaskLinking>;
}) {
  const surfaceContent = (
    <TaskSwitcherSurfaceContent
      open={open}
      inline={!!renderInline}
      showInlineNewTask={showInlineNewTask}
      showViewManagementActions={showViewManagementActions}
      expanded={expanded}
      onExpandedChange={onExpandedChange}
      presentation={presentation}
      workspaceId={workspaceId}
      onOpenChange={onOpenChange}
      onQuickChat={onQuickChat}
      onCreateSubtask={onCreateSubtask}
      onNewTask={onNewTask}
      data={data}
      actions={actions}
      rename={rename}
      edit={edit}
      linking={linking}
    />
  );

  const surface = renderInline ? (
    renderInline(surfaceContent)
  ) : (
    <TaskPickerSurface
      presentation={presentation}
      workspaceId={workspaceId}
      open={open}
      onOpenChange={onOpenChange}
      onCloseAutoFocus={onCloseAutoFocus}
      restoreFocusOnClose={!dialogOpen}
    >
      {surfaceContent}
    </TaskPickerSurface>
  );

  return surface;
}
