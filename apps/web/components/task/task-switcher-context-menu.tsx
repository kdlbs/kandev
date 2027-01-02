"use client";

import {
  cloneElement,
  isValidElement,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useTranslation } from "react-i18next";
import { IconLoader2 } from "@tabler/icons-react";
import { ContextMenu, ContextMenuContent, ContextMenuTrigger } from "@kandev/ui/context-menu";
import {
  TaskMoveOptionsSurface,
  type TaskMoveWorkflow,
  useTaskMoveOptions,
} from "@/components/task/task-move-context-menu";
import { useTaskWorkflowMove } from "@/hooks/use-task-workflow-move";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { TaskActionSheet } from "./task-action-sheet";
import { SidebarActionSheetTrigger } from "./task-item-menu-button";
import { isWorkflowMoveOptionsTarget } from "@/components/task/workflow-move-surface";
import type { WorkflowMoveEntryOptions } from "@/lib/api/domains/kanban-api";
import type { TaskLinkHandlers } from "./task-switcher-link-menu";
import type { StepDef, TaskSwitcherItem } from "./task-switcher-types";
import { TaskMenuRepositories } from "./task-repository-names";
import { useTaskSwitcherArchiveConfirmation } from "./task-switcher-archive-confirmation";
import {
  BulkSelectionMenuItems,
  SingleSelectionMenuItems,
} from "./task-switcher-context-menu-items";
import { useMenuTouchDragCancel } from "./task-switcher-touch-drag-cancel";
import { useTaskFlagRemoval, type TaskFlagMenuActions } from "./task-flag-menu-item";
import { useOpenTaskFlag } from "./task-flag-editor-provider";
import { ChangeWorkflowDialog } from "./change-workflow-dialog";
import { useAppStoreApi } from "@/components/state-provider";
import { requestTaskWorkspaceMove } from "@/lib/kanban/task-workspace-move-request";
import { useTaskPRUnlinkMenu } from "@/hooks/domains/github/use-task-pr-unlink-menu";
import type { KanbanCardMenuEntry } from "@/components/kanban-card-menu-items";

export type { StepDef } from "./task-switcher-types";
export { createTaskLinkSelectAction } from "./task-switcher-link-menu";

type ContextMenuProps = TaskLinkHandlers & {
  task: TaskSwitcherItem;
  /** Names of the repositories the row counts; unset when it shows no count. */
  countedRepositories?: string[];
  nestCandidateTasks?: TaskSwitcherItem[];
  nestHierarchyTasks?: TaskSwitcherItem[];
  getNestCandidateTasks?: () => TaskSwitcherItem[];
  getNestHierarchyTasks?: () => TaskSwitcherItem[] | undefined;
  workflows?: TaskMoveWorkflow[];
  stepsByWorkflowId?: Record<string, StepDef[]>;
  steps?: StepDef[];
  children: React.ReactElement<{ menuOpen?: boolean; archiveConfirmation?: ReactNode }>;
  onEditTask?: (task: TaskSwitcherItem) => void;
  onRenameTask?: (taskId: string, currentTitle: string) => void;
  onArchiveTask?: (taskId: string, opts?: { cascade?: boolean }) => void;
  onUnarchiveTask?: (taskId: string) => void;
  onCreateSubtask?: (taskId: string, taskTitle: string) => void;
  onDeleteTask?: (taskId: string) => void;
  isUnarchiving?: boolean;
  onDetachTask?: (taskId: string) => void;
  onMoveToStep?: (taskId: string, workflowId: string, targetStepId: string) => void;
  onRequestMoveOptions?: (taskId: string, workflowId: string, targetStepId: string) => void;
  onBeforeMoveOptionsOpen?: () => void;
  onTogglePin?: (taskId: string) => void;
  isPinned?: boolean;
  pinnedTaskIds?: string[];
  isDeleting?: boolean;
  /** Active multi-selection; when this task is part of it, actions apply to the whole set. */
  selectedTaskIds?: Set<string>;
  onBulkArchive?: (taskIds: string[]) => void;
  onBulkDelete?: (taskIds: string[]) => void;
  onBulkPin?: (taskIds: string[]) => void;
  onBulkMove?: (taskIds: string[], targetWorkflowId: string, targetStepId: string) => void;
  onClearSelection?: () => void;
  /** True when the selection spans more than one workflow (disables bulk "Move to step"). */
  isMixedWorkflowSelection?: boolean;
};

type OpenedNestSources = {
  candidates?: TaskSwitcherItem[];
  hierarchy?: TaskSwitcherItem[];
};

