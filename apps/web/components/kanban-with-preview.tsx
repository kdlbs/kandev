"use client";

/* eslint-disable max-lines -- board preview owns the responsive board and desktop preview surface. */

import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type Dispatch,
  type SetStateAction,
} from "react";
import { useRouter } from "@/lib/routing/client-router";
import { KanbanBoard } from "./kanban-board";
import { TaskPreviewPanel } from "./task-preview-panel";
import { RightSidePanel } from "./right-side-panel";
import { useKanbanPreview } from "@/hooks/use-kanban-preview";
import { useRightPanelBridge } from "@/hooks/domains/coordinator/workspace-copilot-context";
import { useTaskSession } from "@/hooks/use-task-session";
import { useTaskSessions } from "@/hooks/use-task-sessions";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { Task } from "./kanban-card";
import type { KanbanState } from "@/lib/state/slices";
import type { AppState } from "@/lib/state/store";
import { linkToTask } from "@/lib/links";
import { findTaskInSnapshots } from "@/lib/kanban/find-task";
import { taskRemovalCoversTask } from "@/lib/state/task-removal";
import { isConfirmedSessionRemoved } from "@/lib/state/session-removal";
import { resolveDefaultSessionId } from "@/lib/session/default-session";
import { resolveEntrySessionId } from "@/lib/session/entry-session";
import { getLastFocusedSessionId } from "@/lib/session/last-focused-session";
import {
  usePreviewWorkflowStepMove,
  type PreviewStepMove,
} from "@/hooks/domains/kanban/use-preview-workflow-step-move";
import {
  useEnsureTaskSession,
  type UseEnsureTaskSessionResult,
} from "@/hooks/domains/session/use-ensure-task-session";
import { useTranslation } from "react-i18next";

type KanbanWithPreviewProps = {
  initialTaskId?: string;
  initialSessionId?: string;
};

export function shouldCloseMissingSelectedTask({
  isOpen,
  selectedTaskId,
  selectedTask,
  initialTaskId,
  kanbanIsLoading,
  hasLoadedTaskSources,
}: {
  isOpen: boolean;
  selectedTaskId: string | null | undefined;
  selectedTask: Task | null;
  initialTaskId?: string;
  kanbanIsLoading: boolean;
  hasLoadedTaskSources: boolean;
}): boolean {
  if (!isOpen || !selectedTaskId || selectedTask) return false;
  if (selectedTaskId === initialTaskId && (kanbanIsLoading || !hasLoadedTaskSources)) return false;
  return true;
}

export function hasLoadedKanbanTaskSources({
  activeWorkflowId,
  multiSnapshotCount,
}: {
  activeWorkflowId?: string | null;
  multiSnapshotCount: number;
}): boolean {
  return Boolean(activeWorkflowId) || multiSnapshotCount > 0;
}

function useUrlSync(selectedTaskId: string | null, selectedTaskSessionId: string | null) {
  useEffect(() => {
    if (typeof window === "undefined") return;

    const url = new URL(window.location.href);
    if (selectedTaskId) {
      url.searchParams.set("taskId", selectedTaskId);
    } else {
      url.searchParams.delete("taskId");
      url.searchParams.delete("sessionId");
    }

    if (selectedTaskId && selectedTaskSessionId) {
      url.searchParams.set("sessionId", selectedTaskSessionId);
    } else if (selectedTaskId) {
      // Task still open but no active session (e.g. all sessions deleted) —
      // drop any stale sessionId from the URL.
      url.searchParams.delete("sessionId");
    }

    window.history.replaceState(window.history.state ?? {}, "", url.toString());
  }, [selectedTaskId, selectedTaskSessionId]);
}

// The step disclosure closes itself on Escape via its own document-level
// Radix handling; without this guard the preview's window-level listener
// would also fire on the same keypress and close the whole panel instead of
// leaving the first Escape to the disclosure alone.
function useEscapeKey(isOpen: boolean, close: () => void, isDisclosureOpen: () => boolean) {
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      // `e.defaultPrevented` is the authoritative signal that an open actions
      // menu already consumed this exact keypress (its `onEscapeKeyDown`
      // calls `preventDefault()` during document-capture, which always runs
      // before this window-bubble listener sees the same event). Do not gate
      // on menu-open state read at listener-fire time instead: Radix's
      // Escape handling can synchronously re-render and re-attach this very
      // listener mid-dispatch, so that state can already read "closed" for
      // the SAME keypress that closed it (AC-TASKS-TASK-ACTIONS-MENU-001.11).
      if (e.key === "Escape" && isOpen && !isDisclosureOpen() && !e.defaultPrevented) {
        close();
      }
    };

    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [isOpen, close, isDisclosureOpen]);
}

