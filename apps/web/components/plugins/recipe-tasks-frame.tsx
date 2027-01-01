"use client";

import { useEffect, useSyncExternalStore, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Alert, AlertDescription } from "@kandev/ui/alert";
import { Button } from "@kandev/ui/button";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "@kandev/ui/empty";
import { Skeleton } from "@kandev/ui/skeleton";
import { useOptionalAppStore } from "@/components/state-provider";
import { listWorkflows } from "@/lib/api/domains/kanban-api";
import type {
  PluginDataActivity,
  PluginDataOpenStep,
  PluginDataOpenTask,
  PluginDataOpenTasks,
  PluginDataOpenTasksResource,
  PluginDataResult,
} from "@kdlbs/plugin-sdk";
import type { TaskRowData, TaskStep } from "./recipe-tasks-layout";
import { RecipeErrorAlert } from "./recipe-error-alert";

export type { TaskRowData, TaskStep } from "./recipe-tasks-layout";

export type TasksView = {
  readonly tasks: readonly TaskRowData[];
  readonly steps: readonly TaskStep[];
  openTask: (id: string) => void;
};

export type TasksFrameProps = {
  resource: PluginDataOpenTasksResource;
  onOpenTask: (id: string) => Promise<PluginDataResult>;
  onStart: () => void;
  hasAddForm?: boolean;
  renderWhenEmpty?: boolean;
  children: (view: TasksView) => ReactNode;
};

const OPEN_TASKS_MAX = 200;

const STATE_LABEL_KEYS: Record<string, string> = {
  CREATED: "tasksFrameStateCreated",
  SCHEDULING: "tasksFrameStateScheduling",
  TODO: "tasksFrameStateTodo",
  IN_PROGRESS: "tasksFrameStateInProgress",
  REVIEW: "tasksFrameStateReview",
  BLOCKED: "tasksFrameStateBlocked",
  WAITING_FOR_INPUT: "tasksFrameStateWaitingForInput",
  COMPLETED: "tasksFrameStateCompleted",
  FAILED: "tasksFrameStateFailed",
  CANCELLED: "tasksFrameStateCancelled",
};

const ACTIVITY_LABEL_KEYS: Record<PluginDataActivity, string> = {
  working: "tasksFrameActivityWorking",
  background: "tasksFrameActivityBackground",
  waiting: "tasksFrameActivityWaiting",
  "": "",
};

type StepGroup = { name: string; order: number; tasks: TaskRowData[]; noStep: boolean };

function seedStepGroups(
  stepSeeds: readonly PluginDataOpenStep[],
  noStepLabel: string,
): Map<string, StepGroup> {
  const groups = new Map<string, StepGroup>();
  for (const seed of stepSeeds) {
    const noStep = seed.name === "";
    const existing = groups.get(seed.name);
    if (existing) {
      existing.order = Math.min(existing.order, seed.order);
      continue;
    }
    groups.set(seed.name, {
      name: noStep ? noStepLabel : seed.name,
      order: seed.order,
      tasks: [],
      noStep,
    });
  }
  return groups;
}

function groupSteps(
  tasks: readonly TaskRowData[],
  stepSeeds: readonly PluginDataOpenStep[] | undefined,
  noStepLabel: string,
): readonly TaskStep[] {
  const groups = seedStepGroups(stepSeeds ?? [], noStepLabel);
  for (const task of tasks) {
    const group = groups.get(task.stepName);
    if (group) {
      group.tasks.push(task);
      group.order = Math.min(group.order, task.stepOrder);
      continue;
    }
    const noStep = task.stepName === "";
    groups.set(task.stepName, {
      name: noStep ? noStepLabel : task.stepName,
      order: task.stepOrder,
      tasks: [task],
      noStep,
    });
  }
  return [...groups.values()]
    .sort((a, b) => {
      if (a.noStep !== b.noStep) return a.noStep ? 1 : -1;
      return a.order - b.order || a.name.localeCompare(b.name);
    })
    .map(({ name, order, tasks: grouped }) => ({ name, order, tasks: grouped }));
}

function TasksLoading() {
  return (
    <div className="flex flex-col gap-2" aria-busy="true">
      <Skeleton className="h-5 w-36" />
      <Skeleton className="h-16 w-full" />
      <Skeleton className="h-16 w-full" />
    </div>
  );
}