function useContextMenuOpenState(props: ContextMenuProps, isMobile: boolean) {
  const [contextOpen, setContextOpen] = useState(false);
  const [openedNestSources, setOpenedNestSources] = useState<OpenedNestSources>({});
  const [openedInterruptionIdentity, setOpenedInterruptionIdentity] = useState<{
    taskId: string;
    stamp: string;
  } | null>(null);
  const lastPresentation = useRef(isMobile);
  useLayoutEffect(() => {
    if (lastPresentation.current === isMobile) return;
    lastPresentation.current = isMobile;
    setContextOpen(false);
    setOpenedInterruptionIdentity(null);
  }, [isMobile, setContextOpen]);
  const handleContextOpenChange = (open: boolean) => {
    if (open) {
      setOpenedNestSources({
        candidates: props.getNestCandidateTasks?.() ?? props.nestCandidateTasks,
        hierarchy: props.getNestHierarchyTasks?.() ?? props.nestHierarchyTasks,
      });
      setOpenedInterruptionIdentity({
        taskId: props.task.id,
        stamp: props.task.interruptionStamp ?? "",
      });
    } else {
      setOpenedInterruptionIdentity(null);
    }
    setContextOpen(open);
  };
  const closeContextMenu = () => {
    setOpenedInterruptionIdentity(null);
    setContextOpen(false);
  };
  return {
    contextOpen,
    closeContextMenu,
    openedNestSources,
    openedInterruptionIdentity,
    handleContextOpenChange,
  };
}

// The portal belongs to the sortable row's React tree; these guards stop events before they reach dnd-kit.
function stopMenuEvent(event: { stopPropagation: () => void }) {
  event.stopPropagation();
}

function keepWorkflowMoveOpen(event: { target: EventTarget | null; preventDefault: () => void }) {
  if (event.target && isWorkflowMoveOptionsTarget(event.target)) event.preventDefault();
}

function createCloseMenu(
  closeContextMenu: () => void,
  setMenuKey: (update: (key: number) => number) => void,
) {
  return () => {
    closeContextMenu();
    setMenuKey((key) => key + 1);
  };
}

function createChangeWorkflowOpenHandler(
  taskId: string,
  currentTaskId: { current: string },
  closeMenu: () => void,
  setOpen: (open: boolean) => void,
) {
  return () => {
    closeMenu();
    window.setTimeout(() => {
      if (currentTaskId.current === taskId) setOpen(true);
    }, 300);
  };
}

/** Opens the workspace transfer form for a task with a known source workspace. */
function createChangeWorkspaceHandler(
  store: object,
  task: { id: string; workspaceId?: string | null },
  closeMenu: () => void,
) {
  const sourceWorkspaceId = task.workspaceId;
  if (!sourceWorkspaceId) return undefined;
  return () => {
    closeMenu();
    requestTaskWorkspaceMove(store, task.id, sourceWorkspaceId);
  };
}

export function buildTaskRowUnlinkEntries(
  menu: ReturnType<typeof useTaskPRUnlinkMenu>,
  translateChoice: (choice: (typeof menu.choices)[number]) => string,
  loadingLabel: string,
): KanbanCardMenuEntry[] {
  const entries: KanbanCardMenuEntry[] = menu.choices.map((choice) => ({
    kind: "item",
    key: `unlink-task-pr-${choice.associationId}`,
    testId: `task-row-unlink-task-pr-${choice.associationId}`,
    label: translateChoice(choice),
    disabled: !menu.canUnlink || choice.pending,
    onSelect: () => void menu.unlink(choice.associationId),
  }));
  if (menu.isLoading) {
    entries.push({
      kind: "item",
      key: "loading-pull-requests",
      testId: "task-row-loading-pull-requests",
      icon: <IconLoader2 className="mr-2 h-4 w-4 animate-spin" aria-hidden="true" />,
      label: loadingLabel,
      disabled: true,
    });
  }
  return entries;
}

function buildTaskRowUnlinkEntriesForTask(
  menu: ReturnType<typeof useTaskPRUnlinkMenu>,
  t: ReturnType<typeof useTranslation>["t"],
): KanbanCardMenuEntry[] {
  return buildTaskRowUnlinkEntries(
    menu,
    (choice) =>
      t("github:removeFromTask", {
        repo: choice.owner ? `${choice.owner}/${choice.repo}` : choice.repo,
        prnumber: choice.number,
      }),
    t("github:loadingPullRequests"),
  );
}

