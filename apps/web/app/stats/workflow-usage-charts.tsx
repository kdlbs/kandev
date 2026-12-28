"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Card, CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { WAITING_PATTERN_CLASS } from "@/components/task/usage/workflow-usage-bar";
import { formatDate } from "@/lib/i18n/formats";
import type { WorkflowStats, WorkflowStatsStep } from "@/lib/types/workflow-usage";
import { formatUsageCost } from "@/lib/utils/conversation-usage";
import { cn } from "@/lib/utils";
import {
  amountText,
  costText,
  durationText,
  percentText,
  stepName,
  subcents,
} from "./workflow-usage-format";

/** Categorical slots in fixed order; a model keeps its slot under any filter. */
const MODEL_COLORS = [
  "bg-[#257de0] dark:bg-[#338ced]",
  "bg-[#f47230] dark:bg-[#e76624]",
  "bg-[#00b894] dark:bg-[#00a888]",
  "bg-[#f2a600] dark:bg-[#d28e05]",
  "bg-[#ee7fac] dark:bg-[#e24d8b]",
];
const OTHER_COLOR = "bg-muted-foreground/40";

function Metric({ label, value, note }: { label: string; value: string; note?: string }) {
  return (
    <div className="min-w-0 rounded-sm border p-3">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="text-lg font-semibold tabular-nums">{value}</dd>
      {note && <dd className="text-xs text-muted-foreground">{note}</dd>}
    </div>
  );
}

export function perCompletedTask(t: ReturnType<typeof useTranslation>["t"], report: WorkflowStats) {
  const { tasks, usage } = report.summary.completed;
  if (tasks === 0 || !usage.cost) return t("task:workflowUsage.unknown");
  return amountText(t, {
    subcents: String(Math.round(Number(usage.cost.subcents) / tasks)),
    partial: usage.cost.partial,
  });
}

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

export function WorkflowStatsSummary({ report }: { report: WorkflowStats }) {
  const { t } = useTranslation();
  const { summary } = report;
  return (
    <div className="space-y-2">
      <dl className="grid grid-cols-2 gap-2 md:grid-cols-5" data-testid="workflow-stats-summary">
        <Metric label={t("stats:workflows.costInRange")} value={costText(t, summary.measure)} />
        <Metric
          label={t("stats:workflows.perCompletedTask")}
          value={perCompletedTask(t, report)}
          note={t("stats:workflows.completedTasks", { count: summary.completed.tasks })}
        />
        <Metric
          label={t("stats:workflows.repeatSpend")}
          value={amountText(t, summary.repeat.cost)}
          note={t("stats:workflows.repeatNote")}
        />
        <Metric
          label={t("stats:workflows.returnShare")}
          value={percentText(summary.return_tasks, summary.tasks)}
          note={t("stats:workflows.returnNote", {
            returned: summary.return_tasks,
            count: summary.tasks,
          })}
        />
        <Metric
          label={t("task:workflowUsage.waiting")}
          value={durationText(t, summary.measure.waiting)}
        />
      </dl>
      {report.filtered && (
        <p className="text-xs text-muted-foreground" data-testid="workflow-stats-filtered">
          {t("stats:workflows.filteredNote")}
        </p>
      )}
    </div>
  );
}

function ChartCard({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Card className="min-w-0 rounded-sm">
      <CardHeader className="pb-2">
        <CardTitle className="text-sm font-medium text-muted-foreground">{title}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-3">{children}</CardContent>
    </Card>
  );
}

type Segment = { key: string; label: string; value: number; className: string };

/** One labelled horizontal bar, scaled to the largest row of its chart. */
function BarRow({
  name,
  value,
  segments,
  max,
}: {
  name: string;
  value: string;
  segments: Segment[];
  max: number;
}) {
  const description = segments.map((segment) => segment.label).join(", ");
  return (
    <div className="space-y-1">
      <div className="flex justify-between gap-2 text-xs">
        <span className="min-w-0 truncate">{name}</span>
        <span className="shrink-0 tabular-nums">{value}</span>
      </div>
      <div role="img" aria-label={`${name}: ${description || value}`} className="flex h-2 gap-0.5">
        {segments.map((segment) => (
          <span
            key={segment.key}
            title={segment.label}
            className={cn("h-full min-w-px last:rounded-r-sm", segment.className)}
            style={{ width: `${max > 0 ? (segment.value / max) * 100 : 0}%` }}
          />
        ))}
      </div>
    </div>
  );
}

function Legend({ items }: { items: { name: string; className: string }[] }) {
  return (
    <ul className="flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted-foreground">
      {items.map((item) => (
        <li key={item.name} className="flex min-w-0 items-center gap-1">
          <span className={cn("h-3 w-3 shrink-0 rounded-sm", item.className)} aria-hidden="true" />
          <span className="truncate">{item.name}</span>
        </li>
      ))}
    </ul>
  );
}

