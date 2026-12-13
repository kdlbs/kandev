"use client";

import { useEffect, useState, useCallback, useRef, useMemo } from "react";
import { useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import TaskLink from "@/components/routing/task-link";
import {
  IconPlayerPause,
  IconPlayerPlay,
  IconPlus,
  IconRestore,
  IconTrash,
  IconPaperclip,
} from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Label } from "@kandev/ui/label";
import { Switch } from "@kandev/ui/switch";
import { TaskProperties } from "./task-properties";
import { OfficeTaskDetailHeader, OfficeTaskDetailMetadata } from "./office-task-detail-header";
import { OfficeTaskMobileActions } from "./office-task-mobile-actions";
import { ChatActivityTabs } from "./chat-activity-tabs";
import { ExecutionIndicator } from "@/app/office/components/execution-indicator";
import { useOfficeTopbar } from "@/app/office/components/office-topbar-context";
import { useAppStore } from "@/components/state-provider";
import { selectOfficeTaskIsRunning } from "@/lib/state/slices/office/selectors";
import type { ParentCrumb } from "@/components/page-topbar";
import { TaskDocuments } from "./task-documents";
import { TaskDetailContextPanel } from "../task-detail-context-panel";
import { useTaskContext } from "@/hooks/use-task-context";
import { StatusIcon } from "@/app/office/tasks/[id]/status-icon";
import { StageProgressBar } from "./stage-progress-bar";
import { SubtaskStepper } from "./subtask-stepper";
import { hasBlockerChain } from "./workflow-sort";
import { NewTaskDialog } from "@/app/office/components/new-task-dialog";
import { ActiveSessionRefProvider } from "./components/active-session-ref-context";
import { TopbarWorkingIndicator } from "./components/topbar-working-indicator";
import { TaskTitleEditable } from "./components/task-title-editable";
import { TaskDescriptionEditable } from "./components/task-description-editable";
import { TreeCancelDialog } from "@/components/task/TreeCancelDialog";
import {
  cancelTaskTree,
  pauseTaskTree,
  previewTaskTree,
  restoreTaskTree,
  resumeTaskTree,
  type TreeHold,
  type TreePreview,
} from "@/lib/api/domains/tree-api";
import type {
  Task,
  TaskComment,
  TaskActivityEntry,
  TaskSession,
  TimelineEvent,
} from "@/app/office/tasks/[id]/types";
import { toast } from "@/lib/toast/sonner";
import { useTaskStatusSummary } from "@/hooks/domains/task/use-task-status-summary";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";

const COMMENTABLE_DONE_SESSION_STATES = new Set<TaskSession["state"]>([
  "CREATED",
  "STARTING",
  "RUNNING",
  "IDLE",
  "WAITING_FOR_INPUT",
  "COMPLETED",
]);

type OfficeSimplePaneProps = {
  task: Task;
  comments: TaskComment[];
  timeline?: TimelineEvent[];
  activity: TaskActivityEntry[];
  sessions: TaskSession[];
  onToggleAdvanced?: () => void;
  onCommentsChanged?: () => void;
  surface?: "page" | "peek";
  onClose?: () => void;
};

function useChatTaskWithLiveStatusSummary(task: Task): Task {
  const statusSummary = useTaskStatusSummary(task.id, task.statusSummary);
  return useMemo(
    () => ({
      ...task,
      statusSummary,
    }),
    [statusSummary, task],
  );
}

function sessionSortTime(session: TaskSession): number {
  const value = session.updatedAt ?? session.completedAt ?? session.startedAt ?? "";
  const time = Date.parse(value);
  return Number.isNaN(time) ? 0 : time;
}

function latestSession(sessions: TaskSession[]): TaskSession | undefined {
  return sessions.reduce<TaskSession | undefined>((latest, session) => {
    if (!latest) return session;
    return sessionSortTime(session) >= sessionSortTime(latest) ? session : latest;
  }, undefined);
}

function commentsReadOnly(task: Task, sessions: TaskSession[]): boolean {
  if (task.status === "cancelled") return true;
  if (task.status !== "done") return false;
  const session = latestSession(sessions);
  return !session || !COMMENTABLE_DONE_SESSION_STATES.has(session.state);
}

