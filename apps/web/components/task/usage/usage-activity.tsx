"use client";

import { useTranslation } from "react-i18next";
import { IconPlayerPause } from "@tabler/icons-react";
import type { WorkflowUsageActivity } from "@/lib/types/workflow-usage";

const RUNNING_CLASS = "text-emerald-700 dark:text-emerald-400";
const WAITING_CLASS = "text-amber-700 dark:text-amber-400";

function PulseDot() {
  return (
    <span className="relative mx-0.5 flex size-2" aria-hidden="true">
      <span className="absolute inset-0 rounded-full bg-current opacity-40 motion-safe:animate-ping" />
      <span className="relative size-2 rounded-full bg-current" />
    </span>
  );
}

/** Says whether an agent runs or the task waits for the user. */
export function UsageActivity({ activity }: { activity?: WorkflowUsageActivity }) {
  const { t } = useTranslation();
  if (!activity) return null;
  const running = activity === "running";
  return (
    <span
      className={`flex min-w-0 items-center gap-1 text-[11px] ${running ? RUNNING_CLASS : WAITING_CLASS}`}
      data-testid="usage-activity"
      data-activity={activity}
    >
      {running ? <PulseDot /> : <IconPlayerPause className="size-3 shrink-0" aria-hidden="true" />}
      <span className="truncate">
        {t(running ? "task:workflowUsage.running" : "task:workflowUsage.waitingForYou")}
      </span>
    </span>
  );
}

/** Marks the step the task is in. */
export function CurrentStepMark({ activity }: { activity?: WorkflowUsageActivity }) {
  const { t } = useTranslation();
  if (activity === "running") {
    return (
      <span className={`flex shrink-0 items-center gap-1 text-[11px] ${RUNNING_CLASS}`}>
        <PulseDot />
        {t("task:workflowUsage.now")}
      </span>
    );
  }
  const waiting = activity === "waiting_for_user";
  return (
    <span className={`shrink-0 text-[11px] ${waiting ? WAITING_CLASS : "text-muted-foreground"}`}>
      {t(waiting ? "task:workflowUsage.nowPaused" : "task:workflowUsage.now")}
    </span>
  );
}