/** Mirrors the previewed task id into the store so kanban cards can highlight
 * the currently-previewed card without prop-drilling through swimlanes. */
function useMirrorPreviewedTaskId(
  isOpen: boolean,
  selectedTaskId: string | null | undefined,
  setKanbanPreviewedTaskId: (taskId: string | null) => void,
) {
  useEffect(() => {
    setKanbanPreviewedTaskId(isOpen ? (selectedTaskId ?? null) : null);
  }, [isOpen, selectedTaskId, setKanbanPreviewedTaskId]);
  useEffect(() => {
    return () => setKanbanPreviewedTaskId(null);
  }, [setKanbanPreviewedTaskId]);
}

// Holds the user's explicit session pick for the selected task, resetting to null
// whenever the task changes. Uses React's "store previous props" pattern to avoid
// a setState-in-effect cascade (https://react.dev/reference/react/useState#storing-information-from-previous-renders).
function useSessionSelectionReset(
  selectedTaskId: string | null | undefined,
  initialValue: string | null = null,
): [string | null, Dispatch<SetStateAction<string | null>>] {
  const [value, setValue] = useState<string | null>(initialValue);
  const [prevTaskId, setPrevTaskId] = useState<string | null>(selectedTaskId ?? null);
  const currentTaskId = selectedTaskId ?? null;
  if (prevTaskId !== currentTaskId) {
    setPrevTaskId(currentTaskId);
    // Only reset on a real task-to-task transition. When prevTaskId is null we
    // are hydrating the initial task from the URL — preserve the seeded initialValue.
    if (prevTaskId !== null) {
      setValue(null);
    }
  }
  return [value, setValue];
}

function useSelectedTask(
  selectedTaskId: string | null | undefined,
  kanbanTasks: KanbanState["tasks"],
  snapshots: Record<string, { tasks: KanbanState["tasks"] }>,
) {
  return useMemo(() => {
    if (!selectedTaskId) return null;
    // The active workflow's tasks live in `kanban.tasks`, but cards from other
    // workflows can also appear in the board (multi-workflow swimlane view via
    // `kanbanMulti.snapshots`). Fall back to those so cross-workflow previews
    // are not auto-closed by the "task no longer exists" guard below.
    const task =
      kanbanTasks.find((t: KanbanState["tasks"][number]) => t.id === selectedTaskId) ??
      findTaskInSnapshots(selectedTaskId, snapshots);
    if (!task) return null;
    // Boot-hydrated snapshot tasks (backend `mapKanbanTaskState` entries) do
    // not carry workflowId, and useAllWorkflowSnapshots keeps those snapshots
    // as already-loaded instead of normalizing them. Derive the workflow id
    // from the snapshot key so the prevent-auto-start gate resolves the
    // task's OWN workflow steps — otherwise a non-active-workflow task would
    // be checked against the active workflow's steps and could auto-start a
    // terminal-step task despite the preference.
    let workflowId = task.workflowId;
    if (!workflowId) {
      for (const [snapshotWorkflowId, snapshot] of Object.entries(snapshots)) {
        if (snapshot.tasks.some((t) => t.id === selectedTaskId)) {
          workflowId = snapshotWorkflowId;
          break;
        }
      }
    }
    return {
      id: task.id,
      title: task.title,
      workflowStepId: task.workflowStepId,
      workflowId,
      state: task.state,
      isArchived: task.isArchived,
      description: task.description,
      projection: task.projection,
      descriptionTruncated: task.descriptionTruncated,
      position: task.position,
      repositoryId: task.repositoryId,
      repositories: task.repositories,
      primarySessionId: task.primarySessionId,
      parentTaskId: task.parentTaskId,
      primaryExecutorType: task.primaryExecutorType,
      workspaceMode: task.workspaceMode,
    };
  }, [selectedTaskId, kanbanTasks, snapshots]);
}