function openedStampForTask(
  identity: { taskId: string; stamp: string } | null,
  task: TaskSwitcherItem,
): string | undefined {
  return identity?.taskId === task.id && identity.stamp === (task.interruptionStamp ?? "")
    ? identity.stamp
    : undefined;
}

function useTaskRowMoveMenu(
  props: ContextMenuProps,
  nestSources: OpenedNestSources,
  closeMenu: () => void,
) {
  const { task, stepsByWorkflowId, steps, onRequestMoveOptions, onBeforeMoveOptionsOpen } = props;
  const moveTasks = useTaskWorkflowMove();
  const { isMobile } = useResponsiveBreakpoint();
  const usesTouchDrawer = useTouchDrawer();
  const moveOptions = useTaskMoveOptions({
    taskId: task.id,
    workflowId: task.workflowId,
    steps: task.workflowId ? (stepsByWorkflowId?.[task.workflowId] ?? steps) : steps,
    closeMenu,
  });
  const onMoveToStepWithOptions = (targetStepId: string) => {
    if (onRequestMoveOptions && task.workflowId) {
      closeMenu();
      onRequestMoveOptions(task.id, task.workflowId, targetStepId);
      return;
    }
    if (isMobile) closeMenu();
    onBeforeMoveOptionsOpen?.();
    moveOptions.openMoveOptions(targetStepId);
  };
  const onSubmitWithOptions =
    !isMobile && !usesTouchDrawer && !onRequestMoveOptions
      ? moveOptions.submitMoveOptionsForStep
      : undefined;
  return {
    moveOptions,
    contextMenuProps: buildTaskContextMenuItemsProps(props, nestSources, closeMenu, moveTasks, {
      onMoveToStepWithOptions,
      onSubmitWithOptions,
      isMoving: moveOptions.isMoving,
    }),
  };
}

function useTaskRowMenuHandoff(
  task: TaskSwitcherItem,
  onRenameTask: ContextMenuProps["onRenameTask"],
  onCloseAutoFocus: (event: Event) => void,
  anchor: React.RefObject<HTMLDivElement | null>,
) {
  const pending = useRef<(() => void) | null>(null);
  const invoker = useRef<HTMLElement | null>(null);
  const sidebarOpener = useRef<HTMLElement | null>(null);
  const openFlag = useOpenTaskFlag();
  const flagRemoval = useTaskFlagRemoval(task.id);
  return {
    markInvoker: (event: React.MouseEvent<HTMLElement>) => {
      invoker.current =
        (event.target instanceof Element &&
          event.target.closest<HTMLElement>("button, [data-task-row-id]")) ||
        event.currentTarget;
    },
    preparePhoneOpen: () => {
      const row = anchor.current;
      if (!row?.contains(invoker.current)) {
        invoker.current =
          row?.querySelector<HTMLButtonElement>(".mobile-task-actions-button") ?? row;
      }
      const selector = row?.closest('[data-testid="app-nav-sheet"]')
        ? '[data-testid="app-nav-trigger"]'
        : '[data-testid="mobile-task-picker-trigger"]';
      sidebarOpener.current = document.querySelector<HTMLElement>(selector);
    },
    flag: openFlag
      ? {
          ...flagRemoval,
          edit: () => {
            pending.current = () => openFlag(task, invoker.current);
          },
        }
      : undefined,
    rename: onRenameTask
      ? (taskId: string, title: string) => {
          pending.current = () => onRenameTask(taskId, title);
        }
      : undefined,
    restoreFocus: () => {
      const element =
        anchor.current?.querySelector<HTMLButtonElement>(".mobile-task-actions-button") ??
        invoker.current;
      const target =
        element?.isConnected && element.getClientRects().length > 0
          ? element
          : sidebarOpener.current;
      target?.focus({ preventScroll: true });
      invoker.current = null;
    },
    close: (event: Event) => {
      const action = pending.current;
      if (!action) return onCloseAutoFocus(event);
      pending.current = null;
      event.preventDefault();
      queueMicrotask(action);
    },
  };
}

