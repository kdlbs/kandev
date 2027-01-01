"use client";

import { Fragment, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown, IconChevronRight } from "@tabler/icons-react";
import { Card, CardContent } from "@kandev/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@kandev/ui/table";
import { useMetricLabels } from "@/components/task/usage/usage-metric-tiles";
import { NEUTRAL_USAGE_COLOR, usageColor } from "@/components/task/usage/usage-colors";
import { UsageSplitBar, type UsageMark } from "@/components/task/usage/workflow-usage-bar";
import { UsageColorDot } from "@/components/task/usage/workflow-usage-steps";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { WorkflowStatsFilters } from "@/lib/api/domains/workflow-stats-api";
import type { WorkflowStats, WorkflowStatsStep } from "@/lib/types/workflow-usage";
import {
  formatMetric,
  formatShare,
  metricAmount,
  metricShare,
  type WorkflowUsageMetric,
} from "@/lib/utils/workflow-usage";
import { amountText, stepCells, stepColumns, stepDetails, stepName } from "./workflow-usage-format";
import { StepTaskList } from "./workflow-usage-tasks";

/** Models with a color of their own; the rest share the neutral one. */
const NAMED_MODELS = 5;

type StepsProps = {
  workspaceId: string;
  filters: WorkflowStatsFilters;
  report: WorkflowStats;
  metric: WorkflowUsageMetric;
};

type RowProps = StepsProps & {
  step: WorkflowStatsStep;
  max: number;
  open: boolean;
  onToggle: () => void;
};

type ModelPart = { name: string; cost: number; className: string };

/** One step's cost by model. A model keeps its color under any filter. */
function useModelParts(report: WorkflowStats) {
  const { t } = useTranslation();
  const named = report.options.models.slice(0, NAMED_MODELS);
  return (step: WorkflowStatsStep): ModelPart[] => {
    const byModel = step.model_cost ?? {};
    const rest = Object.entries(byModel)
      .filter(([model]) => !named.includes(model))
      .reduce((sum, [, cost]) => sum + Number(cost), 0);
    const parts = named.map((model, index) => ({
      name: model,
      cost: Number(byModel[model] ?? 0),
      className: usageColor(index),
    }));
    parts.push({
      name: t("stats:workflows.otherModels"),
      cost: rest,
      className: NEUTRAL_USAGE_COLOR,
    });
    return parts.filter((part) => part.cost > 0);
  };
}

function ModelLegend({ report }: { report: WorkflowStats }) {
  const modelParts = useModelParts(report);
  const items = new Map<string, string>();
  for (const step of report.steps) {
    for (const part of modelParts(step)) items.set(part.name, part.className);
  }
  return (
    <ul className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
      {[...items].map(([name, className]) => (
        <li key={name} className="flex min-w-0 items-center gap-1.5">
          <UsageColorDot className={className} />
          <span className="truncate">{name}</span>
        </li>
      ))}
    </ul>
  );
}

/** Sized against the largest step; cost is split by model. */
function StepBar({ step, report, metric, max }: RowProps) {
  const { t } = useTranslation();
  const modelParts = useModelParts(report);
  const value = metricAmount(step.measure, metric) ?? 0;
  if (max <= 0 || value <= 0) return null;
  const name = stepName(t, step);
  const share = metricShare(step.measure, report.summary.measure, metric);
  const whole: UsageMark = {
    key: "step",
    name,
    text: formatMetric(t, step.measure, metric),
    note: share === null ? undefined : formatShare(share),
    value,
    className: "bg-primary",
  };
  const parts = metric === "cost" ? modelParts(step) : [];
  const marks = parts.map(
    (part): UsageMark => ({
      key: part.name,
      name: part.name,
      text: `${amountText(t, { subcents: String(part.cost) })}, ${formatShare(part.cost / value)}`,
      note: name,
      value: part.cost,
      className: part.className,
    }),
  );
  return (
    <UsageSplitBar label={name} marks={marks.length > 0 ? marks : [whole]} share={value / max} />
  );
}

function ExpandButton({
  open,
  onToggle,
  children,
}: {
  open: boolean;
  onToggle: () => void;
  children: ReactNode;
}) {
  const Chevron = open ? IconChevronDown : IconChevronRight;
  return (
    <button
      type="button"
      aria-expanded={open}
      onClick={onToggle}
      className="flex min-h-11 w-full min-w-0 cursor-pointer items-center gap-2 text-left focus-visible:ring-1 focus-visible:ring-ring pointer-fine:min-h-8"
    >
      <Chevron className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
      {children}
    </button>
  );
}

function StepDetails({
  step,
  metric,
  workspaceId,
  filters,
  facts,
}: RowProps & { facts?: [string, string][] }) {
  const { t } = useTranslation();
  const { labels } = useMetricLabels();
  const all = [...(facts ?? []), ...stepDetails(t, step, labels, metric)];
  return (
    <div className="space-y-3 rounded-md bg-muted/50 p-3">
      <dl className="flex flex-wrap gap-x-6 gap-y-2 text-xs">
        {all.map(([label, value]) => (
          <div key={label}>
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="font-medium tabular-nums">{value}</dd>
          </div>
        ))}
      </dl>
      <StepTaskList
        workspaceId={workspaceId}
        stepKey={step.key}
        filters={filters}
        metric={metric}
      />
    </div>
  );
}