function useCloseMissingSelectedTask(params: {
  isOpen: boolean;
  selectedTaskId: string | null | undefined;
  selectedTask: Task | null;
  initialTaskId?: string;
  kanbanIsLoading: boolean;
  hasLoadedTaskSources: boolean;
  close: () => void;
}) {
  const {
    isOpen,
    selectedTaskId,
    selectedTask,
    initialTaskId,
    kanbanIsLoading,
    hasLoadedTaskSources,
    close,
  } = params;

  useEffect(() => {
    if (
      shouldCloseMissingSelectedTask({
        isOpen,
        selectedTaskId,
        selectedTask,
        initialTaskId,
        kanbanIsLoading,
        hasLoadedTaskSources,
      })
    ) {
      close();
    }
  }, [
    isOpen,
    selectedTaskId,
    selectedTask,
    initialTaskId,
    kanbanIsLoading,
    hasLoadedTaskSources,
    close,
  ]);
}

function usePreviewRemovalState(
  selectedTaskId: string | null | undefined,
  isOpen: boolean,
): { previewIsOpen: boolean; previewTaskId: string | null | undefined } {
  const isRemovingSelectedTask = useAppStore((state) =>
    selectedTaskId ? taskRemovalCoversTask(state.taskRemoval, selectedTaskId) : false,
  );
  const previewIsOpen = isOpen && !isRemovingSelectedTask;
  const previewTaskId = isRemovingSelectedTask ? null : selectedTaskId;

  return { previewIsOpen, previewTaskId };
}

function usePreviewTaskToggle(
  previewIsOpen: boolean,
  previewTaskId: string | null | undefined,
  open: (taskId: string) => void,
  close: () => void,
): (task: Task) => void {
  return useCallback(
    (task: Task) => {
      if (previewIsOpen && previewTaskId === task.id) close();
      else open(task.id);
    },
    [previewIsOpen, previewTaskId, open, close],
  );
}

function useSyncSelectedTaskActivity(params: {
  isOpen: boolean;
  selectedTaskId: string | null | undefined;
  activeSessionId: string | null;
  setActiveSession: (taskId: string, sessionId: string) => void;
  setActiveSessionAuto: (taskId: string, sessionId: string) => void;
  workflowFocusRequestActive: boolean;
  setActiveTask: (taskId: string) => void;
}) {
  const {
    isOpen,
    selectedTaskId,
    activeSessionId,
    setActiveSession,
    setActiveSessionAuto,
    workflowFocusRequestActive,
    setActiveTask,
  } = params;
  const appStore = useAppStoreApi();

  useEffect(() => {
    if (!isOpen || !selectedTaskId) return;
    const current = appStore.getState();
    if (
      current.tasks.activeTaskId === selectedTaskId &&
      current.tasks.activeSessionId === activeSessionId
    )
      return;
    const focus = current.workflowSessionFocus;
    if (
      (focus.intent?.taskId === selectedTaskId || focus.request?.taskId === selectedTaskId) &&
      !workflowFocusRequestActive
    )
      return;
    if (activeSessionId) {
      if (workflowFocusRequestActive) {
        setActiveSessionAuto(selectedTaskId, activeSessionId);
      } else {
        setActiveSession(selectedTaskId, activeSessionId);
      }
    } else {
      setActiveTask(selectedTaskId);
    }
  }, [
    activeSessionId,
    appStore,
    isOpen,
    selectedTaskId,
    setActiveSession,
    setActiveSessionAuto,
    workflowFocusRequestActive,
    setActiveTask,
  ]);
}

function ownsExplicitPreviewSelection(
  state: AppState,
  taskId: string | null | undefined,
  adoption: { taskId: string | null | undefined; navigationRevision: number },
): boolean {
  const request = state.workflowSessionFocus.request;
  if (request && request.taskId === taskId && request.sessionId === state.tasks.activeSessionId)
    return true;
  return (
    adoption.taskId === taskId &&
    state.taskRemoval.navigationRevision !== adoption.navigationRevision &&
    state.tasks.pinnedSessionId !== null &&
    state.tasks.pinnedSessionId === state.tasks.activeSessionId
  );
}

function initialPreviewSession(
  shared: string | null,
  preferred: string | null,
  explicit: boolean,
  isMember: (id: string) => boolean,
  sessions: Parameters<typeof resolveDefaultSessionId>[0],
) {
  if (!shared) return undefined;
  if (explicit) return shared;
  if (!isMember(shared) || (preferred && preferred !== shared && isMember(preferred)))
    return undefined;
  if (preferred === shared) return shared;
  const destination = resolveDefaultSessionId(sessions, shared);
  return isMember(destination) ? destination : undefined;
}

