"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import type { WorkflowStatsFilters } from "@/lib/api/domains/workflow-stats-api";
import { linkToTask } from "@/lib/links";
import Link from "@/components/routing/app-link";
import type { WorkflowStatsTask } from "@/lib/types/workflow-usage";
import { formatMetric } from "@/lib/utils/workflow-usage";
import { useStepTasks } from "./workflow-usage-data";
import { costText, durationText } from "./workflow-usage-format";

function TaskRow({ task }: { task: WorkflowStatsTask }) {
  const { t } = useTranslation();
  const facts = [
    formatMetric(t, task.measure, "tokens"),
    t("stats:workflows.turnCount", { count: task.measure.turns }),
    t("stats:workflows.activeValue", { value: durationText(t, task.measure.active) }),
  ];
  return (
    <li
      data-testid="workflow-stats-task"
      className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 py-2"
    >
      <div className="min-w-0 flex-1 basis-48">
        <p className="truncate text-sm">{task.title}</p>
        <p className="text-xs text-muted-foreground">{facts.join(" · ")}</p>
      </div>
      <span className="text-sm tabular-nums" data-testid="workflow-stats-task-cost">
        {costText(t, task.measure)}
      </span>
      <Link
        href={linkToTask(task.task_id, { panel: "workflow-usage" })}
        className="inline-flex min-h-11 items-center text-xs underline underline-offset-2 pointer-fine:min-h-7"
      >
        {t("stats:workflows.openBreakdown")}
      </Link>
    </li>
  );
}

export function StepTaskList({
  workspaceId,
  stepKey,
  filters,
}: {
  workspaceId: string;
  stepKey: string;
  filters: WorkflowStatsFilters;
}) {
  const { t } = useTranslation();
  const state = useStepTasks(workspaceId, stepKey, filters);
  return (
    <div data-testid="workflow-stats-tasks" className="whitespace-normal">
      <p className="text-xs font-semibold text-muted-foreground">
        {t("stats:workflows.matchingTasks", { count: state.total })}
      </p>
      <ul className="divide-y">
        {state.tasks.map((task) => (
          <TaskRow key={task.task_id} task={task} />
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