function DesktopRow(props: RowProps) {
  const { t } = useTranslation();
  const { labels } = useMetricLabels();
  const { step, report, metric, open, onToggle } = props;
  const columns = stepColumns(t, labels[metric]);
  const cells = stepCells(t, step, report.summary.measure, metric);
  return (
    <Fragment>
      <TableRow
        data-testid="workflow-stats-step"
        data-step-key={step.key}
        className="hover:bg-transparent"
      >
        <TableCell className="py-0.5">
          <ExpandButton open={open} onToggle={onToggle}>
            <span className="max-w-52 truncate font-medium">{stepName(t, step)}</span>
            {step.workflow_name && !props.filters.workflow && (
              <span className="max-w-36 truncate text-muted-foreground">{step.workflow_name}</span>
            )}
          </ExpandButton>
        </TableCell>
        <TableCell className="w-full min-w-36">
          <StepBar {...props} />
        </TableCell>
        {columns.map(([key]) => (
          <TableCell
            key={key}
            data-column={key}
            className={`text-right tabular-nums ${key === "value" ? "font-semibold" : ""}`}
          >
            {cells[key]}
          </TableCell>
        ))}
      </TableRow>
      {open && (
        <TableRow className="hover:bg-transparent">
          <TableCell colSpan={columns.length + 2} className="whitespace-normal pl-7">
            <StepDetails {...props} />
          </TableCell>
        </TableRow>
      )}
    </Fragment>
  );
}

function DesktopTable({ metric, children }: { metric: WorkflowUsageMetric; children: ReactNode }) {
  const { t } = useTranslation();
  const { labels, byStep } = useMetricLabels();
  return (
    <Table data-testid="workflow-stats-table" className="text-xs">
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead className="pl-7">{t("task:workflowUsage.step")}</TableHead>
          <TableHead>
            <span className="sr-only">{byStep[metric]}</span>
          </TableHead>
          {stepColumns(t, labels[metric]).map(([key, label]) => (
            <TableHead key={key} className="text-right">
              {label}
            </TableHead>
          ))}
        </TableRow>
      </TableHeader>
      <TableBody>{children}</TableBody>
    </Table>
  );
}

/** The chosen metric over its bar; expanding shows every other figure. */
function PhoneRow(props: RowProps) {
  const { t } = useTranslation();
  const { labels } = useMetricLabels();
  const { step, report, metric, open, onToggle } = props;
  const cells = stepCells(t, step, report.summary.measure, metric);
  const facts = stepColumns(t, labels[metric])
    .filter(([key]) => key !== "value" && key !== "share")
    .map(([key, label]): [string, string] => [label, cells[key]]);
  return (
    <li data-testid="workflow-stats-step" data-step-key={step.key} className="space-y-1 pb-3">
      <ExpandButton open={open} onToggle={onToggle}>
        <span className="min-w-0 flex-1 truncate text-sm">{stepName(t, step)}</span>
        <span className="shrink-0 text-xs tabular-nums text-muted-foreground">{cells.share}</span>
        <span className="shrink-0 text-sm font-semibold tabular-nums">{cells.value}</span>
      </ExpandButton>
      <StepBar {...props} />
      {open && (
        <div className="pt-2">
          <StepDetails {...props} facts={facts} />
        </div>
      )}
    </li>
  );
}

export function WorkflowStatsSteps(props: StepsProps) {
  const { t } = useTranslation();
  const { byStep } = useMetricLabels();
  const { report, metric } = props;
  const { isMobile } = useResponsiveBreakpoint();
  const [open, setOpen] = useState<string | null>(null);
  const steps = report.unattributed ? [...report.steps, report.unattributed] : report.steps;
  const max = Math.max(0, ...steps.map((step) => metricAmount(step.measure, metric) ?? 0));
  const rowProps = (step: WorkflowStatsStep): RowProps => ({
    ...props,
    step,
    max,
    open: open === step.key,
    onToggle: () => setOpen((current) => (current === step.key ? null : step.key)),
  });
  return (
    <Card className="min-w-0 rounded-md py-4" data-testid="workflow-stats-steps">
      <CardContent className="space-y-3 px-4">
        <div className="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-2">
          <h2 className="text-sm font-semibold">
            {byStep[metric]}
            <span className="ml-2 text-xs font-normal text-muted-foreground">
              {t("stats:workflows.taskCount", { count: report.summary.tasks })}
            </span>
          </h2>
          {metric === "cost" && <ModelLegend report={report} />}
        </div>
        {isMobile ? (
          <ul>
            {steps.map((step) => (
              <PhoneRow key={step.key} {...rowProps(step)} />
            ))}
          </ul>
        ) : (
          <DesktopTable metric={metric}>
            {steps.map((step) => (
              <DesktopRow key={step.key} {...rowProps(step)} />
            ))}
          </DesktopTable>
        )}
        <div className="text-xs text-muted-foreground">
          <p>{t("stats:workflows.visitNote")}</p>
          <p>{t("task:workflowUsage.estimateNote")}</p>
        </div>
      </CardContent>
    </Card>
  );
}