/** The task's ancestry as crumb data: the Tasks list, then the parent task when there is one. */
function taskCrumbParents(task: Task, tasksLabel: string): ParentCrumb[] {
  const parents: ParentCrumb[] = [{ label: tasksLabel, href: "/office/tasks" }];
  // Guard on the fields the crumb renders: parentId feeds the href and
  // parentTitle the label. parentIdentifier alone must not produce a crumb
  // that links to /office/tasks/undefined.
  if (task.parentId && task.parentTitle) {
    parents.push({ label: task.parentTitle, href: `/office/tasks/${task.parentId}` });
  }
  return parents;
}

function useSimplePaneTopbar(task: Task, onToggleAdvanced?: () => void, active = true) {
  const { t } = useTranslation();
  const { isFullDesktop } = useResponsiveBreakpoint();
  const isRunning = useAppStore((state) => selectOfficeTaskIsRunning(state, task));
  useOfficeTopbar(
    active
      ? {
          title: t("task:task"),
          parents: taskCrumbParents(task, t("task:tasks")),
          leftActions: <TopbarWorkingIndicator taskId={task.id} />,
          actions: (
            <>
              <ExecutionIndicator status={task.status} isRunning={isRunning} />
              {!isFullDesktop ? (
                <OfficeTaskMobileActions taskId={task.id} onToggleAdvanced={onToggleAdvanced} />
              ) : (
                <>
                  {onToggleAdvanced && (
                    <div className="flex items-center gap-2">
                      <Label
                        htmlFor="advanced-toggle"
                        className="text-xs text-muted-foreground cursor-pointer"
                      >
                        {t("task:advanced")}
                      </Label>
                      <Switch
                        id="advanced-toggle"
                        checked={false}
                        onCheckedChange={() => onToggleAdvanced()}
                      />
                    </div>
                  )}
                  <TaskLink
                    taskId={task.id}
                    className="text-xs text-muted-foreground underline-offset-2 hover:underline cursor-pointer whitespace-nowrap"
                    data-testid="task-cross-link"
                  >
                    {t("task:openInAdvancedView")}
                  </TaskLink>
                </>
              )}
            </>
          ),
        }
      : null,
  );
}

function ChildIssuesList({
  items,
  activeHold,
  touchSized,
}: {
  items: Task["children"];
  activeHold: TreeHold | null;
  touchSized: boolean;
}) {
  const { t } = useTranslation();
  if (items.length === 0) return null;
  const holdLabel = activeHold?.mode === "pause" ? t("task:paused") : t("task:cancelledTree");
  return (
    <div className="mt-8" data-testid="child-issues-list">
      <h2 className="text-sm font-semibold mb-4">
        {t("task:subtasksHeading", { count: items.length })}
      </h2>
      <div className="border border-border rounded-lg divide-y divide-border">
        {items.map((child) => (
          <Link
            key={child.id}
            href={`/office/tasks/${child.id}`}
            className={`flex cursor-pointer items-center gap-2 px-4 py-2.5 text-sm transition-colors hover:bg-muted/50 ${touchSized ? "min-h-11" : ""}`}
          >
            <StatusIcon status={child.status} className="h-3.5 w-3.5 shrink-0" />
            <span className="text-xs text-muted-foreground font-mono shrink-0">
              {child.identifier}
            </span>
            <span className="flex-1 truncate">{child.title}</span>
            {activeHold && <Badge variant="outline">{holdLabel}</Badge>}
          </Link>
        ))}
      </div>
    </div>
  );
}

function TaskRelatedSections({
  task,
  activeHold,
  touchSized,
}: {
  task: Task;
  activeHold: TreeHold | null;
  touchSized: boolean;
}) {
  return (
    <>
      <TaskDocuments taskId={task.id} />
      <TaskContextSection taskId={task.id} revisionKey={task.updatedAt} />
      {hasBlockerChain(task.children) ? (
        <SubtaskStepper items={task.children} activeHold={activeHold} touchSized={touchSized} />
      ) : (
        <ChildIssuesList items={task.children} activeHold={activeHold} touchSized={touchSized} />
      )}
    </>
  );
}

