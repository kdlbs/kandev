"use client";

import { Fragment, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown, IconChevronRight } from "@tabler/icons-react";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@kandev/ui/table";
import { formatDateTime } from "@/lib/i18n/formats";
import type {
  TaskWorkflowUsage,
  WorkflowUsageMeasure,
  WorkflowUsageStep,
  WorkflowUsageVisit,
} from "@/lib/types/workflow-usage";
import {
  formatMetric,
  formatShare,
  hasAgentWork,
  isCurrentStep,
  metricShare,
  type WorkflowUsageMetric,
} from "@/lib/utils/workflow-usage";
import { cn } from "@/lib/utils";
import { NEUTRAL_USAGE_COLOR, stepColors } from "./usage-colors";
import { useMetricLabels } from "./usage-metric-tiles";
import { StepName, UsageColorDot, useToggleSet, visitKey } from "./workflow-usage-steps";
import { UsageCostNote, VisitDetails } from "./workflow-usage-visit";

const COLUMNS: WorkflowUsageMetric[] = ["time", "turns", "tokens", "cost"];
const COLUMN_COUNT = COLUMNS.length + 2;

/** Every metric, with the chosen one emphasized and its share last. */
function MeasureCells({
  measure,
  totals,
  metric,
}: {
  measure: WorkflowUsageMeasure;
  totals: WorkflowUsageMeasure;
  metric: WorkflowUsageMetric;
}) {
  const { t } = useTranslation();
  if (!hasAgentWork(measure)) {
    return (
      <TableCell colSpan={COLUMN_COUNT - 1} className="text-right text-muted-foreground">
        {t("task:workflowUsage.noAgentWork")}
      </TableCell>
    );
  }
  const share = metricShare(measure, totals, metric);
  return (
    <>
      {COLUMNS.map((column) => (
        <TableCell
          key={column}
          className={cn("text-right tabular-nums", column === metric && "font-semibold")}
        >
          {formatMetric(t, measure, column)}
        </TableCell>
      ))}
      <TableCell className="text-right tabular-nums text-muted-foreground">
        {share === null ? t("task:workflowUsage.unknown") : formatShare(share)}
      </TableCell>
    </>
  );
}

function ExpandButton({
  expanded,
  onClick,
  children,
}: {
  expanded: boolean;
  onClick: () => void;
  children: ReactNode;
}) {
  const Chevron = expanded ? IconChevronDown : IconChevronRight;
  return (
    <button
      type="button"
      className="flex min-h-7 w-full cursor-pointer items-center gap-2 text-left focus-visible:ring-1 focus-visible:ring-ring"
      aria-expanded={expanded}
      onClick={onClick}
    >
      <Chevron className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
      {children}
    </button>
  );
}

type SharedProps = {
  usage: TaskWorkflowUsage;
  metric: WorkflowUsageMetric;
  open: ReadonlySet<string>;
  toggle: (key: string) => void;
};

function VisitRows({
  visit,
  usage,
  metric,
  open,
  toggle,
}: SharedProps & { visit: WorkflowUsageVisit }) {
  const { t } = useTranslation();
  const key = visitKey(visit.id);
  return (
    <Fragment>
      <TableRow data-testid="workflow-usage-visit" className="border-0">
        <TableCell className="py-0 pl-8">
          <ExpandButton expanded={open.has(key)} onClick={() => toggle(key)}>
            <span>
              {t("task:workflowUsage.visitNumber", { number: visit.number })}
              <span className="ml-2 text-muted-foreground">{formatDateTime(visit.entered_at)}</span>
              {visit.number > 1 && (
                <span className="ml-2 text-muted-foreground">
                  {t("task:workflowUsage.returned")}
                </span>
              )}
            </span>
          </ExpandButton>
        </TableCell>
        <MeasureCells measure={visit.measure} totals={usage.totals} metric={metric} />
      </TableRow>
      {open.has(key) && (
        <TableRow className="border-0 hover:bg-transparent">
          <TableCell colSpan={COLUMN_COUNT} className="whitespace-normal py-1 pl-14">
            <VisitDetails visit={visit} />
          </TableCell>
        </TableRow>
      )}
    </Fragment>
  );
}

function StepRows({
  step,
  color,
  ...shared
}: SharedProps & { step: WorkflowUsageStep; color: string }) {
  const { t } = useTranslation();
  const { usage, metric, open, toggle } = shared;
  const expanded = open.has(step.key);
  return (
    <>
      <TableRow
        data-testid="workflow-usage-step"
        data-step-key={step.key}
        className={cn("border-b-0 border-t", isCurrentStep(step) && "bg-primary/10")}
      >
        <TableCell className="whitespace-normal py-1">
          <ExpandButton expanded={expanded} onClick={() => toggle(step.key)}>
            <span className="flex min-w-0 flex-1 font-medium">
              <StepName
                step={step}
                color={color}
                currentWorkflow={usage.workflow_name}
                activity={usage.activity}
              />
            </span>
          </ExpandButton>
          <span className="block pl-5.5">
            <UsageCostNote measure={step.measure} />
          </span>
        </TableCell>
        <MeasureCells measure={step.measure} totals={usage.totals} metric={metric} />
      </TableRow>
      {expanded &&
        step.visits.map((visit) => <VisitRows key={visit.id} visit={visit} {...shared} />)}
      {expanded && step.unresolved && (
        <TableRow data-testid="workflow-usage-unresolved" className="border-0">
          <TableCell className="pl-14 text-muted-foreground">
            {t("task:workflowUsage.unresolved")}
          </TableCell>
          <MeasureCells measure={step.unresolved} totals={usage.totals} metric={metric} />
        </TableRow>
      )}
    </>
  );
}

export function WorkflowUsageTable({
  usage,
  metric,
}: {
  usage: TaskWorkflowUsage;
  metric: WorkflowUsageMetric;
}) {
  const { t } = useTranslation();
  const { labels } = useMetricLabels();
  const { open, toggle } = useToggleSet();
  const colors = stepColors(usage.steps);
  return (
    <Table data-testid="workflow-usage-table">
      <TableHeader>
        <TableRow className="border-0 hover:bg-transparent">
          <TableHead className="w-full">{t("task:workflowUsage.step")}</TableHead>
          {COLUMNS.map((column) => (
            <TableHead key={column} className="text-right">
              {labels[column]}
            </TableHead>
          ))}
          <TableHead className="text-right">{t("task:workflowUsage.share")}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {usage.steps.map((step) => (
          <StepRows
            key={step.key}
            step={step}
            color={colors.get(step.key) ?? NEUTRAL_USAGE_COLOR}
            usage={usage}
            metric={metric}
            open={open}
            toggle={toggle}
          />
        ))}
        {usage.unattributed && (
          <TableRow data-testid="workflow-usage-unattributed" className="border-b-0 border-t">
            <TableCell>
              <span className="flex items-center gap-2 pl-5.5">
                <UsageColorDot className={NEUTRAL_USAGE_COLOR} />
                {t("task:workflowUsage.unattributed")}
              </span>
            </TableCell>
            <MeasureCells measure={usage.unattributed} totals={usage.totals} metric={metric} />
          </TableRow>
        )}
      </TableBody>
    </Table>
  );
}
