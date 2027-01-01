import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  IconAlertCircleOff,
  IconArchive,
  IconArrowRight,
  IconFlag,
  IconHierarchy3,
  IconRefresh,
  IconSubtask,
} from "@tabler/icons-react";
import { useWorkflowStepMetadata } from "@/hooks/domains/kanban/use-workflow-step-metadata";
import { useOpenTaskGraph } from "@/hooks/domains/task/use-open-task-graph";
import { pendingTaskRemovalAction } from "@/lib/state/task-removal";
import { useTaskTurnError } from "@/hooks/use-task-turn-error";
import { useTaskPRUnlinkMenu } from "@/hooks/domains/github/use-task-pr-unlink-menu";
import { useSidebarTaskPrefs } from "@/hooks/domains/sidebar/use-sidebar-task-prefs";
import { usePaletteTaskDetail } from "@/hooks/use-palette-task-actions";
import type { CommandItem } from "@/lib/commands/types";
import { requestTaskWorkspaceMove } from "@/lib/kanban/task-workspace-move-request";
import { useAppStore, useAppStoreApi } from "./state-provider";
import { useToast } from "./toast-provider";
import { useSidebarData, useTaskRowActions } from "./task/task-session-sidebar";
import { SidebarDialogs, type SidebarDialogsActions } from "./task/task-session-sidebar-dialogs";
import { useSidebarTaskLinking } from "./task/task-session-sidebar-task-linking";
import { TaskMoveOptionsSurface, useTaskMoveOptions } from "./task/task-move-context-menu";
import { ChangeWorkflowDialog } from "./task/change-workflow-dialog";
import { TaskArchiveConfirmation } from "./task/task-archive-confirmation";
import { TaskFlagEditorProvider, useOpenTaskFlag } from "./task/task-flag-editor-provider";
import { useTaskFlagRemoval } from "./task/task-flag-menu-item";
import { buildTaskRowUnlinkEntries } from "./task/task-switcher-context-menu";
import type { TaskSwitcherItem } from "./task/task-switcher-types";
import { useTaskCommandChoices, pluginCommandChoices } from "./task-command-choices";
import { buildSidebarTaskCommands } from "./task-command-items";
import { PaletteTaskActions } from "./palette-task-actions";

type Props = {
  focusReturnRef: React.RefObject<HTMLElement | null>;
  taskId: string;
  workspaceId: string;
  title: string;
  openTask: () => void;
  active: boolean;
  close: () => void;
  shortcut: (event: React.KeyboardEvent) => void;
  restore: (event: Event) => void;
  dispatch: (action: () => void) => void;
};

function useExtraActions(
  task: TaskSwitcherItem,
  actions: ReturnType<typeof useTaskRowActions>,
  archive: () => void,
) {
  const { t } = useTranslation();
  const openFlag = useOpenTaskFlag();
  const removal = useTaskFlagRemoval(task.id);
  const { showInGraph } = useOpenTaskGraph();
  const { dismiss, pendingStamp } = useTaskTurnError();
  const stamp = task.turnError?.stamp;
  const menu = useTaskPRUnlinkMenu(task.id, task.prInfo?.number);
  const { onOpenChange } = menu;
  useEffect(() => {
    if (!task.isArchived) onOpenChange(true);
  }, [onOpenChange, task.isArchived]);
  const unlink = buildTaskRowUnlinkEntries(
    menu,
    (choice) =>
      t("github:removeFromTask", {
        repo: choice.owner ? `${choice.owner}/${choice.repo}` : choice.repo,
        prnumber: choice.number,
      }),
    t("github:loadingPullRequests"),
  ).flatMap((entry) => pluginCommandChoices(entry, "edit"));
  const editFlag = () => openFlag?.(task, null);
  const flag: CommandItem = {
    id: "flag",
    label: t("sidebar:addFlag"),
    icon: <IconFlag />,
    group: "edit",
    action: editFlag,
  };
  if (task.flagNote) {
    flag.label = t("sidebar:changeFlag");
    flag.children = [
      { id: "edit-flag", label: t("sidebar:editFlag"), group: "edit", action: editFlag },
      {
        id: "remove-flag",
        label: t("sidebar:removeFlag"),
        group: "edit",
        destructive: true,
        disabled: removal.removing,
        action: () => void removal.remove(),
      },
    ];
  }
  return {
    flag,
    unlink,
    dismiss: stamp
      ? {
          id: "dismiss",
          group: "mark",
          label: t("task:dismissTurnError"),
          icon: <IconAlertCircleOff />,
          disabled: pendingStamp === stamp,
          action: () => void dismiss(task.id, stamp),
        }
      : undefined,
    graph: {
      id: "graph",
      group: "relationships",
      label: t("task:taskGraphShowInGraph"),
      icon: <IconHierarchy3 />,
      action: () => showInGraph(task.id, task.workflowId),
    },
    subtask: {
      id: "subtask",
      group: "relationships",
      label: t("task:createSubtask"),
      icon: <IconSubtask />,
      action: () => actions.handleCreateSubtask(task.id, task.title),
    },
    archive: {
      id: "archive",
      group: "remove",
      label: t("task:archive"),
      icon: <IconArchive />,
      action: archive,
    },
  };
}