// Takes a catalog key rather than resolved copy: the call sites are plain
// click handlers, and the success toast has to resolve at click time.
type TreeActionRunner = (action: () => Promise<unknown>, messageKey: string) => Promise<void>;

function PauseResumeButton({
  taskId,
  activeHold,
  hasTree,
  busy,
  runAction,
  touchSized,
}: {
  taskId: string;
  activeHold: TreeHold | null;
  hasTree: boolean;
  busy: boolean;
  runAction: TreeActionRunner;
  touchSized: boolean;
}) {
  const { t } = useTranslation();
  // The success-toast keys are hoisted out of JSX: they are catalog keys, not
  // copy, and the literal guard only inspects JSX positions.
  const handleResume = () => runAction(() => resumeTaskTree(taskId), "task:taskTreeResumed");
  const handlePause = () => runAction(() => pauseTaskTree(taskId), "task:taskTreePaused");
  if (activeHold?.mode === "pause") {
    return (
      <Button
        variant="outline"
        size="sm"
        className={`cursor-pointer ${touchSized ? "min-h-11" : ""}`}
        disabled={busy}
        onClick={handleResume}
      >
        <IconPlayerPlay className="h-3.5 w-3.5 mr-1" /> {t("task:resumeTree")}
      </Button>
    );
  }
  if (!hasTree) return null;
  return (
    <Button
      variant="outline"
      size="sm"
      className={`cursor-pointer ${touchSized ? "min-h-11" : ""}`}
      disabled={busy || activeHold?.mode === "cancel"}
      onClick={handlePause}
    >
      <IconPlayerPause className="h-3.5 w-3.5 mr-1" /> {t("task:pauseTree")}
    </Button>
  );
}

function CancelRestoreButton({
  taskId,
  activeHold,
  hasTree,
  busy,
  onCancel,
  runAction,
  touchSized,
}: {
  taskId: string;
  activeHold: TreeHold | null;
  hasTree: boolean;
  busy: boolean;
  onCancel: () => void;
  runAction: TreeActionRunner;
  touchSized: boolean;
}) {
  const { t } = useTranslation();
  const handleRestore = () => runAction(() => restoreTaskTree(taskId), "task:taskTreeRestored");
  if (activeHold?.mode === "cancel") {
    return (
      <Button
        variant="outline"
        size="sm"
        className={`cursor-pointer ${touchSized ? "min-h-11" : ""}`}
        disabled={busy}
        onClick={handleRestore}
      >
        <IconRestore className="h-3.5 w-3.5 mr-1" /> {t("task:restoreTree")}
      </Button>
    );
  }
  if (!hasTree) return null;
  return (
    <Button
      variant="destructive"
      size="sm"
      className={`cursor-pointer ${touchSized ? "min-h-11" : ""}`}
      disabled={busy}
      onClick={onCancel}
    >
      <IconTrash className="h-3.5 w-3.5 mr-1" /> {t("task:cancelTree")}
    </Button>
  );
}

function TreeControls({
  task,
  preview,
  activeHold,
  onChanged,
  touchSized,
}: {
  task: Task;
  preview: TreePreview | null;
  activeHold: TreeHold | null;
  onChanged: () => Promise<void>;
  touchSized: boolean;
}) {
  const { t } = useTranslation();
  const [cancelOpen, setCancelOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const hasTree = (preview?.task_count ?? 1) > 1 || task.children.length > 0;

  const handleConfirmCancel = () => {
    setCancelOpen(false);
    void runAction(() => cancelTaskTree(task.id), "task:taskTreeCancelled");
  };

  const runAction = async (action: () => Promise<unknown>, messageKey: string) => {
    setBusy(true);
    try {
      await action();
      toast.success(t(messageKey));
      await onChanged();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t("task:treeActionFailed"));
    } finally {
      setBusy(false);
    }
  };

  if (!hasTree && !activeHold) return null;

  return (
    <div className="flex flex-wrap gap-2 mt-6">
      <PauseResumeButton
        taskId={task.id}
        activeHold={activeHold}
        hasTree={hasTree}
        busy={busy}
        runAction={runAction}
        touchSized={touchSized}
      />
      <CancelRestoreButton
        taskId={task.id}
        activeHold={activeHold}
        hasTree={hasTree}
        busy={busy}
        onCancel={() => setCancelOpen(true)}
        runAction={runAction}
        touchSized={touchSized}
      />
      {preview && hasTree && (
        <span className="inline-flex items-center text-xs text-muted-foreground">
          {t("task:tasksAffected", { count: preview.task_count })}
        </span>
      )}
      <TreeCancelDialog
        open={cancelOpen}
        onOpenChange={setCancelOpen}
        taskCount={preview?.task_count ?? task.children.length + 1}
        activeRunCount={preview?.active_run_count ?? 0}
        onConfirm={handleConfirmCancel}
      />
    </div>
  );
}

