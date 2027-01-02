"use client";

import { Card, CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { Button } from "@kandev/ui/button";
import { useCallback, useMemo } from "react";
import { useTranslation } from "react-i18next";
import { useRouter, useSearchParams } from "@/lib/routing/client-router";
import { useCopyToClipboard } from "@/hooks/use-copy-to-clipboard";
import type {
  CompletedTaskActivityDTO,
  DailyActivityDTO,
  RepositoryStatsDTO,
  TaskStatsDTO,
  TokenUsageMetrics,
} from "@/lib/types/http";
import { OverviewTotals, RepositoriesTable, TasksByTime } from "./overview-repositories";
import { ActivityHeatmap, CompletedTasksChart } from "./overview-charts";
import {
  ActivitySkeleton,
  CompletedTasksSkeleton,
  RepositoryTableSkeleton,
  TaskTimeSkeleton,
} from "./stats-skeletons";
import { PRStatsPanel } from "@/components/github/pr-stats";
import {
  buildStatsSummary,
  DEFAULT_RANGE,
  getRangeLabel,
  isRangeKey,
  type RangeKey,
} from "./stats-utils";
import { StatsShell } from "./stats-shell";
import {
  composeStatsResponse,
  flattenTaskStats,
  type SectionStatus,
  type StatsSectionKey,
  type StatsSections,
  useStatsSections,
} from "./stats-data";

interface StatsPageClientProps {
  workspaceId?: string;
  activeRange?: RangeKey;
  initialError?: string | null;
}

function ErrorPanel({
  title,
  message,
  onRetry,
  retrying = false,
}: {
  title: string;
  message: string;
  onRetry?: () => void;
  retrying?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <Card className="rounded-sm" role="status" aria-live="polite">
      <CardHeader className="pb-2">
        <CardTitle className="text-sm font-medium text-muted-foreground">{title}</CardTitle>
      </CardHeader>
      <CardContent>
        <p className="text-sm text-muted-foreground">{message}</p>
        {onRetry && (
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="mt-3 min-h-11 cursor-pointer px-3 text-xs [@media(pointer:fine)]:h-7 [@media(pointer:fine)]:min-h-7"
            onClick={onRetry}
            disabled={retrying}
            aria-label={t("stats:retry")}
          >
            {t("stats:retry")}
          </Button>
        )}
        {retrying && (
          <span className="sr-only" role="status" aria-live="polite">
            {t("stats:retrying")}
          </span>
        )}
      </CardContent>
    </Card>
  );
}

function SectionDivider({ id, label }: { id: string; label: string }) {
  return (
    <div id={id} className="flex scroll-mt-24 items-center gap-3 pt-2">
      <div className="text-[11px] uppercase tracking-wider text-muted-foreground">{label}</div>
      <div className="h-px flex-1 bg-border/60" />
    </div>
  );
}

function renderSection<T>(
  status: SectionStatus<T>,
  options: {
    skeleton: React.ReactNode;
    errorTitle: string;
    ready: (data: T) => React.ReactNode;
    onRetry: () => void;
  },
): React.ReactNode {
  if (status.kind === "loading") return options.skeleton;
  if (status.kind === "error") {
    return (
      <>
        <ErrorPanel
          title={options.errorTitle}
          message={status.message}
          onRetry={options.onRetry}
          retrying={status.retrying}
        />
        {status.data !== undefined && options.ready(status.data)}
      </>
    );
  }
  return options.ready(status.data);
}

function CompletedPanel({
  status,
  range,
  onRetry,
}: {
  status: SectionStatus<CompletedTaskActivityDTO[]>;
  range: RangeKey;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  return renderSection(status, {
    skeleton: <CompletedTasksSkeleton />,
    errorTitle: t("stats:completedTasks"),
    onRetry,
    ready: (data) => (
      <Card className="h-full rounded-sm">
        <CardHeader className="pb-2">
          <CardTitle className="text-sm font-medium text-muted-foreground">
            {t("stats:completedTasks")}
          </CardTitle>
        </CardHeader>
        <CardContent>
          <CompletedTasksChart completedActivity={data} range={range} />
        </CardContent>
      </Card>
    ),
  });
}

function ActivityPanel({
  status,
  completed,
  onRetry,
}: {
  status: SectionStatus<DailyActivityDTO[]>;
  completed: CompletedTaskActivityDTO[];
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  return renderSection(status, {
    skeleton: <ActivitySkeleton />,
    errorTitle: t("stats:activityLast16Weeks"),
    onRetry,
    ready: (data) => (
      <Card className="h-full rounded-sm">
        <CardHeader className="pb-2">
          <CardTitle className="text-sm font-medium text-muted-foreground">
            {t("stats:activityLast16Weeks")}
          </CardTitle>
        </CardHeader>
        <CardContent>
          <ActivityHeatmap dailyActivity={data} completedActivity={completed} />
        </CardContent>
      </Card>
    ),
  });
}

function RepositoriesPanel({
  status,
  onRetry,
}: {
  status: SectionStatus<RepositoryStatsDTO[]>;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  return renderSection(status, {
    skeleton: <RepositoryTableSkeleton />,
    errorTitle: t("stats:repositories"),
    onRetry,
    ready: (data) => (
      <Card className="h-full rounded-sm">
        <CardHeader className="pb-2">
          <CardTitle className="text-sm font-medium text-muted-foreground">
            {t("stats:repositories")}
          </CardTitle>
        </CardHeader>
        <CardContent>
          <RepositoriesTable repositories={data} />
        </CardContent>
      </Card>
    ),
  });
}

function TaskTimePanel({
  status,
  onRetry,
}: {
  status: SectionStatus<TaskStatsDTO[]>;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  return renderSection(status, {
    skeleton: <TaskTimeSkeleton />,
    errorTitle: t("stats:tasksByTime"),
    onRetry,
    ready: (data) => (
      <Card className="h-full rounded-sm">
        <CardHeader className="pb-2">
          <CardTitle className="text-sm font-medium text-muted-foreground">
            {t("stats:tasksByTime")}
          </CardTitle>
        </CardHeader>
        <CardContent>
          <TasksByTime tasks={data} />
        </CardContent>
      </Card>
    ),
  });
}

function overviewUsageForCopy(status: StatsSections["usage"]): TokenUsageMetrics | undefined {
  if (status.kind === "loading" || !status.data) return undefined;
  if (
    !status.data.projection_generation &&
    (status.data.projection_status === "preparing" || status.data.projection_pending)
  ) {
    return undefined;
  }
  return status.data.totals;
}

function completedActivityForDisplay(
  status: StatsSections["completed"],
): CompletedTaskActivityDTO[] {
  if (status.kind === "ready") return status.data;
  if (status.kind === "error") return status.data ?? [];
  return [];
}

function StatsContent({
  sections,
  range,
  workspaceId,
  onRetrySection,
}: {
  sections: StatsSections;
  range: RangeKey;
  workspaceId: string;
  onRetrySection: (key: StatsSectionKey) => void;
}) {
  const { t } = useTranslation();
  const tasks = flattenTaskStats(sections.tasks);
  const completed = completedActivityForDisplay(sections.completed);
  return (
    <div className="min-h-0 flex-1 overflow-auto bg-background">
      <div className="mx-auto max-w-7xl space-y-4 p-4 pb-[max(1rem,env(safe-area-inset-bottom))] md:p-6">
        <OverviewTotals
          global={sections.global}
          git={sections.git}
          usage={sections.usage}
          onRetryGlobal={() => onRetrySection("global")}
          onRetryGit={() => onRetrySection("git")}
          onRetryUsage={() => onRetrySection("usage")}
        />
        <div className="grid min-w-0 gap-4 lg:grid-cols-3">
          <div className="min-w-0 lg:col-span-2">
            <CompletedPanel
              status={sections.completed}
              range={range}
              onRetry={() => onRetrySection("completed")}
            />
          </div>
          <div className="min-w-0">
            <ActivityPanel
              status={sections.daily}
              completed={completed}
              onRetry={() => onRetrySection("daily")}
            />
          </div>
        </div>
        <div className="grid min-w-0 gap-4 lg:grid-cols-3">
          <div className="min-w-0 lg:col-span-2">
            <RepositoriesPanel status={sections.repos} onRetry={() => onRetrySection("repos")} />
          </div>
          <div className="min-w-0">
            <TaskTimePanel status={tasks} onRetry={() => onRetrySection("tasks")} />
          </div>
        </div>
        <SectionDivider id="github" label={t("github:pullRequests")} />
        <PRStatsPanel key={`${workspaceId}:${range}`} workspaceId={workspaceId} range={range} />
      </div>
    </div>
  );
}

export function StatsPageClient({ workspaceId, activeRange, initialError }: StatsPageClientProps) {
  const { t } = useTranslation();
  const router = useRouter();
  const searchParams = useSearchParams();
  const { copied, copy } = useCopyToClipboard();

  const rawRange = searchParams?.get("range") ?? activeRange;
  const range: RangeKey = isRangeKey(rawRange) ? rawRange : DEFAULT_RANGE;
  const rangeLabel = getRangeLabel(range);

  const { retrySection, ...sections } = useStatsSections(workspaceId, range);
  const fullStats = composeStatsResponse(sections);
  const completedInRange = useMemo(() => {
    if (sections.completed.kind !== "ready") return 0;
    return sections.completed.data.reduce((sum, item) => sum + item.completed_tasks, 0);
  }, [sections.completed]);
  const usageForCopy = overviewUsageForCopy(sections.usage);
  const statsSummary = useMemo(
    () =>
      fullStats ? buildStatsSummary(fullStats, rangeLabel, completedInRange, usageForCopy) : "",
    [fullStats, rangeLabel, completedInRange, usageForCopy],
  );
  const handleCopyStats = useCallback(() => {
    if (statsSummary) void copy(statsSummary);
  }, [copy, statsSummary]);
  const handleRangeChange = useCallback(
    (nextRange: RangeKey) => {
      const params = new URLSearchParams(searchParams?.toString() ?? "");
      params.set("range", nextRange);
      router.replace(`/stats?${params.toString()}`, { scroll: false });
    },
    [router, searchParams],
  );

  if (initialError || !workspaceId) {
    return (
      <StatsShell
        range={range}
        copied={copied}
        copyDisabled
        onRangeChange={handleRangeChange}
        onCopy={() => undefined}
      >
        <div className="flex min-h-0 flex-1 items-center justify-center bg-background">
          <p className={initialError ? "text-destructive" : "text-muted-foreground"}>
            {initialError
              ? t("stats:errorLoadingStats", { error: initialError })
              : t("stats:selectAWorkspaceToViewStatistics")}
          </p>
        </div>
      </StatsShell>
    );
  }

  return (
    <StatsShell
      range={range}
      copied={copied}
      copyDisabled={!fullStats}
      onRangeChange={handleRangeChange}
      onCopy={handleCopyStats}
    >
      <StatsContent
        sections={sections}
        range={range}
        workspaceId={workspaceId}
        onRetrySection={retrySection}
      />
    </StatsShell>
  );
}
