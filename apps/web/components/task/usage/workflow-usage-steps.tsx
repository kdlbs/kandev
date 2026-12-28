"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown, IconChevronRight } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import type { TaskWorkflowUsage, WorkflowUsageStep } from "@/lib/types/workflow-usage";
import {
  formatMetric,
  metricShare,
  workflowUsageStepName,
  type WorkflowUsageMetric,
} from "@/lib/utils/workflow-usage";
import { UsageShareBar } from "./workflow-usage-bar";
import { UsageMeasureNotes, WorkflowUsageVisitRow } from "./workflow-usage-visit";

// i18n-exempt: internal expansion key, never shown.
const visitKey = (id: string) => `visit:${id}`;

function useToggleSet() {
  const [open, setOpen] = useState<ReadonlySet<string>>(() => new Set());
  const toggle = (key: string) =>
    setOpen((current) => {
      const next = new Set(current);
      if (!next.delete(key)) next.add(key);
      return next;
    });
  return { open, toggle };
}

function StepHeading({
  step,
  currentWorkflow,
}: {
  step: WorkflowUsageStep;
  currentWorkflow?: string;
}) {
  const { t } = useTranslation();
  const previous = step.workflow_name && step.workflow_name !== currentWorkflow;
  return (
    <span className="min-w-0 flex-1 truncate">
      <span className="text-sm font-medium">{workflowUsageStepName(t, step)}</span>
      {previous && <span className="ml-2 text-xs text-muted-foreground">{step.workflow_name}</span>}
      {step.visit_count > 1 && (
        <span className="ml-2 text-xs text-muted-foreground">
          {t("task:workflowUsage.visitCount", { count: step.visit_count })}
        </span>
      )}
      {step.visits.some((visit) => visit.current) && (
        <Badge variant="secondary" className="ml-2">
          {t("task:workflowUsage.now")}
        </Badge>
      )}
    </span>
  );
}

type StepRowProps = {
  step: WorkflowUsageStep;
  usage: TaskWorkflowUsage;
  metric: WorkflowUsageMetric;
  open: ReadonlySet<string>;
  toggle: (key: string) => void;
  detailed?: boolean;
};

function StepRow({ step, usage, metric, open, toggle, detailed }: StepRowProps) {
  const { t } = useTranslation();
  const expanded = open.has(step.key);
  const share = metricShare(step.measure, usage.totals, metric);
  const waitingShare =
    metric === "time" && share !== null && step.measure.elapsed?.ms
      ? share * ((step.measure.waiting?.ms ?? 0) / step.measure.elapsed.ms)
      : 0;
  const Chevron = expanded ? IconChevronDown : IconChevronRight;
  return (
    <li data-testid="workflow-usage-step" data-step-key={step.key}>
      <button
        type="button"
        className="flex min-h-11 w-full cursor-pointer flex-col justify-center gap-1 py-1 text-left focus-visible:ring-1 focus-visible:ring-ring"
        aria-expanded={expanded}
        onClick={() => toggle(step.key)}
      >
        <span className="flex w-full items-center gap-2">
          <Chevron className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          <StepHeading step={step} currentWorkflow={usage.workflow_name} />
          <span className="shrink-0 text-sm tabular-nums">
            {formatMetric(t, step.measure, metric)}
          </span>
        </span>
        {share !== null && (
          <span className="flex w-full items-center gap-2 pl-5">
            <UsageShareBar share={share} waitingShare={waitingShare} />
            <span className="w-10 shrink-0 text-right text-xs tabular-nums text-muted-foreground">
              {t("task:workflowUsage.percent", { percent: Math.round(share * 100) })}
            </span>
          </span>
        )}
        <span className="pl-5">
          <UsageMeasureNotes measure={step.measure} />
        </span>
      </button>
      {expanded && (
        <ul className="ml-5 border-l pl-3">
          {step.visits.map((visit) => (
            <WorkflowUsageVisitRow
              key={visit.id}
              visit={visit}
              metric={metric}
              open={open.has(visitKey(visit.id))}
              onToggle={() => toggle(visitKey(visit.id))}
              detailed={detailed}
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
  detailed,
}: {
  usage: TaskWorkflowUsage;
  metric: WorkflowUsageMetric;
  /** Adds token categories, child cost, waiting reasons and cost sources. */
  detailed?: boolean;
}) {
  const { t } = useTranslation();
  const { open, toggle } = useToggleSet();
  return (
    <>
      <ul className="space-y-1">
        {usage.steps.map((step) => (
          <StepRow
            key={step.key}
            step={step}
            usage={usage}
            metric={metric}
            open={open}
            toggle={toggle}
            detailed={detailed}
          />
        ))}
      </ul>
      {usage.unattributed && (
        <div
          className="flex items-baseline justify-between gap-3 text-sm"
          data-testid="workflow-usage-unattributed"
        >
          <span className="text-muted-foreground">{t("task:workflowUsage.unattributed")}</span>
          <span className="tabular-nums">{formatMetric(t, usage.unattributed, metric)}</span>
        </div>
      )}
    </>
  );
}
