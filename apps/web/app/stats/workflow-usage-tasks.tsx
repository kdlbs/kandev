"use client";

import { useTranslation } from "react-i18next";
import { IconChevronRight } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import type { WorkflowStatsFilters } from "@/lib/api/domains/workflow-stats-api";
import { linkToTask } from "@/lib/links";
import Link from "@/components/routing/app-link";
import type { WorkflowStatsTask } from "@/lib/types/workflow-usage";
import { formatMetric, type WorkflowUsageMetric } from "@/lib/utils/workflow-usage";
import { useStepTasks } from "./workflow-usage-data";

function TaskRow({ task, metric }: { task: WorkflowStatsTask; metric: WorkflowUsageMetric }) {
  const { t } = useTranslation();
  const visits = t("task:workflowUsage.visitCount", { count: task.visits });
  const time = t("task:workflowUsage.agentTimeAmount", {
    duration: formatMetric(t, task.measure, "time"),
  });
  return (
    <li data-testid="workflow-stats-task">
      <Link
        href={linkToTask(task.task_id, { panel: "workflow-usage" })}
        className="-mx-1.5 flex min-h-11 items-center gap-3 rounded-sm px-1.5 text-xs hover:bg-muted focus-visible:ring-1 focus-visible:ring-ring pointer-fine:min-h-7"
      >
        <span className="min-w-0 flex-1">
          <span className="block truncate">{task.title}</span>
          <span className="block text-muted-foreground md:hidden">{`${visits}, ${time}`}</span>
        </span>
        <span className="hidden shrink-0 text-muted-foreground md:block">{`${visits}, ${time}`}</span>
        <span
          className="min-w-14 shrink-0 text-right font-semibold tabular-nums"
          data-testid="workflow-stats-task-value"
        >
          {formatMetric(t, task.measure, metric)}
        </span>
        <span className="sr-only">{t("stats:workflows.openBreakdown")}</span>
        <IconChevronRight className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
      </Link>
    </li>
  );
}

export function StepTaskList({
  workspaceId,
  stepKey,
  filters,
  metric,
}: {
  workspaceId: string;
  stepKey: string;
  filters: WorkflowStatsFilters;
  metric: WorkflowUsageMetric;
}) {
  const { t } = useTranslation();
  const state = useStepTasks(workspaceId, stepKey, filters);
  return (
    <div data-testid="workflow-stats-tasks" className="whitespace-normal">
      <p className="text-xs font-semibold text-muted-foreground">
        {t("stats:workflows.matchingTasks", { count: state.total })}
      </p>
      <ul>
        {state.tasks.map((task) => (
          <TaskRow key={task.task_id} task={task} metric={metric} />
        ))}
      </ul>
      {state.loading && (
        <p className="py-2 text-xs text-muted-foreground" role="status">
          {t("task:workflowUsage.loading")}
        </p>
      )}
      {state.error && (
        <p className="py-2 text-xs text-destructive" role="alert">
          {t("stats:workflows.loadFailed")}
        </p>
      )}
      {!state.loading && state.loadMore && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="min-h-11 cursor-pointer pointer-fine:min-h-7"
          onClick={state.loadMore}
        >
          {state.error ? t("stats:retry") : t("stats:workflows.loadMore")}
        </Button>
      )}
    </div>
  );
}
