"use client";

import { useTranslation } from "react-i18next";
import { IconChartBar } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { PageShell } from "@/components/page-shell";
import { useCopyToClipboard } from "@/hooks/use-copy-to-clipboard";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { RangeKey } from "./stats-utils";
import { RANGE_LABEL_KEYS, StatsNavigation, StatsRangeToggle } from "./stats-navigation";
import { UsageMetricTiles, useUsageMetric } from "@/components/task/usage/usage-metric-tiles";
import { WorkflowStatsCards, WorkflowStatsDisclosures } from "./workflow-usage-charts";
import { buildWorkflowStatsCopy } from "./workflow-usage-copy";
import { useWorkflowStats, useWorkflowStatsFilters, type LoadedStats } from "./workflow-usage-data";
import type { WorkflowStats } from "@/lib/types/workflow-usage";
import { WorkflowStatsFilterBar } from "./workflow-usage-filters";
import { WorkflowStatsSteps } from "./workflow-usage-table";

type Props = { workspaceId?: string; activeRange?: RangeKey };

/** A completed cohort can exist without any step row in range. */
function reportContents(data: WorkflowStats | null) {
  const hasRows = data !== null && (data.steps.length > 0 || !!data.unattributed);
  return { hasRows, hasReport: hasRows || (data?.summary.completed.tasks ?? 0) > 0 };
}

function StatsReport({ workspaceId, stats }: { workspaceId?: string; stats: LoadedStats }) {
  const { t } = useTranslation();
  const { data } = stats;
  const { hasRows, hasReport } = reportContents(data);
  const { metric, setMetric } = useUsageMetric(data?.summary.measure);
  return (
    <>
      {stats.stale && !stats.loading && (
        <p className="text-xs text-muted-foreground" data-testid="workflow-stats-stale">
          {t("stats:workflows.staleResults")}
        </p>
      )}
      {data && !hasReport && (
        <p className="text-sm text-muted-foreground" data-testid="workflow-stats-empty">
          {t("stats:workflows.empty")}
        </p>
      )}
      {data && workspaceId && (
        <>
          <WorkflowStatsDisclosures report={data} />
          {hasReport && (
            <UsageMetricTiles
              totals={data.summary.measure}
              metric={metric}
              onChange={setMetric}
              large
              testId="workflow-stats-summary"
            />
          )}
          {hasRows && (
            <WorkflowStatsSteps
              workspaceId={workspaceId}
              filters={stats.filters}
              report={data}
              metric={metric}
            />
          )}
          {hasReport && <WorkflowStatsCards report={data} />}
        </>
      )}
    </>
  );
}

export function WorkflowUsagePageClient({ workspaceId, activeRange }: Props) {
  const { t } = useTranslation();
  const { isFullDesktop } = useResponsiveBreakpoint();
  const { copied, copy } = useCopyToClipboard();
  const { filters, setFilter } = useWorkflowStatsFilters(activeRange);
  const stats = useWorkflowStats(workspaceId, filters);
  const { data, loading, error, retry } = stats;
  const { hasReport } = reportContents(data);
  const controls = (
    <>
      <StatsNavigation />
      <StatsRangeToggle range={filters.range} onChange={(range) => setFilter("range", range)} />
    </>
  );
  return (
    <PageShell
      title={t("stats:statistics")}
      icon={<IconChartBar className="h-4 w-4" />}
      className="max-lg:border-b-0 md:pointer-coarse:h-auto"
      scroll="none"
      actions={
        <>
          {isFullDesktop && controls}
          <Button
            type="button"
            variant="outline"
            className="phone-action cursor-pointer"
            disabled={!hasReport}
            onClick={() =>
              data &&
              void copy(buildWorkflowStatsCopy(data, t(RANGE_LABEL_KEYS[stats.filters.range]), t))
            }
          >
            {copied ? t("stats:copied") : t("stats:copyStats")}
          </Button>
        </>
      }
    >
      {!isFullDesktop && (
        <div
          data-testid="stats-mobile-actions"
          className="flex shrink-0 flex-wrap items-center justify-center gap-2 border-b px-3 pb-2 *:max-w-full md:pt-1"
        >
          {controls}
        </div>
      )}
      <div
        className="min-h-0 flex-1 space-y-3 overflow-y-auto overflow-x-hidden p-3 md:p-4"
        data-testid="workflow-stats"
      >
        {!workspaceId && (
          <p className="text-sm text-muted-foreground">
            {t("stats:selectAWorkspaceToViewStatistics")}
          </p>
        )}
        <WorkflowStatsFilterBar filters={filters} options={data?.options} setFilter={setFilter} />
        {loading && (
          <p className="text-xs text-muted-foreground" role="status">
            {t("task:workflowUsage.loading")}
          </p>
        )}
        {error && (
          <div role="alert" className="flex flex-wrap items-center gap-2">
            <p className="text-sm text-destructive">{t("stats:workflows.loadFailed")}</p>
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="min-h-11 cursor-pointer pointer-fine:min-h-7"
              onClick={retry}
            >
              {t("stats:retry")}
            </Button>
          </div>
        )}
        <StatsReport workspaceId={workspaceId} stats={stats} />
      </div>
    </PageShell>
  );
}