function CostByModel({ report }: { report: WorkflowStats }) {
  const { t } = useTranslation();
  const named = report.options.models.slice(0, MODEL_COLORS.length);
  const max = Math.max(0, ...report.steps.map((step) => subcents(step.measure)));
  const segments = (step: WorkflowStatsStep): Segment[] => {
    const byModel = step.model_cost ?? {};
    const rest = Object.entries(byModel)
      .filter(([model]) => !named.includes(model))
      .reduce((sum, [, cost]) => sum + Number(cost), 0);
    const amounts = [
      ...named.map((model, index) => ({
        model,
        cost: Number(byModel[model] ?? 0),
        className: MODEL_COLORS[index],
      })),
      { model: t("stats:workflows.otherModels"), cost: rest, className: OTHER_COLOR },
    ];
    return amounts
      .filter((item) => item.cost > 0)
      .map((item) => ({
        key: item.model,
        label: `${item.model} ${formatUsageCost(String(item.cost))}`,
        value: item.cost,
        className: item.className,
      }));
  };
  const legend = named.map((model, index) => ({ name: model, className: MODEL_COLORS[index] }));
  if (report.options.models.length > named.length) {
    legend.push({ name: t("stats:workflows.otherModels"), className: OTHER_COLOR });
  }
  return (
    <ChartCard title={t("stats:workflows.costByModel")}>
      <Legend items={legend} />
      {report.steps.map((step) => (
        <BarRow
          key={step.key}
          name={stepName(t, step)}
          value={costText(t, step.measure)}
          segments={segments(step)}
          max={max}
        />
      ))}
    </ChartCard>
  );
}

function ActiveAndWaiting({ report }: { report: WorkflowStats }) {
  const { t } = useTranslation();
  const total = (step: WorkflowStatsStep) =>
    (step.measure.active?.ms ?? 0) + (step.measure.waiting?.ms ?? 0);
  const max = Math.max(0, ...report.steps.map(total));
  const segments = (step: WorkflowStatsStep): Segment[] => {
    const out: Segment[] = [];
    const add = (key: "active" | "waiting", label: string, className: string) => {
      const value = step.measure[key];
      if (!value) return;
      out.push({ key, label: `${label} ${durationText(t, value)}`, value: value.ms, className });
    };
    add("active", t("task:workflowUsage.active"), "bg-primary");
    add("waiting", t("task:workflowUsage.waiting"), WAITING_PATTERN_CLASS);
    return out;
  };
  return (
    <ChartCard title={t("stats:workflows.activeAndWaiting")}>
      <Legend
        items={[
          { name: t("task:workflowUsage.active"), className: "bg-primary" },
          { name: t("task:workflowUsage.waiting"), className: WAITING_PATTERN_CLASS },
        ]}
      />
      {report.steps.map((step) => (
        <BarRow
          key={step.key}
          name={stepName(t, step)}
          value={`${durationText(t, step.measure.active)} / ${durationText(t, step.measure.waiting)}`}
          segments={segments(step)}
          max={max}
        />
      ))}
    </ChartCard>
  );
}

function CompletionTrend({ report }: { report: WorkflowStats }) {
  const { t } = useTranslation();
  const points = report.trend.map((point) => {
    const cost = point.usage.cost;
    const each = cost && Number(cost.subcents) / Math.max(point.tasks, 1);
    return { start: point.start ?? "", tasks: point.tasks, each, partial: cost?.partial };
  });
  const max = Math.max(0, ...points.map((point) => point.each ?? 0));
  return (
    <ChartCard title={t("stats:workflows.trend")}>
      {points.length === 0 && (
        <p className="text-xs text-muted-foreground">{t("stats:workflows.noCompletions")}</p>
      )}
      {points.map((point) => (
        <BarRow
          key={point.start}
          name={`${formatDate(point.start, { dateStyle: "medium", timeZone: "UTC" })} · ${t(
            "stats:workflows.completedTasks",
            { count: point.tasks },
          )}`}
          value={amountText(
            t,
            point.each === undefined
              ? undefined
              : { subcents: String(Math.round(point.each)), partial: point.partial },
          )}
          segments={
            point.each === undefined
              ? []
              : [{ key: "cost", label: "", value: point.each, className: "bg-primary" }]
          }
          max={max}
        />
      ))}
    </ChartCard>
  );
}

export function WorkflowStatsCharts({ report }: { report: WorkflowStats }) {
  return (
    <div className="grid gap-3 lg:grid-cols-2">
      <CostByModel report={report} />
      <ActiveAndWaiting report={report} />
      <div className="lg:col-span-2">
        <CompletionTrend report={report} />
      </div>
    </div>
  );
}