function TaskActionRow({
  task,
  treePreview,
  activeHold,
  onTreeChanged,
  onNewSubIssue,
  touchSized,
}: {
  task: Task;
  treePreview: TreePreview | null;
  activeHold: TreeHold | null;
  onTreeChanged: () => Promise<void>;
  onNewSubIssue: () => void;
  touchSized: boolean;
}) {
  const { t } = useTranslation();
  const attachInputRef = useRef<HTMLInputElement>(null);
  const handleAttachFiles = useCallback(
    async (e: React.ChangeEvent<HTMLInputElement>) => {
      const files = e.target.files;
      if (!files || files.length === 0) return;
      const { createOrUpdateDocument } = await import("@/lib/api/domains/office-extended-api");
      for (const file of Array.from(files)) {
        try {
          const content = await file.text();
          const key = file.name.replace(/[^a-zA-Z0-9._-]/g, "_");
          await createOrUpdateDocument(task.id, key, {
            title: file.name,
            content: content.slice(0, 100_000),
          });
          toast.success(t("task:uploaded", { name: file.name }));
        } catch {
          toast.error(t("task:failedToUpload", { name: file.name }));
        }
      }
      e.target.value = "";
    },
    [task.id, t],
  );

  return (
    <>
      <div className="mt-6 flex flex-wrap gap-2">
        <Button
          variant="outline"
          size="sm"
          className={`cursor-pointer ${touchSized ? "min-h-11" : ""}`}
          onClick={onNewSubIssue}
        >
          <IconPlus className="h-3.5 w-3.5 mr-1" /> {t("task:newSubTask")}
        </Button>
        <Button
          variant="outline"
          size="sm"
          className={`cursor-pointer ${touchSized ? "min-h-11" : ""}`}
          onClick={() => attachInputRef.current?.click()}
        >
          <IconPaperclip className="h-3.5 w-3.5 mr-1" /> {t("task:attachFiles")}
        </Button>
        <input
          ref={attachInputRef}
          type="file"
          multiple
          className="hidden"
          onChange={handleAttachFiles}
        />
      </div>
      <TreeControls
        task={task}
        preview={treePreview}
        activeHold={activeHold}
        onChanged={onTreeChanged}
        touchSized={touchSized}
      />
    </>
  );
}

function useTaskTreePreview(taskId: string) {
  const [treePreview, setTreePreview] = useState<TreePreview | null>(null);
  const [activeHold, setActiveHold] = useState<TreeHold | null>(null);

  const refreshTreePreview = useCallback(async () => {
    try {
      const preview = await previewTaskTree(taskId);
      setTreePreview(preview);
      setActiveHold(preview.active_hold ?? null);
    } catch {
      setTreePreview(null);
      setActiveHold(null);
    }
  }, [taskId]);

  useEffect(() => {
    let cancelled = false;
    previewTaskTree(taskId)
      .then((preview) => {
        if (cancelled) return;
        setTreePreview(preview);
        setActiveHold(preview.active_hold ?? null);
      })
      .catch(() => {
        if (cancelled) return;
        setTreePreview(null);
        setActiveHold(null);
      });
    return () => {
      cancelled = true;
    };
  }, [taskId]);

  return { treePreview, activeHold, refreshTreePreview };
}

