"use client";

import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@kandev/ui/tooltip";
import type { QueuedMessage } from "@/lib/state/slices/session/types";
import { cn } from "@/lib/utils";
import { useTranslation } from "react-i18next";

export type WorkflowMessageMetadata = {
  origin?: string;
  workflow_wait_id?: string;
  workflow_wait_settlement_id?: string;
  workflow_wait_kind?: string;
  workflow_message?: boolean;
  workflow_auto_start?: boolean;
  workflow_step_id?: string;
  workflow_step_name?: string;
  workflow_step_color?: string;
};

export type WorkflowStepMessageInfo = {
  subscription?: boolean;
  waitKind?: string;
  stepId?: string;
  stepName?: string;
  stepColor?: string;
};

const FALLBACK_STEP_COLOR = "bg-neutral-400";
const WORKFLOW_STEP_COLOR_CLASSES = new Set([
  "bg-slate-500",
  "bg-red-500",
  "bg-orange-500",
  "bg-yellow-500",
  "bg-amber-500",
  "bg-green-500",
  "bg-emerald-500",
  "bg-cyan-500",
  "bg-blue-500",
  "bg-indigo-500",
  "bg-purple-500",
  "bg-violet-500",
  FALLBACK_STEP_COLOR,
]);

function safeStepColor(stepColor?: string): string {
  return stepColor && WORKFLOW_STEP_COLOR_CLASSES.has(stepColor) ? stepColor : FALLBACK_STEP_COLOR;
}

export function workflowMessageInfoFromMetadata(
  metadata: WorkflowMessageMetadata | null | undefined,
): WorkflowStepMessageInfo | null {
  if (metadata?.origin === "agent_subscription") return { subscription: true };
  const waitId = metadata?.workflow_wait_id;
  if (
    typeof waitId === "string" &&
    waitId.startsWith("wait_") &&
    waitId.length > 5 &&
    metadata?.workflow_wait_settlement_id === `settle_${waitId}`
  ) {
    return { waitKind: metadata.workflow_wait_kind ?? "" };
  }
  if (!metadata?.workflow_message && !metadata?.workflow_auto_start) return null;
  return {
    stepId: metadata.workflow_step_id,
    stepName: metadata.workflow_step_name,
    stepColor: metadata.workflow_step_color,
  };
}

export function workflowMessageInfoFromQueue(entry: QueuedMessage): WorkflowStepMessageInfo | null {
  const info = workflowMessageInfoFromMetadata(entry.metadata);
  if (
    info?.waitKind !== undefined &&
    (entry.queued_by !== "server" || entry.id !== `wfwait_wake_${entry.metadata?.workflow_wait_id}`)
  )
    return null;
  if (info) return info;
  return entry.queued_by === "workflow" || entry.queued_by === "workflow-auto-start" ? {} : null;
}

type WorkflowStepMessageBadgeProps = {
  workflow: WorkflowStepMessageInfo;
  size?: "xs" | "sm";
  tooltipI18nKey?: string;
};

export function WorkflowStepMessageBadge({
  workflow,
  size = "sm",
  tooltipI18nKey = "task:workflowStepMessageFrom",
}: WorkflowStepMessageBadgeProps) {
  const { t } = useTranslation();
  const label = workflow.stepName || "workflow step";
  const sizeClass =
    size === "xs" ? "gap-1 px-1.5 py-0.5 text-[10px]" : "gap-1.5 px-2.5 py-1 text-xs font-medium";
  const dotSize = size === "xs" ? "h-1.5 w-1.5" : "h-2 w-2";
  const stepColor = safeStepColor(workflow.stepColor);
  const plainLabelKey = workflowPlainLabelKey(workflow);
  if (plainLabelKey) {
    return (
      <span
        className={cn(
          "inline-flex max-w-full rounded-full bg-muted/60 text-muted-foreground whitespace-normal break-words",
          sizeClass,
        )}
        data-testid="workflow-message-badge"
      >
        {t(plainLabelKey)}
      </span>
    );
  }
  const badge = (
    <span
      className={cn(
        "inline-flex max-w-full items-center rounded-full bg-muted/60 text-muted-foreground",
        sizeClass,
      )}
      data-testid="workflow-message-badge"
      data-workflow-step-id={workflow.stepId}
    >
      <span
        className={cn("shrink-0 rounded-full", dotSize, stepColor)}
        data-testid="workflow-message-dot"
      />
      <span className="truncate">{t("task:workflowLabel", { label })}</span>
    </span>
  );

  return (
    <TooltipProvider delayDuration={300}>
      <Tooltip>
        <TooltipTrigger asChild>{badge}</TooltipTrigger>
        <TooltipContent>{t(tooltipI18nKey, { label })}</TooltipContent>
      </Tooltip>
    </TooltipProvider>
  );
}

function workflowPlainLabelKey(workflow: WorkflowStepMessageInfo) {
  if (workflow.subscription) return "task:subscriptionMessage";
  return workflow.waitKind === undefined ? null : waitLabelKey(workflow.waitKind);
}

function waitLabelKey(kind: string) {
  switch (kind) {
    case "ci":
      return "task:workflowWaitCI";
    case "process":
      return "task:workflowWaitProcess";
    case "reviewer_reply":
      return "task:workflowWaitReview";
    case "verification":
      return "task:workflowWaitVerification";
    default:
      return "task:workflowWait";
  }
}
