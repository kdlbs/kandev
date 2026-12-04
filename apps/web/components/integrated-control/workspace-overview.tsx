import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import Link from "@/components/routing/app-link";
import { AppNavSheet } from "@/components/navigation/app-nav-sheet";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import {
  useWorkspaceOverview,
  type OverviewTaskRead,
  type WorkspaceOverviewState,
} from "@/hooks/domains/coordinator/use-workspace-overview";
import type { OverviewCountRow } from "@/lib/api/domains/workspace-overview-api";
import { formatNumber } from "@/lib/i18n/formats";
import { linkToTask, linkToTasks } from "@/lib/links";
import { NEEDS_YOU_INBOX_HREF } from "@/lib/navigation/needs-you-inbox-destination";

import { WorkspaceRecentActivity } from "./workspace-recent-activity";

const linkClass =
  "inline-flex cursor-pointer items-center underline decoration-muted-foreground/60 underline-offset-4 hover:decoration-current max-md:min-h-11";

export function WorkspaceOverview() {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const [revision, setRevision] = useState(0);
  const officeEnabled = useFeature("office");
  const [selectedWorkspace, selectWorkspace] = useState("");
  const refresh = () => setRevision((value) => value + 1);
  const overview = useWorkspaceOverview(revision);
  return (
    <main className="min-h-0 flex-1 overflow-y-auto" data-testid="workspace-overview">
      <header className="flex min-h-10 items-center gap-2 border-b px-4 py-2">
        {isMobile && <AppNavSheet />}
        <h1 className="min-w-0 flex-1 truncate text-sm font-semibold">
          {t("sidebar:workspaceOverview.title")}
        </h1>
        <Button
          variant="ghost"
          size="sm"
          className="max-md:min-h-11"
          disabled={overview.status === "loading"}
          onClick={refresh}
        >
          {t("sidebar:integratedControl.refresh")}
        </Button>
      </header>
      <div className="mx-auto max-w-3xl space-y-4 p-4">
        <OverviewBody overview={overview} refresh={refresh} />
        {officeEnabled && overview.status === "ready" && overview.rows.length >= 2 && (
          <WorkspaceRecentActivity
            workspaces={[...overview.rows]
              .sort((a, b) => attentionCount(b) - attentionCount(a))
              .map((row) => ({ id: row.workspace_id, name: row.name }))}
            selected={selectedWorkspace}
            onSelect={selectWorkspace}
            revision={revision}
          />
        )}
      </div>
    </main>
  );
}

function OverviewBody({
  overview,
  refresh,
}: {
  overview: WorkspaceOverviewState;
  refresh: () => void;
}) {
  const { t } = useTranslation();
  if (overview.status === "loading")
    return (
      <p role="status" className="text-sm">
        {t("common:loading")}
      </p>
    );
  if (overview.status === "unavailable")
    return <OverviewTotal total={null} partial refresh={refresh} />;
  if (overview.rows.length < 2)
    return (
      <p role="status" className="text-sm text-muted-foreground">
        {t("sidebar:workspaceOverview.minimum")}
      </p>
    );
  const ready = overview.rows.filter((row) => row.status === "ready");
  const total = ready.length ? ready.reduce((sum, row) => sum + row.waiting_input_tasks, 0) : null;
  const partial =
    overview.countsPartial ||
    Object.values(overview.tasks).some((read) => read.status === "unavailable");
  return (
    <>
      <OverviewTotal total={total} partial={partial} refresh={refresh} />
      <ul className="divide-y rounded-md border">
        {[...overview.rows]
          .sort((a, b) => attentionCount(b) - attentionCount(a))
          .map((row) => (
            <WorkspaceRow
              key={row.workspace_id}
              row={row}
              tasks={overview.tasks[row.workspace_id]}
            />
          ))}
      </ul>
    </>
  );
}

function attentionCount(row: OverviewCountRow) {
  return row.status === "ready" ? row.waiting_input_tasks : -1;
}

function OverviewTotal({
  total,
  partial,
  refresh,
}: {
  total: number | null;
  partial: boolean;
  refresh: () => void;
}) {
  const { t } = useTranslation();
  // The inbox route only exists when the Needs-you Inbox flag is on.
  const inboxEnabled = useFeature("needsYouInbox");
  const label = t("sidebar:workspaceOverview.waitingInput");
  return (
    <div
      className="flex flex-wrap items-center gap-2 text-sm"
      role="status"
      data-testid="workspace-overview-total"
    >
      {inboxEnabled ? (
        <Link className={linkClass} href={NEEDS_YOU_INBOX_HREF}>
          {label}
        </Link>
      ) : (
        <span>{label}</span>
      )}
      <span className="font-medium tabular-nums">
        {total === null ? t("common:unknown") : formatNumber(total)}
      </span>
      {partial && (
        <span
          className="rounded border px-2 py-0.5 text-xs"
          data-testid="workspace-overview-partial"
        >
          {t("sidebar:workspaceOverview.partial")}
          <Button variant="link" size="sm" className="max-md:min-h-11" onClick={refresh}>
            {t("sidebar:retry")}
          </Button>
        </span>
      )}
    </div>
  );
}

function WorkspaceRow({ row, tasks }: { row: OverviewCountRow; tasks?: OverviewTaskRead }) {
  const { t } = useTranslation();
  return (
    <li className="px-3 py-2" data-testid={`workspace-overview-row-${row.workspace_id}`}>
      <div className="flex items-baseline justify-between gap-3">
        <Link
          className={`${linkClass} min-w-0 break-words font-medium`}
          href={linkToTasks(row.workspace_id)}
        >
          {row.name}
        </Link>
        <span className="min-w-0 max-w-[48%] shrink-0 text-right text-sm tabular-nums text-muted-foreground">
          {row.status === "ready" ? (
            <span className="flex min-w-0 flex-col items-end">
              <span>{formatNumber(row.waiting_input_tasks)}</span>
              <span className="max-w-full whitespace-normal text-right text-xs">
                {t("sidebar:workspaceOverview.waitingInput")}
              </span>
            </span>
          ) : (
            t("common:unknown")
          )}
        </span>
      </div>
      {row.status === "ready" && row.wip_waiting_tasks > 0 && (
        <p className="text-xs text-muted-foreground">
          {t("sidebar:workspaceOverview.wipQueue", { count: row.wip_waiting_tasks })}
        </p>
      )}
      {tasks?.status === "unavailable" && (
        <p className="text-xs text-muted-foreground">
          {t("sidebar:workspaceOverview.tasksUnavailable")}
        </p>
      )}
      {tasks?.status === "loading" && (
        <p role="status" className="mt-1 text-xs text-muted-foreground">
          {t("common:loading")}
        </p>
      )}
      {tasks?.status === "ready" && tasks.data.tasks.length > 0 && (
        <ul className="mt-1 space-y-1">
          {tasks.data.tasks.map((task) => (
            <li
              key={task.task_id}
              className="flex flex-wrap items-baseline justify-between gap-x-3 text-sm max-md:flex-col"
            >
              <Link className={`${linkClass} min-w-0 break-words`} href={linkToTask(task.task_id)}>
                {task.title || t("common:unknown")}
              </Link>
              <span className="text-xs text-muted-foreground">
                {t(`sidebar:workspaceOverview.reason.${task.wait_reason}`)}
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
    </li>
  );
}
