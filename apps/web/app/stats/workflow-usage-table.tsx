"use client";

import { Fragment, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown, IconChevronRight } from "@tabler/icons-react";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@kandev/ui/table";
import { ToggleGroup, ToggleGroupItem } from "@kandev/ui/toggle-group";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { WorkflowStatsFilters } from "@/lib/api/domains/workflow-stats-api";
import type { WorkflowStats, WorkflowStatsStep } from "@/lib/types/workflow-usage";
import {
  durationText,
  stepCells,
  stepColumns,
  stepName,
  subcents,
  type StatsMode,
} from "./workflow-usage-format";
import { StepTaskList } from "./workflow-usage-tasks";

type StepsProps = {
  workspaceId: string;
  filters: WorkflowStatsFilters;
  report: WorkflowStats;
};

type RowProps = StepsProps & {
  step: WorkflowStatsStep;
  totalCost: number;
  mode: StatsMode;
  open: boolean;
  onToggle: () => void;
};

function Toggle<T extends string>({
  label,
  value,
  items,
  onChange,
}: {
  label: string;
  value: T;
  items: [T, string][];
  onChange: (value: T) => void;
}) {
  return (
    <ToggleGroup
      type="single"
      variant="outline"
      value={value}
      onValueChange={(next) => next && onChange(next as T)}
      aria-label={label}
      className="flex-wrap"
    >
      {items.map(([key, text]) => (
        <ToggleGroupItem
          key={key}
          value={key}
          className="min-h-11 min-w-11 cursor-pointer px-3 text-xs pointer-fine:min-h-7"
        >
          {text}
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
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
      className="flex min-h-11 w-full min-w-0 cursor-pointer items-center gap-1 text-left focus-visible:ring-1 focus-visible:ring-ring pointer-fine:min-h-7"
    >
      <Chevron className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
      {children}
    </button>
  );
}

function DesktopRow(props: RowProps) {
  const { t } = useTranslation();
  const { step, totalCost, mode, open, onToggle, workspaceId, filters } = props;
  const columns = stepColumns(t);
  const cells = stepCells(t, step, totalCost, mode);
  return (
    <Fragment>
      <TableRow data-testid="workflow-stats-step" data-step-key={step.key}>
        <TableCell>
          <ExpandButton open={open} onToggle={onToggle}>
            <span className="font-medium">{stepName(t, step)}</span>
            {step.workflow_name && (
              <span className="ml-1 text-muted-foreground">{step.workflow_name}</span>
            )}
          </ExpandButton>
        </TableCell>
        {columns.map(([key]) => (
          <TableCell key={key} data-column={key} className="text-right tabular-nums">
            {cells[key]}
          </TableCell>
        ))}
      </TableRow>
      {open && (
        <TableRow>
          <TableCell colSpan={columns.length + 1}>
            <div className="max-w-2xl pl-5">
              <StepTaskList workspaceId={workspaceId} stepKey={step.key} filters={filters} />
            </div>
          </TableCell>
        </TableRow>
      )}
    </Fragment>
  );
}

function DesktopTable({ rows, children }: { rows: ReactNode; children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <Table data-testid="workflow-stats-table" className="text-xs">
      <TableHeader>
        <TableRow>
          <TableHead>{t("task:workflowUsage.step")}</TableHead>
          {stepColumns(t).map(([key, label]) => (
            <TableHead key={key} className="text-right">
              {label}
            </TableHead>
          ))}
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows}
        {children}
      </TableBody>
    </Table>
  );
}

function TotalRow({ report }: { report: WorkflowStats }) {
  const { t } = useTranslation();
  const { measure, tasks } = report.summary;
  const total: WorkflowStatsStep = {
    key: "total",
    measure,
    tasks,
    visits: report.steps.reduce((sum, step) => sum + step.visits, 0),
    samples: report.steps.reduce((sum, step) => sum + step.samples, 0),
  };
  const cells = stepCells(t, total, subcents(measure), "totals");
  return (
    <TableRow data-testid="workflow-stats-total" className="font-semibold">
      <TableCell>{t("stats:workflows.total")}</TableCell>
      {stepColumns(t).map(([key]) => (
        <TableCell key={key} data-column={key} className="text-right tabular-nums">
          {cells[key]}
        </TableCell>
      ))}
    </TableRow>
  );
}

type PhoneMetric = "cost" | "tokens" | "turns" | "time";

function phoneValue(metric: PhoneMetric, step: WorkflowStatsStep): number {
  if (metric === "cost") return subcents(step.measure);
  if (metric === "tokens") return Number(step.measure.usage.tokens.total);
  if (metric === "turns") return step.measure.turns;
  return (step.measure.active?.ms ?? 0) + (step.measure.waiting?.ms ?? 0);
}

/** Phone step: the chosen metric and its bar; expanding shows every metric. */
function PhoneRow(props: RowProps & { metric: PhoneMetric; max: number }) {
  const { t } = useTranslation();
  const { step, metric, max, totalCost, mode, open, onToggle, workspaceId, filters } = props;
  const cells = stepCells(t, step, totalCost, mode);
  const elapsed = step.measure.elapsed;
  const value = metric === "time" ? durationText(t, elapsed) : cells[metric];
  return (
    <li data-testid="workflow-stats-step" data-step-key={step.key} className="py-1">
      <ExpandButton open={open} onToggle={onToggle}>
        <span className="min-w-0 flex-1 truncate text-sm">{stepName(t, step)}</span>
        <span className="shrink-0 text-sm tabular-nums">{value}</span>
      </ExpandButton>
      <div className="h-2 rounded-sm bg-muted/50" aria-hidden="true">
        <div
          className="h-full rounded-sm bg-primary"
          style={{ width: `${max > 0 ? (phoneValue(metric, step) / max) * 100 : 0}%` }}
        />
      </div>
      {open && (
        <div className="space-y-2 pt-2">
          <dl className="grid grid-cols-2 gap-x-4 text-xs">
            {stepColumns(t).map(([key, label]) => (
              <div key={key} className="flex justify-between gap-2">
                <dt className="text-muted-foreground">{label}</dt>
                <dd className="tabular-nums">{cells[key]}</dd>
              </div>
            ))}
          </dl>
          <StepTaskList workspaceId={workspaceId} stepKey={step.key} filters={filters} />
        </div>
      )}
    </li>
  );
}

export function WorkflowStatsSteps(props: StepsProps) {
  const { t } = useTranslation();
  const { report } = props;
  const { isMobile } = useResponsiveBreakpoint();
  const [mode, setMode] = useState<StatsMode>("totals");
  const [metric, setMetric] = useState<PhoneMetric>("cost");
  const [open, setOpen] = useState<string | null>(null);
  const totalCost = subcents(report.summary.measure);
  const steps = report.unattributed ? [...report.steps, report.unattributed] : report.steps;
  const max = Math.max(0, ...steps.map((step) => phoneValue(metric, step)));
  const rowProps = (step: WorkflowStatsStep): RowProps => ({
    ...props,
    step,
    totalCost,
    mode,
    open: open === step.key,
    onToggle: () => setOpen((current) => (current === step.key ? null : step.key)),
  });
  return (
    <section className="space-y-2" data-testid="workflow-stats-steps">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-sm font-semibold">{t("stats:workflows.steps")}</h2>
        <Toggle<StatsMode>
          label={t("stats:workflows.mode")}
          value={mode}
          onChange={setMode}
          items={[
            ["totals", t("stats:workflows.totals")],
            ["perTask", t("stats:workflows.perTask")],
          ]}
        />
      </div>
      {isMobile ? (
        <>
          <Toggle<PhoneMetric>
            label={t("task:workflowUsage.metric")}
            value={metric}
            onChange={setMetric}
            items={[
              ["cost", t("task:workflowUsage.estCost")],
              ["tokens", t("task:workflowUsage.tokens")],
              ["turns", t("task:workflowUsage.turns")],
              ["time", t("task:workflowUsage.metricTime")],
            ]}
          />
          <ul className="divide-y">
            {steps.map((step) => (
              <PhoneRow key={step.key} {...rowProps(step)} metric={metric} max={max} />
            ))}
          </ul>
        </>
      ) : (
        <DesktopTable
          rows={steps.map((step) => (
            <DesktopRow key={step.key} {...rowProps(step)} />
          ))}
        >
          <TotalRow report={report} />
        </DesktopTable>
      )}
      <p className="text-xs text-muted-foreground">{t("task:workflowUsage.estimateNote")}</p>
    </section>
  );
}
