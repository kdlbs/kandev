import { WorkspaceRecentActivity } from "./workspace-recent-activity";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import Link from "@/components/routing/app-link";
import { AppNavSheet } from "@/components/navigation/app-nav-sheet";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import {
  useOverviewWorkspaces,
  useNativeDashboards,
  useNativeWaitingTasks,
} from "@/hooks/domains/coordinator/use-control-native";
import { formatNumber } from "@/lib/i18n/formats";
import { linkToTask, linkToTasks } from "@/lib/links";

export function WorkspaceOverview() {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const [revision, setRevision] = useState({ sequence: 0 });
  const access = useOverviewWorkspaces(revision);
  const workspaces = access.status === "ready" ? (access.data ?? []) : [];
  const ids = workspaces.length >= 2 ? workspaces.map((workspace) => workspace.id) : [];
  const dashboards = useNativeDashboards(ids, ids.length ? revision : undefined);
  const waiting = useNativeWaitingTasks(ids, ids.length ? revision : undefined);
  return (
    <main className="min-h-0 flex-1 overflow-y-auto">
      <header className="flex min-h-12 items-center gap-3 border-b px-4">
        {isMobile && <AppNavSheet />}
        <h1 className="flex-1 text-base font-semibold">{t("sidebar:workspaceOverview.title")}</h1>
        <Button
          variant="ghost"
          className="max-md:min-h-11"
          onClick={() => setRevision((current) => ({ sequence: current.sequence + 1 }))}
        >
          {t("sidebar:integratedControl.refresh")}
        </Button>
      </header>
      <div className="mx-auto max-w-3xl space-y-4 p-4">
        {access.status === "loading" && <p role="status">{t("common:loading")}</p>}
        {access.status !== "loading" && access.status !== "ready" && (
          <p role="status">{t("sidebar:workspaceOverview.partial")}</p>
        )}
        {access.status === "ready" && ids.length === 0 && (
          <p role="status">{t("sidebar:workspaceOverview.minimum")}</p>
        )}
        {ids.length > 0 && (
          <>
            <OverviewTotal dashboards={dashboards} waiting={waiting} />
            <ul className="divide-y rounded-md border">
              {workspaces.map((workspace) => {
                const dashboard = dashboards.data?.find((row) => row.id === workspace.id);
                const tasks = waiting.data?.find((row) => row.id === workspace.id);
                return (
                  <li key={workspace.id} className="px-3 py-2">
                    <div className="flex items-baseline justify-between gap-3">
                      <Link
                        className="inline-flex items-center font-medium underline-offset-4 hover:underline max-md:min-h-11"
                        href={linkToTasks(workspace.id)}
                      >
                        {workspace.name}
                      </Link>
                      <span className="text-sm tabular-nums text-muted-foreground">
                        {dashboard?.status === "ready" && dashboard.data
                          ? formatNumber(dashboard.data.waiting_input_tasks)
                          : t("common:unknown")}
                      </span>
                    </div>
                    {tasks?.status === "ready" && tasks.data && (
                      <ul className="mt-1 space-y-1">
                        {tasks.data.tasks.map((task) => (
                          <li
                            key={task.task_id}
                            className="flex flex-wrap items-baseline justify-between gap-x-3 text-sm"
                          >
                            <Link
                              className="inline-flex min-w-0 items-center break-words underline-offset-4 hover:underline max-md:min-h-11"
                              href={linkToTask(task.task_id)}
                            >
                              {task.title || t("common:unknown")}
                            </Link>
                            <span className="text-xs text-muted-foreground">
                              {t(`sidebar:workspaceOverview.reason.${task.wait_reason}`)}
                            </span>
                          </li>
                        ))}
                      </ul>
                    )}
                  </li>
                );
              })}
            </ul>
            <WorkspaceRecentActivity workspaces={workspaces} revision={revision.sequence} />
          </>
        )}
      </div>
    </main>
  );
}

function OverviewTotal({
  dashboards,
  waiting,
}: {
  dashboards: ReturnType<typeof useNativeDashboards>;
  waiting: ReturnType<typeof useNativeWaitingTasks>;
}) {
  const { t } = useTranslation();
  const incomplete = [dashboards, waiting].some(
    (read) => read.status === "ready" && read.data?.some((row) => row.status !== "ready"),
  );
  const total = (dashboards.data ?? []).reduce((sum, row) => {
    return sum + (row.status === "ready" && row.data ? row.data.waiting_input_tasks : 0);
  }, 0);

  return (
    <div className="flex flex-wrap items-center gap-2 text-sm" role="status">
      <span>{t("sidebar:controlSummary.compare.waitingInput")}</span>
      <span className="font-medium tabular-nums">
        {dashboards.status === "ready" && dashboards.data?.some((row) => row.status === "ready")
          ? formatNumber(total)
          : t("common:unknown")}
      </span>
      {incomplete && (
        <span className="rounded border px-2 py-0.5">{t("sidebar:workspaceOverview.partial")}</span>
      )}
    </div>
  );
}