function hasDialog(a: SidebarDialogsActions) {
  return Boolean(
    a.renamingTask ||
    a.editingTask ||
    a.detachingTask ||
    a.deletingTask ||
    a.creatingSubtask ||
    a.linkingPullRequestTask ||
    a.linkingIssueTask ||
    a.linkingMergeRequestTask ||
    a.linkingExternalIssueTask,
  );
}

function useResultCommands(
  task: TaskSwitcherItem,
  data: ReturnType<typeof useSidebarData>,
  workspaceId: string,
) {
  const store = useAppStoreApi();
  const { t } = useTranslation();
  const actions = useTaskRowActions(store, data.allTasks, workspaceId);
  const prefs = useSidebarTaskPrefs();
  const linkHandlers = useSidebarTaskLinking(workspaceId, actions);
  const [nestingOpen, setNestingOpen] = useState(false);
  const [workflow, setWorkflow] = useState(false);
  const [archive, setArchive] = useState(false);
  const move = useTaskMoveOptions({
    taskId: task.id,
    workflowId: task.workflowId,
    steps: data.stepsByWorkflowId[task.workflowId ?? ""],
  });
  const result = useExtraActions(task, actions, () => setArchive(true));
  const choices = useTaskCommandChoices({
    task,
    nestingOpen,
    workflows: data.workflows,
    stepsByWorkflowId: data.stepsByWorkflowId,
    linkHandlers: task.isArchived ? {} : linkHandlers,
    openMoveOptions: move.openMoveOptionsStep,
    onChangeWorkflow: () => setWorkflow(true),
    moveImmediately: (step) => void move.moveImmediately(step),
  });
  const commands = buildSidebarTaskCommands({
    task,
    t,
    ...choices,
    result,
    isPinned: prefs.pinnedTaskIds.includes(task.id),
    disabled: actions.isDeleting || task.isPendingRemoval,
    onPin: () => prefs.togglePinnedTask(task.id),
    onEdit: () => actions.handleEditTask(task),
    onRename: () => actions.handleRenameTask(task.id, task.title),
    onDetach: () => actions.handleDetachTask(task.id),
    onDelete: () => actions.handleDeleteTask(task.id),
    onChangeWorkspace: () => requestTaskWorkspaceMove(store, task.id, workspaceId),
  });
  return { commands, actions, setNestingOpen, workflow, setWorkflow, archive, setArchive, move };
}

