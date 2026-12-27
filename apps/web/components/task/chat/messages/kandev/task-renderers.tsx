"use client";

import { IconArrowsExchange, IconMessage2, IconPencil, IconPlus } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { IdChip, KandevBody, KandevRow, KeyValueRow, SummaryDot, TaskStateBadge } from "./shared";
import { pickArray, pickString } from "./parse";
import type { KandevRenderer } from "./types";
import { useTranslation } from "react-i18next";
import { formatEnvironmentLabel } from "@/lib/environment-label";

type Repository = {
  repository_id?: string;
  local_path?: string;
  github_url?: string;
  base_branch?: string;
  checkout_branch?: string;
};

function RepoChips({ repos }: { repos: Repository[] }) {
  if (repos.length === 0) return null;
  return (
    <div className="flex flex-wrap gap-1">
      {repos.map((r, i) => {
        // Include both branch fields in the React key so multi-branch tasks
        // (same repository_id, different branch pairs) render distinct chips
        // instead of collapsing. The backend identity for task_repositories
        // includes (base_branch, checkout_branch) — mirror that here.
        const key = `${r.repository_id ?? r.local_path ?? i}::${r.base_branch ?? ""}::${r.checkout_branch ?? ""}`;
        const branchLabel = r.checkout_branch || r.base_branch;
        return (
          <Badge key={key} variant="outline" className="text-[10px]">
            {r.local_path ?? r.github_url ?? r.repository_id}
            {branchLabel ? ` @ ${branchLabel}` : ""}
          </Badge>
        );
      })}
    </div>
  );
}

// TaskDTOBody renders the common task fields that come back from create /
// update / move endpoints. Keeps the per-tool renderers focused on header /
// summary differences only.
function TaskDTOBody({ task }: { task: Record<string, unknown> | undefined }) {
  if (!task) return null;
  const title = pickString(task, "title");
  const description = pickString(task, "description");
  const state = pickString(task, "state");
  const id = pickString(task, "id");
  const workflowId = pickString(task, "workflow_id");
  const stepId = pickString(task, "workflow_step_id");
  const repos = pickArray<Repository>(task, "repositories") ?? [];
  return (
    <>
      <div className="flex items-center gap-2 flex-wrap">
        <TaskStateBadge state={state} />
        {title && <span className="text-sm font-medium">{title}</span>}
        <IdChip id={id} />
      </div>
      {description && (
        <div className="text-xs text-muted-foreground whitespace-pre-wrap line-clamp-4">
          {description}
        </div>
      )}
      <div className="flex flex-wrap gap-3 text-[11px] text-muted-foreground/70">
        {workflowId && <IdChip id={workflowId} />}
        {stepId && <IdChip id={stepId} />}
      </div>
      <RepoChips repos={repos} />
    </>
  );
}

// ---------- create_task ----------

function launchRunLabel(
  environment: string,
  deferred: boolean,
  t: ReturnType<typeof useTranslation>["t"],
) {
  if (deferred) return t("task:kandevWillRunOn", { environment });
  return t("task:kandevRunsOn", { environment });
}

function CreateTaskLaunchSummary({ launch }: { launch: Record<string, unknown> | undefined }) {
  const { t } = useTranslation();
  const agentName = pickString(launch, "agent_profile_name");
  const environment = formatEnvironmentLabel(
    pickString(launch, "executor_name"),
    pickString(launch, "executor_profile_name"),
  );
  const inherited = launch?.inherited === true;
  const deferred = launch?.deferred === true;
  if (!agentName && !environment && !inherited) return null;
  return (
    <>
      <SummaryDot />
      <span className="max-w-[60ch] whitespace-normal break-words">
        {agentName}
        {agentName && environment ? " · " : ""}
        {environment ? launchRunLabel(environment, deferred, t) : ""}
        {inherited ? ` (${t("task:kandevInheritedFromCreatingSession")})` : ""}
      </span>
    </>
  );
}

function CreateTaskSummary({
  title,
  createdId,
  launch,
}: {
  title: string | undefined;
  createdId: string | undefined;
  launch: Record<string, unknown> | undefined;
}) {
  if (!title && !createdId && !hasLaunchSummary(launch)) return null;
  return (
    <span className="inline-flex flex-wrap items-center gap-1.5">
      {title && <span className="truncate max-w-[40ch]">“{title}”</span>}
      {createdId && (
        <>
          <SummaryDot />
          <IdChip id={createdId} />
        </>
      )}
      <CreateTaskLaunchSummary launch={launch} />
    </span>
  );
}

function hasLaunchSummary(launch: Record<string, unknown> | undefined) {
  return Boolean(
    pickString(launch, "agent_profile_name") ||
    formatEnvironmentLabel(
      pickString(launch, "executor_name"),
      pickString(launch, "executor_profile_name"),
    ) ||
    launch?.inherited === true,
  );
}

function CreateTaskDetails({
  task,
  launch,
}: {
  task: Record<string, unknown> | undefined;
  launch: Record<string, unknown> | undefined;
}) {
  const { t } = useTranslation();
  const agentName = pickString(launch, "agent_profile_name");
  const environment = formatEnvironmentLabel(
    pickString(launch, "executor_name"),
    pickString(launch, "executor_profile_name"),
  );
  const deferred = launch?.deferred === true;
  const inherited = launch?.inherited === true;
  return (
    <KandevBody>
      <TaskDTOBody task={task} />
      {agentName && <KeyValueRow label={t("task:agentProfile")}>{agentName}</KeyValueRow>}
      {environment && (
        <KeyValueRow label={t("task:kandevEnvironmentLabel")}>
          {deferred ? t("task:kandevWillRunOn", { environment }) : environment}
        </KeyValueRow>
      )}
      {inherited && (
        <span className="text-xs text-muted-foreground">
          {t("task:kandevInheritedFromCreatingSession")}
        </span>
      )}
    </KandevBody>
  );
}