function useAdoptedPreviewSession(
  previewTaskId: string | null | undefined,
  isMember: (sessionId: string) => boolean,
  preferredSessionId: string | null,
  sessions: Parameters<typeof resolveDefaultSessionId>[0],
) {
  const sharedTaskId = useAppStore((state) => state.tasks.activeTaskId);
  const sharedSessionId = useAppStore((state) => state.tasks.activeSessionId);
  const navigationRevision = useAppStore((state) => state.taskRemoval.navigationRevision);
  const [adoption, setAdoption] = useState({
    taskId: previewTaskId,
    adopted: false,
    navigationRevision,
  });
  const explicit = useAppStore((state) =>
    ownsExplicitPreviewSelection(state, previewTaskId, adoption),
  );
  const adopted = adoption.taskId === previewTaskId && adoption.adopted;
  const initial = initialPreviewSession(
    sharedSessionId,
    preferredSessionId,
    explicit,
    isMember,
    sessions,
  );
  if (adoption.taskId !== previewTaskId) {
    setAdoption({ taskId: previewTaskId, adopted: false, navigationRevision });
  } else if (
    previewTaskId &&
    sharedTaskId === previewTaskId &&
    initial === sharedSessionId &&
    !adopted
  ) {
    setAdoption({ taskId: previewTaskId, adopted: true, navigationRevision });
  }
  if (sharedTaskId !== previewTaskId) return undefined;
  return adopted ? sharedSessionId : initial;
}

function usePreviewSessionDiscovery(
  taskId: string | null | undefined,
  userSelectedSessionId: string | null,
  primarySessionId: string | null | undefined,
  fallbackSessionId: string | null,
) {
  const { sessions, isLoaded } = useTaskSessions(taskId ?? null);
  const sessionState = useAppStore((state) => state.taskSessions);
  const lastSessionByTaskId = useAppStore((state) => state.tasks.lastSessionByTaskId);
  const isMember = (sessionId: string) =>
    isLoaded &&
    !isConfirmedSessionRemoved(sessionState, sessionId) &&
    sessions.some((session) => session.id === sessionId && session.task_id === taskId);
  const adopted = useAdoptedPreviewSession(taskId, isMember, userSelectedSessionId, sessions);
  if (adopted !== undefined) return adopted;
  const defaultEntrySessionId = taskId
    ? resolveEntrySessionId(sessions, {
        taskId,
        rememberedSessionId: getLastFocusedSessionId(taskId, lastSessionByTaskId),
        primarySessionId,
      })
    : null;
  const candidates = [
    userSelectedSessionId,
    defaultEntrySessionId,
    fallbackSessionId,
    sessions.find((session) => session.is_primary)?.id,
  ];
  return candidates.find((sessionId) => sessionId && isMember(sessionId)) ?? null;
}

function usePreviewSessionFocus({
  previewIsOpen,
  previewTaskId,
  selectedTask,
  selectedTaskSessionId,
  userSelectedSessionId,
  setUserSelectedSessionId,
}: {
  previewIsOpen: boolean;
  previewTaskId: string | null | undefined;
  selectedTask: Task | null;
  selectedTaskSessionId: string | null;
  userSelectedSessionId: string | null;
  setUserSelectedSessionId: (sessionId: string | null) => void;
}) {
  const setActiveTask = useAppStore((state) => state.setActiveTask);
  const setActiveSession = useAppStore((state) => state.setActiveSession);
  const setActiveSessionAuto = useAppStore((state) => state.setActiveSessionAuto);
  const workflowFocusRequest = useAppStore((state) => state.workflowSessionFocus.request);
  const acknowledgeWorkflowSessionFocus = useAppStore(
    (state) => state.acknowledgeWorkflowSessionFocus,
  );
  const discoveredSessionId = usePreviewSessionDiscovery(
    previewTaskId,
    userSelectedSessionId,
    selectedTask?.primarySessionId,
    selectedTaskSessionId,
  );
  let activeSessionId: string | null = null;
  if (previewTaskId) {
    if (workflowFocusRequest?.taskId === previewTaskId) {
      activeSessionId = workflowFocusRequest.sessionId;
    } else {
      activeSessionId = discoveredSessionId;
    }
  }

  const handleSessionChange = useCallback(
    (sessionId: string | null) => {
      setUserSelectedSessionId(sessionId);
      if (previewTaskId && sessionId) setActiveSession(previewTaskId, sessionId);
    },
    [previewTaskId, setActiveSession, setUserSelectedSessionId],
  );

  useEffect(() => {
    if (
      !previewIsOpen ||
      !previewTaskId ||
      workflowFocusRequest?.taskId !== previewTaskId ||
      discoveredSessionId !== workflowFocusRequest.sessionId
    ) {
      return;
    }
    setUserSelectedSessionId(null);
    setActiveSessionAuto(previewTaskId, workflowFocusRequest.sessionId);
    acknowledgeWorkflowSessionFocus(workflowFocusRequest.requestId);
  }, [
    acknowledgeWorkflowSessionFocus,
    discoveredSessionId,
    previewIsOpen,
    previewTaskId,
    setActiveSessionAuto,
    setUserSelectedSessionId,
    workflowFocusRequest,
  ]);

  useSyncSelectedTaskActivity({
    isOpen: previewIsOpen,
    selectedTaskId: previewTaskId,
    activeSessionId,
    setActiveSession,
    setActiveSessionAuto,
    workflowFocusRequestActive: workflowFocusRequest?.taskId === previewTaskId,
    setActiveTask,
  });

  return { activeSessionId, handleSessionChange };
}