function TasksEmpty({ onStart, hasAddForm }: { onStart: () => void; hasAddForm: boolean }) {
  const { t } = useTranslation("plugins");
  return (
    <Empty>
      <EmptyHeader>
        <EmptyTitle>{t("tasksFrameEmptyTitle")}</EmptyTitle>
        <EmptyDescription>
          {hasAddForm ? t("tasksFrameEmptyAddDescription") : t("tasksFrameEmptyDescription")}
        </EmptyDescription>
      </EmptyHeader>
      {hasAddForm ? null : (
        <EmptyContent>
          <Button onClick={onStart}>{t("tasksFrameOpenChat")}</Button>
        </EmptyContent>
      )}
    </Empty>
  );
}

type TasksFrameContentMode = "hidden" | "prompt" | "custom-empty" | "tasks";

function tasksFrameContentMode(
  isReady: boolean,
  hasTasks: boolean,
  renderWhenEmpty: boolean,
): TasksFrameContentMode {
  if (!isReady) return "hidden";
  if (hasTasks) return "tasks";
  return renderWhenEmpty ? "custom-empty" : "prompt";
}

function hasTaskChildren(mode: TasksFrameContentMode): boolean {
  return mode === "tasks" || mode === "custom-empty";
}

function TasksError({
  title,
  description,
  resource,
}: {
  title: string;
  description: string;
  resource: PluginDataOpenTasksResource;
}) {
  const { t } = useTranslation("plugins");
  return (
    <RecipeErrorAlert
      title={title}
      description={description}
      retryLabel={t("tasksFrameRetry")}
      onRetry={() => void resource.refetch()}
    />
  );
}

function rowData(
  item: PluginDataOpenTask,
  t: (key: string) => string,
  workflowNames: ReadonlyMap<string, string>,
): TaskRowData {
  const activityKey = ACTIVITY_LABEL_KEYS[item.activity] ?? "";
  return {
    id: item.id,
    title: item.title,
    stateLabel: t(STATE_LABEL_KEYS[item.state] ?? "tasksFrameStateUnknown"),
    workflowName: workflowNames.get(item.workflowId) ?? "",
    stepName: item.stepName,
    stepOrder: item.stepOrder,
    activityLabel: activityKey ? t(activityKey) : "",
    updatedAt: item.version,
  };
}

function buildTasksView(
  value: PluginDataOpenTasks | null,
  t: (key: string) => string,
  workflowNames: ReadonlyMap<string, string>,
): { tasks: readonly TaskRowData[]; steps: readonly TaskStep[] } {
  const tasks: readonly TaskRowData[] = value
    ? value.items.map((item) => rowData(item, t, workflowNames))
    : [];
  const stepSeeds: readonly PluginDataOpenStep[] = value?.steps ?? [];
  return { tasks, steps: groupSteps(tasks, stepSeeds, t("tasksFrameNoStep")) };
}

function errorCopy(
  code: "denied" | "offline" | "unavailable" | "invalidCursor",
  t: (key: string) => string,
): { title: string; description: string } {
  if (code === "offline") {
    return {
      title: t("tasksFrameOfflineTitle"),
      description: t("tasksFrameOfflineDescription"),
    };
  }
  if (code === "denied") {
    return {
      title: t("tasksFrameDeniedTitle"),
      description: t("tasksFrameDeniedDescription"),
    };
  }
  return { title: t("tasksFrameErrorTitle"), description: t("tasksFrameErrorDescription") };
}

function TasksFooter({
  value,
  shown,
  resource,
}: {
  value: PluginDataOpenTasks;
  shown: number;
  resource: PluginDataOpenTasksResource;
}) {
  const { t } = useTranslation("plugins");
  if (value.total <= shown) return null;
  return (
    <div className="flex min-w-0 flex-col items-start gap-1">
      {shown < OPEN_TASKS_MAX ? (
        <Button variant="outline" size="sm" onClick={() => void resource.loadMore()}>
          {t("tasksFrameLoadMore")}
        </Button>
      ) : (
        <p className="text-xs text-muted-foreground">{t("tasksFrameFirstLimit")}</p>
      )}
      <p className="text-xs text-muted-foreground">
        {t("tasksFrameShowing", { shown, total: value.total })}
      </p>
    </div>
  );
}