export const CreateTaskRenderer: KandevRenderer = ({ args, result, status }) => {
  const { t } = useTranslation();
  const title = pickString(args, "title");
  const task =
    result && typeof result === "object" ? (result as Record<string, unknown>) : undefined;
  const createdId = pickString(task, "id");
  const launch =
    task && task.launch && typeof task.launch === "object"
      ? (task.launch as Record<string, unknown>)
      : undefined;
  return (
    <KandevRow
      Icon={IconPlus}
      title={t("task:kandevCreateTask")}
      summary={<CreateTaskSummary title={title} createdId={createdId} launch={launch} />}
      summaryClassName="whitespace-normal"
      status={status}
      hasExpandableContent={!!task || Boolean(launch)}
    >
      <CreateTaskDetails task={task} launch={launch} />
    </KandevRow>
  );
};

// ---------- update_task ----------

export const UpdateTaskRenderer: KandevRenderer = ({ args, result, status }) => {
  const { t } = useTranslation();
  const taskId = pickString(args, "task_id");
  const newTitle = pickString(args, "title");
  const newState = pickString(args, "state");
  const newDescription = pickString(args, "description");
  const task =
    result && typeof result === "object" ? (result as Record<string, unknown>) : undefined;

  // Build a compact list of which fields were touched on this call. Showing
  // just the field names (or values for state) keeps the header informative
  // even when the title is long.
  const changes: string[] = [];
  if (newTitle !== undefined) changes.push("title");
  if (newDescription !== undefined) changes.push("description");
  if (newState !== undefined) changes.push(`state=${newState}`);

  return (
    <KandevRow
      Icon={IconPencil}
      title={t("task:kandevUpdateTask")}
      summary={
        <span className="inline-flex items-center gap-1.5">
          <IdChip id={taskId} />
          {changes.length > 0 && (
            <>
              <SummaryDot />
              <span>{changes.join(", ")}</span>
            </>
          )}
        </span>
      }
      status={status}
      hasExpandableContent={!!task || changes.length > 0}
    >
      <KandevBody>
        {newTitle !== undefined && <KeyValueRow label={t("task:title")}>{newTitle}</KeyValueRow>}
        {newState !== undefined && (
          <KeyValueRow label={t("task:state")}>
            <TaskStateBadge state={newState} />
          </KeyValueRow>
        )}
        {newDescription !== undefined && (
          <KeyValueRow label={t("task:description")}>
            <span className="whitespace-pre-wrap">{newDescription}</span>
          </KeyValueRow>
        )}
        {task && <TaskDTOBody task={task} />}
      </KandevBody>
    </KandevRow>
  );
};

// ---------- move_task ----------

export const MoveTaskRenderer: KandevRenderer = ({ args, result, status }) => {
  const { t } = useTranslation();
  const taskId = pickString(args, "task_id");
  const stepId = pickString(args, "workflow_step_id");
  const workflowId = pickString(args, "workflow_id");
  const prompt = pickString(args, "prompt");
  const task =
    result && typeof result === "object" ? (result as Record<string, unknown>) : undefined;
  return (
    <KandevRow
      Icon={IconArrowsExchange}
      title={t("task:kandevMoveTask")}
      summary={
        <span className="inline-flex items-center gap-1.5">
          <IdChip id={taskId} />
          {taskId && stepId && <SummaryDot />}
          <IdChip id={stepId} />
        </span>
      }
      status={status}
      hasExpandableContent={!!task || !!prompt || !!workflowId || !!stepId}
    >
      <KandevBody>
        {workflowId && (
          <KeyValueRow label={t("task:workflow")} mono>
            {workflowId}
          </KeyValueRow>
        )}
        {stepId && (
          <KeyValueRow label={t("task:stepFieldLabel")} mono>
            {stepId}
          </KeyValueRow>
        )}
        {prompt && (
          <KeyValueRow label={t("task:promptFieldLabel")}>
            <span className="whitespace-pre-wrap">{prompt}</span>
          </KeyValueRow>
        )}
        {task && <TaskDTOBody task={task} />}
      </KandevBody>
    </KandevRow>
  );
};

// ---------- message_task ----------

export const MessageTaskRenderer: KandevRenderer = ({ args, result, status }) => {
  const { t } = useTranslation();
  const taskId = pickString(args, "task_id");
  const prompt = pickString(args, "prompt");
  // Truncate the prompt to a single short fragment for the header so a
  // multi-line message still renders in a single chat row.
  const promptShort = prompt ? prompt.replace(/\s+/g, " ").trim() : undefined;
  // message_task can return either {success: true} or a TaskSessionDTO. Treat
  // anything object-shaped with an `id` as the session DTO.
  const sessionId = pickString(result, "id");
  const session = sessionId ? (result as Record<string, unknown>) : undefined;
  return (
    <KandevRow
      Icon={IconMessage2}
      title={t("task:kandevMessageTask")}
      summary={
        <span className="inline-flex items-center gap-1.5 min-w-0">
          <IdChip id={taskId} />
          {promptShort && (
            <>
              <SummaryDot />
              <span className="truncate max-w-[40ch]">“{promptShort}”</span>
            </>
          )}
        </span>
      }
      status={status}
      hasExpandableContent={!!prompt}
    >
      <KandevBody>
        {prompt && (
          <KeyValueRow label={t("task:promptFieldLabel")}>
            <span className="whitespace-pre-wrap">{prompt}</span>
          </KeyValueRow>
        )}
        {session && (
          <KeyValueRow label={t("task:session")}>
            <IdChip id={sessionId} />
          </KeyValueRow>
        )}
      </KandevBody>
    </KandevRow>
  );
};