/** The board preview sharing the right-hand slot with the workspace copilot. */
function useKanbanPreviewInSlot(initialTaskId: string | undefined) {
  const { copilotHoldsPanel, claimPreview, releasePreview } = useRightPanelBridge();
  const {
    selectedTaskId,
    isOpen,
    previewWidthPx,
    open: openPreview,
    close: closePreview,
    displace,
    updatePreviewWidth,
  } = useKanbanPreview({
    initialTaskId,
    displaced: copilotHoldsPanel,
    onClose: () => {
      // Cleanup handled by close
    },
  });

  // The copilot holding the right-hand slot hides the preview; it never clears
  // it, so the saved task returns once the copilot closes.
  useEffect(() => displace(copilotHoldsPanel), [displace, copilotHoldsPanel]);
  // A URL-driven preview is an explicit open and takes the slot.
  useEffect(() => {
    if (initialTaskId) claimPreview();
  }, [initialTaskId, claimPreview]);

  const open = useCallback(
    (taskId: string) => {
      claimPreview();
      openPreview(taskId);
    },
    [claimPreview, openPreview],
  );
  const close = useCallback(() => {
    closePreview();
    releasePreview();
  }, [closePreview, releasePreview]);

  return { selectedTaskId, isOpen, previewWidthPx, open, close, updatePreviewWidth };
}

export function KanbanWithPreview({ initialTaskId, initialSessionId }: KanbanWithPreviewProps) {
  const router = useRouter();
  const { isMobile } = useResponsiveBreakpoint();

  // Get tasks from the kanban store
  const kanbanTasks = useAppStore((state) => state.kanban.tasks);
  const kanbanWorkflowId = useAppStore((state) => state.kanban.workflowId);
  const kanbanIsLoading = useAppStore((state) => state.kanban.isLoading ?? false);
  const kanbanMultiSnapshots = useAppStore((state) => state.kanbanMulti.snapshots);
  const setKanbanPreviewedTaskId = useAppStore((state) => state.setKanbanPreviewedTaskId);
  const hasLoadedTaskSources = hasLoadedKanbanTaskSources({
    activeWorkflowId: kanbanWorkflowId,
    multiSnapshotCount: Object.keys(kanbanMultiSnapshots).length,
  });

  const { selectedTaskId, isOpen, previewWidthPx, open, close, updatePreviewWidth } =
    useKanbanPreviewInSlot(initialTaskId);

  const { previewIsOpen, previewTaskId } = usePreviewRemovalState(selectedTaskId, isOpen);

  useMirrorPreviewedTaskId(previewIsOpen, previewTaskId, setKanbanPreviewedTaskId);

  // Use custom hooks for session management
  const { sessionId: selectedTaskSessionId } = useTaskSession(previewTaskId ?? null);

  // User-selected tab overrides the default primary session pick.
  // Reset when the selected task changes.
  const [userSelectedSessionId, setUserSelectedSessionId] = useSessionSelectionReset(
    selectedTaskId,
    initialSessionId ?? null,
  );

  // Gates the preview's own Escape-to-close so a first Escape only closes an
  // open actions menu (AC-TASKS-TASK-ACTIONS-MENU-001.11): this reads the
  // pre-keypress state, since the window `keydown` listener below runs after
  // Radix's own Escape handling has requested the menu close for this same
  // keypress but before that state update has re-rendered.
  const [actionsMenuOpen, setActionsMenuOpen] = useState(false);

  const selectedTask = useSelectedTask(selectedTaskId, kanbanTasks, kanbanMultiSnapshots);
  const previewStepMove = usePreviewWorkflowStepMove(selectedTaskId, selectedTask);

  useCloseMissingSelectedTask({
    isOpen,
    selectedTaskId,
    selectedTask,
    initialTaskId,
    kanbanIsLoading,
    hasLoadedTaskSources,
    close,
  });

  // Auto-start a session when the preview opens on a task with no session,
  // mirroring the full task page so the preview doesn't dead-end on
  // "No agents yet." Direct route selections are excluded because /t/:id is
  // also used by launch flows that intentionally create a specific session
  // after the page is open.
  const ensureSession = useEnsureTaskSession(selectedTask, {
    enabled: previewIsOpen && previewTaskId !== initialTaskId,
  });

  const handleNavigateToTask = useCallback(
    (task: Task) => {
      router.push(linkToTask(task.id));
    },
    [router],
  );

  const { activeSessionId, handleSessionChange } = usePreviewSessionFocus({
    previewIsOpen,
    previewTaskId,
    selectedTask,
    selectedTaskSessionId,
    userSelectedSessionId,
    setUserSelectedSessionId,
  });

  useUrlSync(previewTaskId ?? null, previewIsOpen ? (activeSessionId ?? null) : null);

  const handlePreviewTaskWithData = usePreviewTaskToggle(previewIsOpen, previewTaskId, open, close);

  useEscapeKey(previewIsOpen && !actionsMenuOpen, close, previewStepMove.isDisclosureOpen);

  return (
    <BoardPreviewSurface
      widthPx={previewWidthPx}
      onWidthChange={updatePreviewWidth}
      isOpen={!isMobile && previewIsOpen}
      selectedTask={previewIsOpen ? selectedTask : null}
      activeSessionId={previewIsOpen ? activeSessionId : null}
      ensureSession={ensureSession}
      stepMove={previewStepMove}
      onPreviewTask={handlePreviewTaskWithData}
      onNavigateToTask={handleNavigateToTask}
      onClose={close}
      onSessionChange={handleSessionChange}
      onActionsMenuOpenChange={setActionsMenuOpen}
    />
  );
}