// This component coordinates the context menu and drag cancellation. Archive
// state lives in its focused adapter so unavailable actions stay unavailable.
export function TaskItemWithContextMenu(props: ContextMenuProps) {
  const { children, task } = props;
  const { t } = useTranslation();
  const prUnlinkMenu = useTaskPRUnlinkMenu(task.id, task.prInfo?.number);
  const store = useAppStoreApi();
  const { isFinePointer, isMobile } = useResponsiveBreakpoint();
  const {
    contextOpen,
    closeContextMenu,
    openedNestSources,
    openedInterruptionIdentity,
    handleContextOpenChange,
  } = useContextMenuOpenState(props, isMobile);
  const [menuKey, setMenuKey] = useState(0);
  const [changeWorkflowOpen, setChangeWorkflowOpen] = useState(false);
  const taskIdRef = useRef(task.id);
  taskIdRef.current = task.id;
  const closeMenu = createCloseMenu(closeContextMenu, setMenuKey);
  const archive = useTaskSwitcherArchiveConfirmation({
    task,
    onArchiveTask: props.onArchiveTask,
    isArchiving: task.isPendingRemoval === true,
    closeMenu,
  });
  const handoff = useTaskRowMenuHandoff(
    task,
    props.onRenameTask,
    archive.handleMenuCloseAutoFocus,
    archive.archiveAnchorRef,
  );
  const { handleOpenChange, triggerProps } = useMenuTouchDragCancel(isMobile, (open) => {
    if (isMobile && open) handoff.preparePhoneOpen();
    handleContextOpenChange(open);
    prUnlinkMenu.onOpenChange(open);
  });
  const changeWorkflowTriggerRef = archive.archiveAnchorRef;
  const archiveConfirmation = archive.archiveOpen ? archive.archiveConfirmation : undefined;
  const inlineArchiveConfirmation = isMobile || isFinePointer ? undefined : archiveConfirmation;
  const { moveOptions, contextMenuProps } = useTaskRowMoveMenu(props, openedNestSources, closeMenu);
  const nativeUnlinkEntries = buildTaskRowUnlinkEntriesForTask(prUnlinkMenu, t);
  const openedInterruptionStamp = openedStampForTask(openedInterruptionIdentity, task);

  const items = (
    <TaskContextMenuItems
      {...contextMenuProps}
      openedInterruptionStamp={openedInterruptionStamp}
      onRenameTask={handoff.rename}
      flagActions={handoff.flag}
      nativeUnlinkEntries={nativeUnlinkEntries}
      onArchiveTask={archive.requestArchive}
      onChangeWorkflow={createChangeWorkflowOpenHandler(
        task.id,
        taskIdRef,
        closeMenu,
        setChangeWorkflowOpen,
      )}
      onChangeWorkspace={createChangeWorkspaceHandler(store, task, closeMenu)}
    />
  );
  return (
    <>
      <TaskRowMenuPresentation
        task={task}
        open={contextOpen}
        menuKey={menuKey}
        isMobile={isMobile}
        handoff={handoff}
        onOpenChange={handleOpenChange}
        items={items}
        trigger={
          <div
            ref={archive.archiveAnchorRef}
            tabIndex={-1}
            onContextMenuCapture={handoff.markInvoker}
            {...triggerProps}
          >
            {cloneWithMenuOpen(children, contextOpen, inlineArchiveConfirmation)}
            {(isMobile || isFinePointer) && archiveConfirmation}
          </div>
        }
      />
      <TaskMoveOptionsSurface
        step={moveOptions.moveOptionsStep}
        isMoving={moveOptions.isMoving}
        onClose={moveOptions.closeMoveOptions}
        onSubmit={moveOptions.submitMoveOptions}
      />
      <ChangeWorkflowDialog
        open={changeWorkflowOpen}
        onOpenChange={setChangeWorkflowOpen}
        taskId={task.id}
        workspaceId={task.workspaceId ?? null}
        focusReturnRef={changeWorkflowTriggerRef}
      />
    </>
  );
}

function TaskRowMenuPresentation({
  task,
  open,
  menuKey,
  isMobile,
  handoff,
  onOpenChange,
  items,
  trigger,
}: {
  task: TaskSwitcherItem;
  open: boolean;
  menuKey: number;
  isMobile: boolean;
  handoff: ReturnType<typeof useTaskRowMenuHandoff>;
  onOpenChange: (open: boolean) => void;
  items: ReactNode;
  trigger: React.ReactElement;
}) {
  return (
    <>
      <ContextMenu key={isMobile ? "phone-trigger" : menuKey} onOpenChange={onOpenChange}>
        <SidebarActionSheetTrigger.Provider
          value={
            isMobile
              ? (event) => {
                  handoff.markInvoker(event);
                  onOpenChange(true);
                }
              : null
          }
        >
          <ContextMenuTrigger asChild>{trigger}</ContextMenuTrigger>
        </SidebarActionSheetTrigger.Provider>
        {!isMobile && (
          <ContextMenuContent
            onCloseAutoFocus={handoff.close}
            className="w-48"
            onInteractOutside={keepWorkflowMoveOpen}
            onMouseDown={stopMenuEvent}
            onPointerDown={stopMenuEvent}
            onTouchStart={stopMenuEvent}
            onClick={stopMenuEvent}
          >
            {items}
          </ContextMenuContent>
        )}
      </ContextMenu>
      {isMobile && open && (
        <TaskActionSheet
          key={task.id}
          taskTitle={task.title}
          onClose={() => onOpenChange(false)}
          onCloseAutoFocus={(event) => {
            handoff.close(event);
            if (event.defaultPrevented) return;
            event.preventDefault();
            handoff.restoreFocus();
          }}
        >
          {items}
        </TaskActionSheet>
      )}
    </>
  );
}