function ResultActions(
  props: Props & {
    task: TaskSwitcherItem;
    data: ReturnType<typeof useSidebarData>;
    flag: boolean;
    open: CommandItem;
    status?: string;
    retry: () => void;
  },
) {
  const { task, data, workspaceId, active, close } = props;
  const { commands, actions, setNestingOpen, workflow, setWorkflow, archive, setArchive, move } =
    useResultCommands(task, data, workspaceId);
  const { t } = useTranslation();
  const anchor = useRef<HTMLDivElement>(null);
  const repositories = useAppStore((state) => state.repositories.itemsByWorkspaceId[workspaceId]);
  const handedOff = Boolean(
    props.flag || archive || workflow || move.moveOptionsStep || hasDialog(actions),
  );
  useEffect(() => {
    if (!active && !handedOff) close();
  }, [active, handedOff, close]);
  if (!data.tasksWithRepositories.length) {
    const items = [props.open];
    if (props.status === "error")
      items.push({
        id: "retry",
        group: "retry",
        label: t("task:retry"),
        icon: <IconRefresh />,
        action: props.retry,
      });
    return (
      <PaletteTaskActions
        {...props}
        items={items}
        status={t(props.status === "error" ? "task:loadActionsFailed" : "task:loading")}
      />
    );
  }
  if (active)
    return (
      <PaletteTaskActions
        {...props}
        onNestingChange={setNestingOpen}
        title={task.title}
        workflow={task.workflowName}
        items={[props.open, ...commands]}
      />
    );
  return (
    <>
      {hasDialog(actions) && (
        <SidebarDialogs
          actions={actions}
          repositories={repositories ?? []}
          workspaceId={workspaceId}
          stepsByWorkflowId={data.stepsByWorkflowId}
        />
      )}
      {archive && (
        <TaskArchiveConfirmation
          open
          forceDialog
          focusReturnRef={props.focusReturnRef}
          anchorRef={anchor}
          taskId={task.id}
          taskTitle={task.title}
          executorType={task.remoteExecutorType}
          isInFlight={task.foregroundActivity != null}
          isArchiving={actions.isArchiving}
          onOpenChange={setArchive}
          onConfirm={({ cascade }) => actions.handleArchiveTask(task.id, { cascade })}
        />
      )}
      {move.moveOptionsStep && (
        <TaskMoveOptionsSurface
          focusReturnRef={props.focusReturnRef}
          step={move.moveOptionsStep}
          isMoving={move.isMoving}
          onClose={move.closeMoveOptions}
          autoFocusInstructions
          onSubmit={(options, stepAgentProfileId) =>
            !task.isArchived && move.submitMoveOptions(options, stepAgentProfileId)
          }
        />
      )}
      {workflow && (
        <ChangeWorkflowDialog
          open
          focusReturnRef={props.focusReturnRef}
          onOpenChange={setWorkflow}
          taskId={task.id}
          workspaceId={workspaceId}
        />
      )}
    </>
  );
}

export function PaletteTaskHost(props: Props) {
  const { workspaceId, taskId, close } = props;
  const { t } = useTranslation();
  const { toast } = useToast();
  const [flag, setFlag] = useState(false);
  const { row, status, unavailable, retry } = usePaletteTaskDetail(taskId, workspaceId);
  const subject = useMemo(
    () => (row ? [{ ...row, _workflowId: row.workflowId ?? "" }] : []),
    [row],
  );
  const sidebar = useSidebarData(workspaceId, true, subject);
  const task = sidebar.tasksWithRepositories[0];
  const workflowId = task?.workflowId;
  const missingSteps =
    workflowId && !task.isArchived && !sidebar.stepsByWorkflowId[workflowId]?.length
      ? workflowId
      : null;
  const metadata = useWorkflowStepMetadata(missingSteps);
  const data =
    missingSteps && metadata.length
      ? {
          ...sidebar,
          stepsByWorkflowId: {
            ...sidebar.stepsByWorkflowId,
            [missingSteps]: [...metadata].sort((a, b) => a.position - b.position),
          },
        }
      : sidebar;
  const pending = useAppStore((state) =>
    pendingTaskRemovalAction(state.taskRemoval, taskId, workspaceId),
  );
  const invalid =
    unavailable || data.workspaceContextAccessDenied || (props.active && Boolean(pending));
  useEffect(() => {
    if (invalid) {
      close();
      if (props.active) toast({ variant: "error", title: t("task:loadActionsFailed") });
    } else if (!props.active && !task) close();
  }, [close, invalid, props.active, task, t, toast]);
  const open = {
    id: "open",
    group: "open",
    label: t("task:openTask"),
    icon: <IconArrowRight />,
    action: props.openTask,
  };
  if (invalid) return null;
  return (
    <TaskFlagEditorProvider onHandoff={setFlag} focusFallback={props.focusReturnRef}>
      <ResultActions
        {...props}
        task={task ?? { id: taskId, title: props.title, workspaceId }}
        status={status === "ready" ? undefined : status}
        retry={retry}
        data={data}
        flag={flag}
        open={open}
      />
    </TaskFlagEditorProvider>
  );
}
