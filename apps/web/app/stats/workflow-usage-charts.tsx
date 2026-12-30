"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Card, CardContent } from "@kandev/ui/card";
import {
  UsageColumns,
  UsageSplitBar,
  type UsageMark,
} from "@/components/task/usage/workflow-usage-bar";
import { formatDate } from "@/lib/i18n/formats";
import type { WorkflowStats, WorkflowStatsCompletion } from "@/lib/types/workflow-usage";
import { formatShare } from "@/lib/utils/workflow-usage";
import { amountText, perCompletedTask } from "./workflow-usage-format";

/** Above this many columns only the ends of the trend are labelled. */
const MAX_LABELLED_COLUMNS = 6;

/** What the report leaves out. Shown even when there is nothing else to show. */
export function WorkflowStatsDisclosures({ report }: { report: WorkflowStats }) {
  const { t } = useTranslation();
  const { summary } = report;
  return (
    <>
      {summary.excluded_completed > 0 && (
        <p className="text-xs text-muted-foreground">
          {t("stats:workflows.excludedCompleted", { count: summary.excluded_completed })}
        </p>
      )}
      {!!summary.unreconciled_tasks && (
        <p className="text-xs text-muted-foreground">
          {t("stats:workflows.unreconciledTasks", { count: summary.unreconciled_tasks })}
        </p>
      )}
    </>
  );
}

function StatCard({
  title,
  testId,
  children,
}: {
  title: string;
  testId: string;
  children: ReactNode;
}) {
  return (
    <Card className="min-w-0 rounded-md py-4" data-testid={testId}>
      <CardContent className="space-y-1 px-4">
        <h2 className="text-xs font-normal text-muted-foreground">{title}</h2>
        {children}
      </CardContent>
    </Card>
  );
}

/** Says that there is nothing to report, in place of an unknown or zero amount. */
function NothingYet({ title, note }: { title: string; note: string }) {
  return (
    <>
      <p className="pt-1 text-sm font-semibold">{title}</p>
      <p className="text-xs text-muted-foreground">{note}</p>
    </>
  );
}

function TrendColumns({ trend }: { trend: WorkflowStatsCompletion[] }) {
  const { t } = useTranslation();
  const day = (start: string | undefined) =>
    formatDate(start ?? "", { month: "short", day: "numeric", timeZone: "UTC" });
  const points = trend.map((point, index) => {
    const { cost } = point.usage;
    const each = cost && Math.round(Number(cost.subcents) / Math.max(point.tasks, 1));
    return {
      day: day(point.start),
      mark: {
        key: point.start ?? String(index),
        name: day(point.start),
        text: amountText(t, cost && { ...cost, subcents: String(each) }),
        note: t("stats:workflows.completedTasks", { count: point.tasks }),
        value: each ?? 0,
        className: index === trend.length - 1 ? "bg-primary" : "bg-primary/50",
      } satisfies UsageMark,
    };
  });
  if (points.length < 2) return null;
  const labelled = points.length <= MAX_LABELLED_COLUMNS;
  const ends = [points[0], points[points.length - 1]];
  return (
    <div className="min-w-0 flex-1 basis-52 text-xs">
      <UsageColumns
        label={t("stats:workflows.trend")}
        marks={points.map((point) => point.mark)}
        className="justify-between"
      />
      <div className="flex justify-between gap-1 pt-1 text-muted-foreground" aria-hidden="true">
        {(labelled ? points : ends).map((point) => (
          <span
            key={point.mark.key}
            className={labelled ? "min-w-0 max-w-12 flex-1 truncate text-center" : undefined}
          >
            {point.day}
          </span>
        ))}
      </div>
    </div>
  );
}

function CompletedCard({ report }: { report: WorkflowStats }) {
  const { t } = useTranslation();
  const amount = perCompletedTask(t, report);
  return (
    <StatCard title={t("stats:workflows.perCompletedTask")} testId="workflow-stats-completed">
      {amount === null ? (
        <NothingYet
          title={t("stats:workflows.noCompletedTasks")}
          note={t("stats:workflows.tryLongerRange")}
        />
      ) : (
        <div className="flex flex-wrap items-end gap-x-8 gap-y-3">
          <div>
            <p className="text-xl font-semibold tabular-nums">{amount}</p>
            <p className="text-xs text-muted-foreground">
              {t("stats:workflows.completedTasks", { count: report.summary.completed.tasks })}
            </p>
          </div>
          <TrendColumns trend={report.trend} />
        </div>
      )}
    </StatCard>
  );
}

function ReworkCard({ report }: { report: WorkflowStats }) {
  const { t } = useTranslation();
  const { repeat, measure, return_tasks: returned, tasks } = report.summary;
  const title = t("stats:workflows.rework");
  const total = Number(measure.usage.cost?.subcents ?? 0);
  const spent = Number(repeat.cost?.subcents ?? 0);
  const amount = amountText(t, repeat.cost);
  const marks: UsageMark[] = [
    { key: "rework", name: title, text: amount, value: spent, className: "bg-primary" },
    {
      key: "first",
      name: t("stats:workflows.firstVisits"),
      text: amountText(t, { subcents: String(total - spent) }),
      value: total - spent,
      className: "bg-muted-foreground/25",
    },
  ];
  return (
    <StatCard title={title} testId="workflow-stats-rework">
      {returned === 0 ? (
        <NothingYet
          title={t("stats:workflows.noRework")}
          note={t("stats:workflows.noReworkNote")}
        />
      ) : (
        <>
          <p className="text-xl font-semibold tabular-nums">{amount}</p>
          {total > 0 && (
            <>
              <p className="pb-2 text-xs text-muted-foreground">
                {t("stats:workflows.reworkShare", { percent: formatShare(spent / total) })}
              </p>
              <UsageSplitBar label={title} marks={marks} />
            </>
          )}
          <p className="pt-1 text-xs text-muted-foreground">
            {t("stats:workflows.returnNote", { returned, count: tasks })}
          </p>
        </>
      )}
    </StatCard>
  );
}

export function WorkflowStatsCards({ report }: { report: WorkflowStats }) {
  return (
    <div className="grid gap-3 lg:grid-cols-[1.25fr_1fr]">
      <CompletedCard report={report} />
      <ReworkCard report={report} />
    </div>
  );
}