export type TaskContextMenuItemsProps = Omit<
  ContextMenuProps,
  | "children"
  | "onBeforeMoveOptionsOpen"
  | "onRequestMoveOptions"
  | "getNestCandidateTasks"
  | "getNestHierarchyTasks"
> & {
  /** Derived once from the row's own accepted removal membership. */
  isArchiving: boolean;
  nativeUnlinkEntries?: KanbanCardMenuEntry[];
  onChangeWorkflow?: () => void;
  /** Opens the workspace transfer form for this single task. */
  onChangeWorkspace?: () => void;
  flagActions?: TaskFlagMenuActions;
  closeMenu: () => void;
  moveTasks: ReturnType<typeof useTaskWorkflowMove>;
  onMoveToStepWithOptions?: (targetStepId: string) => void;
  onSubmitWithOptions?: (
    stepId: string,
    entryOptions: WorkflowMoveEntryOptions | undefined,
  ) => Promise<boolean>;
  moveOptionsBusy?: boolean;
  /** Stamp frozen when this menu opened; omitted after an identity replacement. */
  openedInterruptionStamp?: string;
};

function buildTaskContextMenuItemsProps(
  props: ContextMenuProps,
  nestSources: OpenedNestSources,
  closeMenu: () => void,
  moveTasks: ReturnType<typeof useTaskWorkflowMove>,
  moveOptions: {
    onMoveToStepWithOptions: (targetStepId: string) => void;
    onSubmitWithOptions?: (
      stepId: string,
      entryOptions: WorkflowMoveEntryOptions | undefined,
    ) => Promise<boolean>;
    isMoving?: boolean;
  },
): TaskContextMenuItemsProps {
  const {
    children: _children,
    onRequestMoveOptions: _onRequestMoveOptions,
    onBeforeMoveOptionsOpen: _onBeforeMoveOptionsOpen,
    getNestCandidateTasks: _getNestCandidateTasks,
    getNestHierarchyTasks: _getNestHierarchyTasks,
    ...rest
  } = props;
  return {
    ...rest,
    isArchiving: props.task.isPendingRemoval === true,
    nestCandidateTasks: nestSources.candidates ?? rest.nestCandidateTasks,
    nestHierarchyTasks: nestSources.hierarchy ?? rest.nestHierarchyTasks,
    onMoveToStepWithOptions: moveOptions.onMoveToStepWithOptions,
    onSubmitWithOptions: moveOptions.onSubmitWithOptions,
    moveOptionsBusy: moveOptions.isMoving,
    closeMenu,
    moveTasks,
  };
}

function TaskContextMenuItems(props: TaskContextMenuItemsProps) {
  const { task, selectedTaskIds } = props;
  // Right-clicking any row that's part of the active selection acts on the
  // whole selection, even a one-row selection. Right-clicking a non-selected
  // row acts on just that task and leaves the selection intact.
  const actingOnSelection = !!selectedTaskIds?.has(task.id);
  const actingIds = actingOnSelection ? [...selectedTaskIds!] : [task.id];

  // With several tasks selected, only actions that make sense for all of them
  // are offered. Single-task actions are hidden for that reduced menu.
  if (actingOnSelection && actingIds.length > 1) {
    return <BulkSelectionMenuItems {...props} actingIds={actingIds} />;
  }
  return (
    <>
      <TaskMenuRepositories names={props.countedRepositories} />
      <SingleSelectionMenuItems
        {...props}
        actingIds={actingIds}
        actingOnSelection={actingOnSelection}
      />
    </>
  );
}

function cloneWithMenuOpen(
  children: React.ReactElement<{ menuOpen?: boolean; archiveConfirmation?: ReactNode }>,
  menuOpen: boolean,
  archiveConfirmation?: ReactNode,
): React.ReactNode {
  if (isValidElement(children)) return cloneElement(children, { menuOpen, archiveConfirmation });
  return children;
}
