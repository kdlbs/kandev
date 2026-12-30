"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown, IconChevronRight, IconRepeat } from "@tabler/icons-react";
import type {
  TaskWorkflowUsage,
  WorkflowUsageActivity,
  WorkflowUsageMeasure,
  WorkflowUsageStep,
} from "@/lib/types/workflow-usage";
import {
  formatMetric,
  formatShare,
  hasAgentWork,
  isCurrentStep,
  metricShare,
  workflowUsageStepName,
  type WorkflowUsageMetric,
} from "@/lib/utils/workflow-usage";
import { cn } from "@/lib/utils";
import { CurrentStepMark } from "./usage-activity";
import { NEUTRAL_USAGE_COLOR, stepColors } from "./usage-colors";
import { UsageCostNote, WorkflowUsageVisitRow } from "./workflow-usage-visit";

// i18n-exempt: internal expansion key, never shown.
export const visitKey = (id: string) => `visit:${id}`;

export function useToggleSet() {
  const [open, setOpen] = useState<ReadonlySet<string>>(() => new Set());
  const toggle = (key: string) =>
    setOpen((current) => {
      const next = new Set(current);
      if (!next.delete(key)) next.add(key);
      return next;
    });
  return { open, toggle };
}

export function UsageColorDot({ className }: { className: string }) {
  return <span className={cn("size-2.5 shrink-0 rounded-[3px]", className)} aria-hidden="true" />;
}

/** The step's color, name, visits and whether the task is in it now. */
export function StepName({
  step,
  color,
  currentWorkflow,
  activity,
}: {
  step: WorkflowUsageStep;
  color: string;
  currentWorkflow?: string;
  activity?: WorkflowUsageActivity;
}) {
  const { t } = useTranslation();
  const previous = step.workflow_name && step.workflow_name !== currentWorkflow;
  return (
    <span className="flex min-w-0 flex-1 items-center gap-2">
      <UsageColorDot className={color} />
      <span className="min-w-0 truncate">
        {workflowUsageStepName(t, step)}
        {previous && (
          <span className="ml-2 text-xs text-muted-foreground">{step.workflow_name}</span>
        )}
      </span>
      {step.visit_count > 1 && (
        <span className="flex shrink-0 items-center gap-1 text-[11px] text-muted-foreground">
          <IconRepeat className="size-3" aria-hidden="true" />
          {t("task:workflowUsage.visitCount", { count: step.visit_count })}
        </span>
      )}
      {isCurrentStep(step) && <CurrentStepMark activity={activity} />}
    </span>
  );
}

function StepAmount({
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
      <span className="shrink-0 text-xs text-muted-foreground">
        {t("task:workflowUsage.noAgentWork")}
      </span>
    );
  }
  const share = metricShare(measure, totals, metric);
  return (
    <>
      {share !== null && (
        <span className="shrink-0 text-xs tabular-nums text-muted-foreground">
          {formatShare(share)}
        </span>
      )}
      <span className="min-w-12 shrink-0 text-right font-semibold tabular-nums">
        {formatMetric(t, measure, metric)}
      </span>
    </>
  );
}

type StepRowProps = {
  step: WorkflowUsageStep;
  color: string;
  usage: TaskWorkflowUsage;
  metric: WorkflowUsageMetric;
  open: ReadonlySet<string>;
  toggle: (key: string) => void;
};

function StepRow({ step, color, usage, metric, open, toggle }: StepRowProps) {
  const { t } = useTranslation();
  const expanded = open.has(step.key);
  const Chevron = expanded ? IconChevronDown : IconChevronRight;
  return (
    <li data-testid="workflow-usage-step" data-step-key={step.key}>
      <button
        type="button"
        className={cn(
          "-mx-1.5 flex min-h-11 w-[calc(100%+0.75rem)] cursor-pointer flex-col justify-center rounded-md px-1.5 text-left text-sm hover:bg-muted/60 focus-visible:ring-1 focus-visible:ring-ring pointer-fine:min-h-7.5 pointer-fine:text-[13px]",
          isCurrentStep(step) && "bg-primary/10 hover:bg-primary/15",
        )}
        aria-expanded={expanded}
        onClick={() => toggle(step.key)}
      >
        <span className="flex w-full items-center gap-2">
          <StepName
            step={step}
            color={color}
            currentWorkflow={usage.workflow_name}
            activity={usage.activity}
          />
          <StepAmount measure={step.measure} totals={usage.totals} metric={metric} />
          <Chevron className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
        </span>
        {metric === "cost" && (
          <span className="pl-4.5">
            <UsageCostNote measure={step.measure} />
          </span>
        )}
      </button>
      {expanded && (
        <ul className="ml-1 border-l pl-3.5">
          {step.visits.map((visit) => (
            <WorkflowUsageVisitRow
              key={visit.id}
              visit={visit}
              metric={metric}
              open={open.has(visitKey(visit.id))}
              onToggle={() => toggle(visitKey(visit.id))}
            />
          ))}
          {step.unresolved && (
            <li
              className="flex min-h-7 items-center justify-between gap-3 text-xs"
              data-testid="workflow-usage-unresolved"
            >
              <span className="text-muted-foreground">{t("task:workflowUsage.unresolved")}</span>
              <span className="tabular-nums">{formatMetric(t, step.unresolved, metric)}</span>
            </li>
          )}
        </ul>
      )}
    </li>
  );
}

export function WorkflowUsageSteps({
  usage,
  metric,
}: {
  usage: TaskWorkflowUsage;
  metric: WorkflowUsageMetric;
}) {
  const { t } = useTranslation();
  const { open, toggle } = useToggleSet();
  const colors = stepColors(usage.steps);
  return (
    <ul>
      {usage.steps.map((step) => (
        <StepRow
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
        <li
          className="flex min-h-7.5 items-center gap-2 pr-5.5 text-[13px]"
          data-testid="workflow-usage-unattributed"
        >
          <UsageColorDot className={NEUTRAL_USAGE_COLOR} />
          <span className="min-w-0 flex-1 truncate text-muted-foreground">
            {t("task:workflowUsage.unattributed")}
          </span>
          <StepAmount measure={usage.unattributed} totals={usage.totals} metric={metric} />
        </li>
      )}
    </ul>
  );
}