type PreviewSurfaceProps = {
  widthPx: number;
  onWidthChange: (widthPx: number) => void;
  isOpen: boolean;
  selectedTask: Task | null;
  activeSessionId: string | null;
  ensureSession: UseEnsureTaskSessionResult;
  stepMove: PreviewStepMove;
  onPreviewTask: (task: Task) => void;
  onNavigateToTask: (task: Task) => void;
  onClose: () => void;
  onSessionChange: (sessionId: string | null) => void;
  onActionsMenuOpenChange: (open: boolean) => void;
};

function previewPanelStepProps(stepMove: PreviewStepMove) {
  return {
    workflowSteps: stepMove.workflowSteps,
    currentStepId: stepMove.currentStepId,
    taskWorkflowId: stepMove.taskWorkflowId,
    isArchived: stepMove.isArchived,
    movingToStepId: stepMove.movingToStepId,
    progressByStepId: stepMove.progressByStepId,
    agentLabelsByProfileId: stepMove.agentLabelsByProfileId,
    onMoveStep: stepMove.handleMove,
    onDisclosureOpenChange: stepMove.handleDisclosureOpenChange,
    moveError: stepMove.moveError,
  };
}

function BoardPreviewSurface({
  widthPx,
  onWidthChange,
  isOpen,
  selectedTask,
  activeSessionId,
  ensureSession,
  stepMove,
  onPreviewTask,
  onNavigateToTask,
  onClose,
  onSessionChange,
  onActionsMenuOpenChange,
}: PreviewSurfaceProps) {
  const { t } = useTranslation();
  return (
    <RightSidePanel
      open={isOpen}
      onClose={onClose}
      widthPx={widthPx}
      onWidthChange={onWidthChange}
      backdropLabel={t("kanban:closePreview")}
      main={
        <KanbanBoard
          onPreviewTask={onPreviewTask}
          onOpenTask={onNavigateToTask}
          onBeforeEdit={onClose}
        />
      }
    >
      <TaskPreviewPanel
        task={selectedTask}
        sessionId={activeSessionId}
        ensureSession={ensureSession}
        onClose={onClose}
        onMaximize={(task) => onNavigateToTask(task)}
        onSessionChange={onSessionChange}
        {...previewPanelStepProps(stepMove)}
        onActionsMenuOpenChange={onActionsMenuOpenChange}
      />
    </RightSidePanel>
  );
}
