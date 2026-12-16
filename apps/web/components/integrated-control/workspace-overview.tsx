import { useCallback, useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import Link from "@/components/routing/app-link";
import { AppNavSheet } from "@/components/navigation/app-nav-sheet";
import { useAppStore } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import {
  useWorkspaceOverview,
  type WorkspaceOverviewState,
} from "@/hooks/domains/coordinator/use-workspace-overview";
import { summarizeRunningTasks, type OverviewBoard } from "@/lib/workspace-overview-summary";
import { formatNumber } from "@/lib/i18n/formats";
import { NEEDS_YOU_INBOX_HREF } from "@/lib/navigation/needs-you-inbox-destination";

import { WorkspaceOverviewAttention } from "./workspace-overview-attention";
import { WorkspaceOverviewRunning } from "./workspace-overview-running";
import { WorkspaceRecentActivity } from "./workspace-recent-activity";

const linkClass =
  "inline-flex cursor-pointer items-center underline decoration-muted-foreground/60 underline-offset-4 hover:decoration-current max-md:min-h-11";

export function WorkspaceOverview() {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const [revision, setRevision] = useState(0);
  const officeEnabled = useFeature("office");
  const [selectedWorkspace, selectWorkspace] = useState("");
  const invalidateRunningCounts = useAppStore(
    (state) => state.invalidateWorkspaceRunningTaskCounts,
  );
  const adjustOverviewSurfaceCount = useAppStore(
    (state) => state.adjustWorkspaceOverviewSurfaceCount,
  );
  useEffect(() => {
    adjustOverviewSurfaceCount(1);
    invalidateRunningCounts();
    return () => adjustOverviewSurfaceCount(-1);
  }, [adjustOverviewSurfaceCount, invalidateRunningCounts]);
  const refresh = useCallback(() => {
    setRevision((value) => value + 1);
    invalidateRunningCounts?.();
  }, [invalidateRunningCounts]);
  const overview = useWorkspaceOverview(revision);
  const runningCounts = useAppStore((state) => state.workspaceRunningTaskCounts);
  const boards = useMemo<OverviewBoard[]>(
    () =>
      overview.status === "ready" && overview.rows.length >= 2
        ? overview.rows.map((row) => ({ id: row.workspace_id, name: row.name }))
        : [],
    [overview],
  );
  const runningSummary = useMemo(
    () => summarizeRunningTasks(boards, runningCounts),
    [boards, runningCounts],
  );
  const countsOrTasksPartial =
    overview.status === "unavailable" ||
    (overview.status === "ready" &&
      (overview.countsPartial ||
        Object.values(overview.tasks).some((read) => read.status === "unavailable")));
  const partial =
    countsOrTasksPartial ||
    (boards.length >= 2 &&
      (runningSummary.status === "partial" || runningSummary.status === "unavailable"));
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
        <OverviewBody
          overview={overview}
          boards={boards}
          runningSummary={runningSummary}
          partial={partial}
          revision={revision}
          runningCountsRevision={runningCounts.revision}
          refresh={refresh}
          officeEnabled={officeEnabled}
          selectedWorkspace={selectedWorkspace}
          onSelectWorkspace={selectWorkspace}
        />
      </div>
    </main>
  );
}

function OverviewBody({
  overview,
  boards,
  runningSummary,
  partial,
  revision,
  runningCountsRevision,
  refresh,
  officeEnabled,
  selectedWorkspace,
  onSelectWorkspace,
}: {
  overview: WorkspaceOverviewState;
  boards: OverviewBoard[];
  runningSummary: ReturnType<typeof summarizeRunningTasks>;
  partial: boolean;
  revision: number;
  runningCountsRevision: number;
  refresh: () => void;
  officeEnabled: boolean;
  selectedWorkspace: string;
  onSelectWorkspace: (id: string) => void;
}) {
  const { t } = useTranslation();
  if (overview.status === "loading")
    return (
      <p role="status" className="text-sm">
        {t("common:loading")}
      </p>
    );
  if (overview.status === "unavailable")
    return (
      <>
        <OverviewTotal total={null} partial refresh={refresh} />
        <p role="status" className="text-sm text-muted-foreground">
          {t("sidebar:workspaceOverview.countsUnavailable")}
        </p>
      </>
    );
  if (overview.rows.length < 2)
    return (
      <p role="status" className="text-sm text-muted-foreground">
        {t("sidebar:workspaceOverview.minimum")}
      </p>
    );
  const ready = overview.rows.filter((row) => row.status === "ready");
  const total = ready.length ? ready.reduce((sum, row) => sum + row.waiting_input_tasks, 0) : null;
  return (
    <>
      <OverviewTotal total={total} partial={partial} refresh={refresh} />
      <WorkspaceOverviewAttention overview={overview} />
      <WorkspaceOverviewRunning
        summary={runningSummary}
        revision={revision}
        runningCountsRevision={runningCountsRevision}
        onRetry={refresh}
      />
      {officeEnabled && (
        <WorkspaceRecentActivity
          workspaces={boards}
          selected={selectedWorkspace}
          onSelect={onSelectWorkspace}
          revision={revision}
        />
      )}
    </>
  );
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
