"use client";

import { Fragment, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown, IconChevronRight } from "@tabler/icons-react";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@kandev/ui/table";
import { formatTime } from "@/lib/i18n/formats";
import type {
  TaskWorkflowUsage,
  WorkflowUsageMeasure,
  WorkflowUsageStep,
} from "@/lib/types/workflow-usage";
import {
  formatMetric,
  formatWorkflowDuration,
  markPartial,
  metricShare,
  workflowUsageStepName,
} from "@/lib/utils/workflow-usage";
import { UsageMeasureNotes, VisitDetails } from "./workflow-usage-visit";

const COLUMN_COUNT = 8;

function MeasureCells({
  measure,
  totals,
}: {
  measure: WorkflowUsageMeasure;
  totals: WorkflowUsageMeasure;
}) {
  const { t } = useTranslation();
  const duration = (value?: { ms: number; partial?: boolean }) =>
    value
      ? markPartial(formatWorkflowDuration(t, value.ms), value.partial)
      : t("task:workflowUsage.unknown");
  const share = metricShare(measure, totals, "cost");
  const cells = [
    ["elapsed", duration(measure.elapsed)],
    ["active", duration(measure.active)],
    ["waiting", duration(measure.waiting)],
    ["turns", formatMetric(t, measure, "turns")],
    ["tokens", formatMetric(t, measure, "tokens")],
    ["cost", formatMetric(t, measure, "cost")],
    [
      "share",
      share === null
        ? t("task:workflowUsage.unknown")
        : t("task:workflowUsage.percent", { percent: Math.round(share * 1000) / 10 }),
    ],
  ];
  return (
    <>
      {cells.map(([key, value]) => (
        <TableCell key={key} className="text-right tabular-nums">
          {value}
        </TableCell>
      ))}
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
  children: React.ReactNode;
}) {
  const Chevron = expanded ? IconChevronDown : IconChevronRight;
  return (
    <button
      type="button"
      className="flex min-h-7 w-full cursor-pointer items-center gap-1 text-left focus-visible:ring-1 focus-visible:ring-ring"
      aria-expanded={expanded}
      onClick={onClick}
    >
      <Chevron className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
      <span>{children}</span>
    </button>
  );
}

type RowsProps = {
  step: WorkflowUsageStep;
  totals: WorkflowUsageMeasure;
  open: ReadonlySet<string>;
  toggle: (key: string) => void;
};

function VisitRows({ step, totals, open, toggle }: RowsProps) {
  const { t } = useTranslation();
  return step.visits.map((visit) => {
    // i18n-exempt: internal expansion key, never shown.
    const key = `visit:${visit.id}`;
    return (
      <Fragment key={visit.id}>
        <TableRow data-testid="workflow-usage-visit">
          <TableCell className="pl-8">
            <ExpandButton expanded={open.has(key)} onClick={() => toggle(key)}>
              {t("task:workflowUsage.visitNumber", { number: visit.number })}
              <span className="ml-2 text-muted-foreground">{formatTime(visit.entered_at)}</span>
              {visit.number > 1 && (
                <span className="ml-2 text-muted-foreground">{t("task:workflowUsage.return")}</span>
              )}
            </ExpandButton>
          </TableCell>
          <MeasureCells measure={visit.measure} totals={totals} />
        </TableRow>
        {open.has(key) && (
          <TableRow>
            <TableCell colSpan={COLUMN_COUNT} className="pl-12 whitespace-normal">
              <div className="max-w-md">
                <VisitDetails visit={visit} detailed />
              </div>
            </TableCell>
          </TableRow>
        )}
      </Fragment>
    );
  });
}

function StepRows(props: RowsProps) {
  const { t } = useTranslation();
  const { step, totals, open, toggle } = props;
  return (
    <>
      <TableRow data-testid="workflow-usage-step" data-step-key={step.key}>
        <TableCell className="whitespace-normal">
          <ExpandButton expanded={open.has(step.key)} onClick={() => toggle(step.key)}>
            <span className="font-medium">{workflowUsageStepName(t, step)}</span>
            {step.visit_count > 1 && (
              <span className="ml-2 text-muted-foreground">
                {t("task:workflowUsage.visitCount", { count: step.visit_count })}
              </span>
            )}
          </ExpandButton>
          <UsageMeasureNotes measure={step.measure} />
        </TableCell>
        <MeasureCells measure={step.measure} totals={totals} />
      </TableRow>
      {open.has(step.key) && <VisitRows {...props} />}
      {open.has(step.key) && step.unresolved && (
        <TableRow data-testid="workflow-usage-unresolved">
          <TableCell className="pl-8 text-muted-foreground">
            {t("task:workflowUsage.unresolved")}
          </TableCell>
          <MeasureCells measure={step.unresolved} totals={totals} />
        </TableRow>
      )}
    </>
  );
}

export function WorkflowUsageTable({ usage }: { usage: TaskWorkflowUsage }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState<ReadonlySet<string>>(() => new Set());
  const toggle = (key: string) =>
    setOpen((current) => {
      const next = new Set(current);
      if (!next.delete(key)) next.add(key);
      return next;
    });
  const headings = [
    ["elapsed", t("task:workflowUsage.elapsed")],
    ["active", t("task:workflowUsage.active")],
    ["waiting", t("task:workflowUsage.waiting")],
    ["turns", t("task:workflowUsage.turns")],
    ["tokens", t("task:workflowUsage.tokens")],
    ["cost", t("task:workflowUsage.estCost")],
    ["share", t("task:workflowUsage.share")],
  ];
  return (
    <Table data-testid="workflow-usage-table">
      <TableHeader>
        <TableRow>
          <TableHead>{t("task:workflowUsage.step")}</TableHead>
          {headings.map(([key, label]) => (
            <TableHead key={key} className="text-right">
              {label}
            </TableHead>
          ))}
        </TableRow>
      </TableHeader>
      <TableBody>
        {usage.steps.map((step) => (
          <StepRows key={step.key} step={step} totals={usage.totals} open={open} toggle={toggle} />
        ))}
        {usage.unattributed && (
          <TableRow data-testid="workflow-usage-unattributed">
            <TableCell>{t("task:workflowUsage.unattributed")}</TableCell>
            <MeasureCells measure={usage.unattributed} totals={usage.totals} />
          </TableRow>
        )}
        <TableRow data-testid="workflow-usage-total" className="font-semibold">
          <TableCell>{t("task:workflowUsage.taskTotal")}</TableCell>
          <MeasureCells measure={usage.totals} totals={usage.totals} />
        </TableRow>
      </TableBody>
    </Table>
  );
}
