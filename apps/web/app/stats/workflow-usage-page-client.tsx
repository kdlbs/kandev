"use client";

import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import { useCopyToClipboard } from "@/hooks/use-copy-to-clipboard";
import type { RangeKey } from "./stats-utils";
import { RANGE_LABEL_KEYS } from "./stats-navigation";
import { StatsShell } from "./stats-shell";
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
  const { copied, copy } = useCopyToClipboard();
  const { filters, setFilter } = useWorkflowStatsFilters(activeRange);
  const stats = useWorkflowStats(workspaceId, filters);
  const { data, loading, error, retry } = stats;
  const { hasReport } = reportContents(data);
  return (
    <StatsShell
      range={filters.range}
      copied={copied}
      copyDisabled={!hasReport}
      onRangeChange={(range) => setFilter("range", range)}
      onCopy={() =>
        data && void copy(buildWorkflowStatsCopy(data, t(RANGE_LABEL_KEYS[stats.filters.range]), t))
      }
    >
      <div
        className="min-h-0 flex-1 space-y-3 overflow-y-auto overflow-x-hidden p-4 md:p-6"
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
    </StatsShell>
  );
}
