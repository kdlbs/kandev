"use client";

import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  memo,
  type ReactNode,
  type RefObject,
} from "react";
import { useTaskSheetSelectionController } from "./task-sheet-selection-context";
export { useTaskSheetSelectionController } from "./task-sheet-selection-context";
import type { TaskSheetSelectionController } from "./session-task-switcher-sheet-selection";
import { TaskPickerSurface, useTaskSheetOpener } from "./task-picker-surface";
import { TaskSwitcherSurfaceContent } from "./mobile-task-switcher-surface-content";
import { useAppStoreApi } from "@/components/state-provider";
import { useRepositories } from "@/hooks/domains/workspace/use-repositories";
import { useSidebarLinkActions } from "../task-session-sidebar-link-actions";
import { useSidebarTaskLinking } from "../task-session-sidebar-task-linking";
import { useSheetData, useSheetActions } from "./session-task-switcher-sheet-hooks";
import { handleTaskSheetOpenChange } from "./session-task-switcher-sheet-selection";
import { useQuickChatLauncher } from "@/hooks/use-quick-chat-launcher";
import { useBackDismiss } from "@/hooks/use-back-dismiss";
import { useMobileTaskRename } from "./use-mobile-task-rename";
import { useSidebarTaskEdit } from "../task-session-sidebar-edit";
import type { MobileSubtaskTarget } from "./session-task-switcher-sheet-dialogs";
import { SessionTaskSwitcherDialogHost } from "./session-task-switcher-sheet-dialog-host";
import { flagFallbackSelector, useFlagDrawerHandoff } from "./use-flag-drawer-handoff";
import { TaskFlagEditorProvider } from "../task-flag-editor-provider";
export { MobileTaskList, type MobileTaskListProps } from "./mobile-task-list";
type SessionTaskSwitcherSheetProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  workspaceId: string | null;
  workflowId: string | null;
  presentation?: "sheet" | "drawer";
  navigate?: (taskId: string, sessionId?: string) => void;
  onCloseAutoFocus?: (event: Event) => void;
  focusReturnRef?: RefObject<HTMLElement | null>;
  renderInline?: (body: ReactNode) => ReactNode;
  showInlineNewTask?: boolean;
  showInlineHeader?: boolean;
  showInlineSearch?: boolean;
  fillInline?: boolean;
  showViewManagementActions?: boolean;
  initiallyExpanded?: boolean;
  readTasks?: boolean;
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

function useSessionTaskSwitcherState(
  workspaceId: string | null,
  presentation: "sheet" | "drawer",
  initiallyExpanded: boolean,
) {
  const [dialogOpen, setDialogOpen] = useState(false);
  const [expanded, setExpanded] = useState(initiallyExpanded);
  const [inlineSearchQuery, setInlineSearchQuery] = useState("");
  const searchQuery = inlineSearchQuery.trim();
  const queryOverrides = useMemo(
    () => (searchQuery ? { query: searchQuery } : undefined),
    [searchQuery],
  );
  useEffect(() => setInlineSearchQuery(""), [workspaceId]);
  useEffect(() => {
    if (presentation === "drawer") setExpanded(initiallyExpanded);
  }, [initiallyExpanded, presentation]);
  return {
    dialogOpen,
    setDialogOpen,
    expanded,
    setExpanded,
    inlineSearchQuery,
    setInlineSearchQuery,
    queryOverrides,
  };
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

function openTaskCreateDialog(
  presentation: "sheet" | "drawer",
  handleOpenChange: (open: boolean) => void,
  setDialogOpen: (open: boolean) => void,
) {
  if (presentation === "drawer") handleOpenChange(false);
  setDialogOpen(true);
}

/** Routes every close through the selection controller, including phone Back. */
function useSheetOpenChange(
  selection: SessionTaskSwitcherSheetProps["selection"],
  onOpenChange: (open: boolean) => void,
  dismissibleByBack: boolean,
) {
  const localSelection = useTaskSheetSelectionController();
  const selectionController = selection ?? localSelection;
  const handleOpenChange = useCallback(
    (nextOpen: boolean) => handleTaskSheetOpenChange(selectionController, nextOpen, onOpenChange),
    [selectionController, onOpenChange],
  );
  useBackDismiss(dismissibleByBack, handleOpenChange);
  return { selectionController, handleOpenChange };
}

export const SessionTaskSwitcherSheet = memo(function SessionTaskSwitcherSheet({
  open,
  onOpenChange,
  workspaceId,
  workflowId,
  presentation = "sheet",
  navigate,
  onCloseAutoFocus,
  focusReturnRef,
  renderInline,
  showInlineNewTask,
  showInlineHeader = true,
  showInlineSearch = false,
  fillInline = false,
  showViewManagementActions = true,
  initiallyExpanded = true,
  readTasks = true,
  selection,
}: SessionTaskSwitcherSheetProps) {
  const {
    dialogOpen,
    setDialogOpen,
    expanded,
    setExpanded,
    inlineSearchQuery,
    setInlineSearchQuery,
    queryOverrides,
  } = useSessionTaskSwitcherState(workspaceId, presentation, initiallyExpanded);
  const opener = useTaskSheetOpener(open);
  const data = useSheetData(workspaceId, showInlineSearch ? queryOverrides : undefined, readTasks);
  const { selectionController, handleOpenChange } = useSheetOpenChange(
    selection,
    onOpenChange,
    presentation === "drawer" && open && !renderInline,
  );
  const flagDrawer = useFlagDrawerHandoff(handleOpenChange, onCloseAutoFocus);
  const actions = useSheetActions(workspaceId, handleOpenChange, selectionController, {
    navigate,
    pageTasks: data.tasksWithRepositories,
    surfaceOpen: open,
    refreshTasks: data.page.refresh,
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
        showInlineHeader={showInlineHeader}
        showInlineSearch={showInlineSearch}
        inlineSearchQuery={inlineSearchQuery}
        onInlineSearchQueryChange={setInlineSearchQuery}
        fillInline={fillInline}
        showViewManagementActions={showViewManagementActions}
        expanded={expanded}
        onExpandedChange={setExpanded}
        onQuickChat={handleQuickChat}
        onCreateSubtask={handleCreateSubtask}
        onNewTask={() => openTaskCreateDialog(presentation, handleOpenChange, setDialogOpen)}
        dialogOpen={dialogOpen}
        data={data}
        actions={actions}
        rename={rename}
        edit={edit}
        linking={linking}
      />
      <SessionTaskSwitcherDialogHost
        presentation={presentation}
        opener={focusReturnRef ?? opener}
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
  showInlineHeader,
  showInlineSearch,
  inlineSearchQuery,
  onInlineSearchQueryChange,
  fillInline,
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
  showInlineHeader: boolean;
  showInlineSearch: boolean;
  inlineSearchQuery: string;
  onInlineSearchQueryChange: (value: string) => void;
  fillInline: boolean;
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
      showInlineHeader={showInlineHeader}
      showInlineSearch={showInlineSearch}
      inlineSearchQuery={inlineSearchQuery}
      onInlineSearchQueryChange={onInlineSearchQueryChange}
      fillInline={fillInline}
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