export function OfficeSimplePane({
  task,
  comments,
  timeline,
  activity,
  sessions,
  onToggleAdvanced,
  onCommentsChanged,
  surface = "page",
  onClose,
}: OfficeSimplePaneProps) {
  const { t } = useTranslation();
  const [subIssueOpen, setSubIssueOpen] = useState(false);
  const [scrollParent, setScrollParent] = useState<HTMLDivElement | null>(null);
  const { treePreview, activeHold, refreshTreePreview } = useTaskTreePreview(task.id);
  const chatTask = useChatTaskWithLiveStatusSummary(task);
  const { isMobile, isFinePointer, isFullDesktop } = useResponsiveBreakpoint();
  const touchSized = isMobile || !isFinePointer;

  useSimplePaneTopbar(task, onToggleAdvanced, surface === "page");

  return (
    <ActiveSessionRefProvider>
      <div className="flex h-full min-h-0 min-w-0 flex-col" data-testid="office-simple-task-detail">
        <OfficeTaskDetailHeader
          task={task}
          isMobile={!isFullDesktop}
          touchSized={touchSized}
          surface={surface}
          onClose={onClose}
        />
        <div className="flex min-h-0 min-w-0 flex-1">
          <div
            ref={setScrollParent}
            data-selection-dock-host=""
            data-testid="office-task-body-content"
            className="min-h-0 min-w-0 flex-1 overflow-y-auto overscroll-contain p-4 pb-[max(1rem,env(safe-area-inset-bottom))] md:p-6"
          >
            <TaskTitleEditable taskId={task.id} title={task.title} />
            <OfficeTaskDetailMetadata
              task={task}
              activeHold={activeHold}
              isMobile={!isFullDesktop}
              touchSized={touchSized}
              surface={surface}
            />
            {task.executionPolicy && (
              <StageProgressBar
                executionPolicy={task.executionPolicy}
                executionState={task.executionState}
              />
            )}
            <h2 className="mt-6 text-sm font-semibold">{t("task:description2")}</h2>
            <TaskDescriptionEditable
              taskId={task.id}
              description={task.description}
              sessions={sessions}
            />
            <TaskActionRow
              task={task}
              treePreview={treePreview}
              activeHold={activeHold}
              onTreeChanged={refreshTreePreview}
              onNewSubIssue={() => setSubIssueOpen(true)}
              touchSized={touchSized}
            />
            <TaskRelatedSections task={task} activeHold={activeHold} touchSized={touchSized} />
            <ChatActivityTabs
              task={chatTask}
              comments={comments}
              timeline={timeline}
              activity={activity}
              sessions={sessions}
              scrollParent={scrollParent}
              readOnly={commentsReadOnly(task, sessions)}
              onCommentsChanged={onCommentsChanged}
              touchSized={touchSized}
            />
          </div>
          {isFullDesktop && surface !== "peek" && (
            <div className="min-h-0 w-80 shrink-0 overflow-y-auto border-l border-border p-4">
              <TaskProperties task={task} touchSized={touchSized} />
            </div>
          )}
        </div>
        <NewTaskDialog
          open={subIssueOpen}
          onOpenChange={setSubIssueOpen}
          parentTaskId={task.id}
          defaultProjectId={task.projectId}
          defaultAssigneeId={task.assigneeAgentProfileId}
        />
      </div>
    </ActiveSessionRefProvider>
  );
}

/**
 * Office task-handoffs phase 8.2 — task detail context section.
 *
 * Mounts the TaskDetailContextPanel under TaskDocuments, fetching the
 * context envelope on mount and re-fetching whenever the task ID
 * changes. The panel renders nothing when the backend returns null
 * (no HandoffService configured) so the prior layout is preserved.
 */
function TaskContextSection({ taskId, revisionKey }: { taskId: string; revisionKey: string }) {
  const ctx = useTaskContext(taskId, revisionKey);
  if (!ctx) return null;
  return (
    <div className="mt-4">
      <TaskDetailContextPanel context={ctx} />
    </div>
  );
}