function useWorkflowNames(workspaceId: string | null): ReadonlyMap<string, string> {
  const [state, setState] = useState<{
    workspaceId: string | null;
    names: ReadonlyMap<string, string>;
  }>({ workspaceId: null, names: new Map() });
  const names = state.workspaceId === workspaceId ? state.names : new Map<string, string>();

  useEffect(() => {
    let active = true;
    if (!workspaceId) {
      setState({ workspaceId: null, names: new Map() });
      return () => {
        active = false;
      };
    }
    setState({ workspaceId, names: new Map() });
    void listWorkflows(workspaceId)
      .then(({ workflows }) => {
        if (!active) return;
        setState({
          workspaceId,
          names: new Map(workflows.map((workflow) => [workflow.id, workflow.name])),
        });
      })
      .catch(() => {
        if (!active) return;
        setState({ workspaceId, names: new Map() });
      });
    return () => {
      active = false;
    };
  }, [workspaceId]);

  return names;
}

export function TasksFrame({
  resource,
  onOpenTask,
  onStart,
  hasAddForm = false,
  renderWhenEmpty = false,
  children,
}: TasksFrameProps) {
  const { t } = useTranslation("plugins");
  const activeWorkspaceId = useOptionalAppStore((state) => state.workspaces.activeId ?? null, null);
  const [openFailed, setOpenFailed] = useState(false);
  const workflowNames = useWorkflowNames(activeWorkspaceId);
  const snapshot = useSyncExternalStore(
    resource.subscribe,
    resource.getSnapshot,
    resource.getSnapshot,
  );
  const value = snapshot.kind === "ready" ? snapshot.value : null;
  const { tasks, steps } = buildTasksView(value, t, workflowNames);
  const openTask = (id: string) => {
    let pending: Promise<PluginDataResult>;
    try {
      pending = onOpenTask(id);
    } catch {
      setOpenFailed(true);
      return;
    }
    void pending
      .then((result) => {
        if (result !== "ok") setOpenFailed(true);
      })
      .catch(() => setOpenFailed(true));
  };
  const isReady = snapshot.kind === "ready";
  const contentMode = tasksFrameContentMode(isReady, tasks.length > 0, renderWhenEmpty);
  let errorTitle = "";
  let errorDescription = "";
  if (snapshot.kind === "error") {
    const copy = errorCopy(snapshot.code, t);
    errorTitle = copy.title;
    errorDescription = copy.description;
  }
  return (
    <section
      className="@container/tasks flex min-w-0 flex-col gap-3"
      aria-label={t("tasksFrameLabel")}
    >
      <span className="sr-only" role="status" aria-live="polite" aria-atomic="true">
        {value ? t("tasksFrameCount", { count: value.total }) : ""}
      </span>
      {openFailed ? (
        <Alert>
          <AlertDescription className="flex items-center justify-between gap-2">
            <span>{t("tasksFrameOpenFailed")}</span>
            <Button variant="ghost" size="sm" onClick={() => setOpenFailed(false)}>
              {t("tasksFrameDismiss")}
            </Button>
          </AlertDescription>
        </Alert>
      ) : null}
      {snapshot.kind === "loading" ? <TasksLoading /> : null}
      {snapshot.kind === "error" ? (
        <TasksError title={errorTitle} description={errorDescription} resource={resource} />
      ) : null}
      {contentMode === "prompt" ? <TasksEmpty onStart={onStart} hasAddForm={hasAddForm} /> : null}
      {hasTaskChildren(contentMode) ? (
        <div
          data-testid="tasks-frame-scroll"
          tabIndex={0}
          className="-mx-2 flex max-h-[min(32rem,70dvh)] min-w-0 flex-col gap-3 overflow-x-hidden overflow-y-auto rounded-md px-2 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
        >
          {children({ tasks, steps, openTask })}
        </div>
      ) : null}
      {contentMode === "tasks" && value ? (
        <TasksFooter value={value} shown={tasks.length} resource={resource} />
      ) : null}
    </section>
  );
}
