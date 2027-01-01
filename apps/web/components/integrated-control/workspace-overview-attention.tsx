import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown } from "@tabler/icons-react";
import Link from "@/components/routing/app-link";
import type {
  OverviewTaskRead,
  WorkspaceOverviewState,
} from "@/hooks/domains/coordinator/use-workspace-overview";
import type { OverviewCountRow } from "@/lib/api/domains/workspace-overview-api";
import { formatNumber } from "@/lib/i18n/formats";
import { linkToTask, linkToTasks } from "@/lib/links";
import { cn } from "@/lib/utils";

const linkClass =
  "inline-flex cursor-pointer items-center underline decoration-muted-foreground/60 underline-offset-4 hover:decoration-current max-md:min-h-11 [@media(pointer:coarse)]:min-h-11";

type ReadyOverview = Extract<WorkspaceOverviewState, { status: "ready" }>;

function attentionSortValue(row: OverviewCountRow, tasks: OverviewTaskRead | undefined) {
  if (tasks?.status === "ready") return tasks.data.total > 0 ? tasks.data.total + 1 : 0;
  if (row.status === "ready") return row.waiting_input_tasks > 0 ? row.waiting_input_tasks + 1 : 0;
  return 1;
}

function sortedRows(overview: ReadyOverview) {
  return [...overview.rows].sort(
    (left, right) =>
      attentionSortValue(right, overview.tasks[right.workspace_id]) -
        attentionSortValue(left, overview.tasks[left.workspace_id]) ||
      left.name.localeCompare(right.name) ||
      left.workspace_id.localeCompare(right.workspace_id),
  );
}

function isAttentionComplete(overview: ReadyOverview) {
  return (
    !overview.countsPartial &&
    overview.rows.every(
      (row) => row.status === "ready" && overview.tasks[row.workspace_id]?.status === "ready",
    )
  );
}

export function WorkspaceOverviewAttention({ overview }: { overview: ReadyOverview }) {
  const { t } = useTranslation();
  const rows = sortedRows(overview);
  const quiet =
    isAttentionComplete(overview) &&
    overview.rows.every((row) => {
      const read = overview.tasks[row.workspace_id];
      return read?.status === "ready" && read.data.total === 0;
    });
  return (
    <section
      aria-labelledby="workspace-overview-attention-heading"
      data-testid="workspace-overview-attention"
      className="space-y-2"
    >
      <h2 id="workspace-overview-attention-heading" className="text-sm font-semibold">
        {t("sidebar:workspaceOverview.attention.title")}
      </h2>
      {quiet && (
        <p
          role="status"
          data-testid="workspace-overview-quiet"
          className="text-sm text-muted-foreground"
        >
          {t("sidebar:workspaceOverview.attention.quiet", { count: overview.rows.length })}
        </p>
      )}
      <ul className="divide-y rounded-md border">
        {rows.map((row) => (
          <AttentionBoardRow
            key={row.workspace_id}
            row={row}
            tasks={overview.tasks[row.workspace_id]}
          />
        ))}
      </ul>
    </section>
  );
}

function AttentionBoardRow({
  row,
  tasks,
}: {
  row: OverviewCountRow;
  tasks: OverviewTaskRead | undefined;
}) {
  const { t } = useTranslation();
  const taskTotal = tasks?.status === "ready" ? tasks.data.total : null;
  const [open, setOpen] = useState(taskTotal !== 0);
  useEffect(() => {
    if (taskTotal !== null) setOpen(taskTotal > 0);
  }, [taskTotal]);
  return (
    <li data-testid={`workspace-overview-row-${row.workspace_id}`}>
      <details
        open={open}
        onToggle={(event) => setOpen(event.currentTarget.open)}
        className="group"
      >
        <summary
          data-testid={`workspace-overview-board-toggle-${row.workspace_id}`}
          className="flex min-h-10 cursor-pointer list-none items-center gap-2 px-3 py-2 text-sm max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        >
          <span className="min-w-0 flex-1 truncate font-medium">{row.name}</span>
          <span className="shrink-0 tabular-nums text-muted-foreground">
            {row.status === "ready" ? formatNumber(row.waiting_input_tasks) : t("common:unknown")}
          </span>
          <span className="shrink-0 text-right text-xs text-muted-foreground">
            {t("sidebar:workspaceOverview.waitingInput")}
          </span>
          <IconChevronDown
            aria-hidden
            className={cn("size-4 shrink-0 transition-transform", open && "rotate-180")}
          />
        </summary>
        <div className="space-y-1 border-t px-3 py-2">
          <AttentionBoardBody row={row} tasks={tasks} />
        </div>
      </details>
    </li>
  );
}

function AttentionBoardBody({
  row,
  tasks,
}: {
  row: OverviewCountRow;
  tasks: OverviewTaskRead | undefined;
}) {
  const { t } = useTranslation();
  if (row.status !== "ready") {
    return (
      <p className="text-xs text-muted-foreground">
        {t("sidebar:workspaceOverview.tasksUnavailable")}
      </p>
    );
  }
  if (!tasks || tasks.status === "loading") {
    return (
      <p role="status" className="text-xs text-muted-foreground">
        {t("common:loading")}
      </p>
    );
  }
  if (tasks.status === "unavailable") {
    return (
      <p className="text-xs text-muted-foreground">
        {t("sidebar:workspaceOverview.tasksUnavailable")}
      </p>
    );
  }
  return (
    <>
      {row.wip_waiting_tasks > 0 && (
        <p className="text-xs text-muted-foreground">
          {t("sidebar:workspaceOverview.wipQueue", { count: row.wip_waiting_tasks })}
        </p>
      )}
      {tasks.data.tasks.length === 0 ? (
        <p className="text-xs text-muted-foreground">{t("sidebar:workspaceOverview.boardQuiet")}</p>
      ) : (
        <ul className="space-y-1">
          {tasks.data.tasks.map((task) => (
            <li
              key={task.task_id}
              data-testid={`workspace-overview-task-${task.task_id}`}
              className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5 text-sm max-md:flex-col"
            >
              <Link className={`${linkClass} min-w-0 break-words`} href={linkToTask(task.task_id)}>
                {task.title || t("common:unknown")}
              </Link>
              <span className="flex min-w-0 max-w-full flex-wrap items-baseline gap-x-2 text-xs text-muted-foreground">
                <span className="min-w-0 wrap-anywhere">{row.name}</span>
                <span>{t(`sidebar:workspaceOverview.reason.${task.wait_reason}`)}</span>
              </span>
            </li>
          ))}
          {tasks.data.total > tasks.data.tasks.length && (
            <li className="text-xs">
              <Link className={linkClass} href={linkToTasks(row.workspace_id)}>
                {t("sidebar:workspaceOverview.more", {
                  count: tasks.data.total - tasks.data.tasks.length,
                })}
              </Link>
            </li>
          )}
        </ul>
      )}
      <Link className={`${linkClass} text-xs`} href={linkToTasks(row.workspace_id)}>
        {t("sidebar:workspaceOverview.openBoard")}
      </Link>
    </>
  );
}
