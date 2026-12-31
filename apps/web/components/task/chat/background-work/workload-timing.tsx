"use client";

import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  workloadDurationSeconds,
  workloadElapsedSeconds,
  workloadStartedAt,
} from "@/lib/background-work/timing";
import { isActiveWorkload } from "@/lib/background-work/workload-views";
import { formatDateTime } from "@/lib/i18n/formats";
import { formatPromptDuration } from "@/lib/turn-duration";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { cn } from "@/lib/utils";

function useWorkloadDurationFormatter(): (seconds: number) => string {
  const { t } = useTranslation();
  return (seconds) =>
    formatPromptDuration(seconds, {
      s: t("task:durationUnitSeconds"),
      m: t("task:durationUnitMinutes"),
      h: t("task:durationUnitHours"),
    });
}

export function WorkloadStartTime({ workload }: { workload: WorkloadRunObservation }) {
  const { t } = useTranslation();
  const startedAt = workloadStartedAt(workload);
  if (startedAt === null) return null;
  return (
    <time dateTime={new Date(startedAt).toISOString()} data-testid="background-work-started-at">
      {t("task:backgroundWorkStarted", { date: formatDateTime(startedAt) })}
    </time>
  );
}

// Owns the clock so that a tick does not re-render the job output.
function WorkloadElapsedTime({ workload }: { workload: WorkloadRunObservation }) {
  const { t } = useTranslation();
  const formatDuration = useWorkloadDurationFormatter();
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  const elapsed = workloadElapsedSeconds(workload, now);
  if (elapsed === null) return null;
  return (
    <span className="tabular-nums" data-testid="background-work-elapsed">
      {t("task:backgroundWorkElapsed", { duration: formatDuration(elapsed) })}
    </span>
  );
}

function WorkloadDuration({ workload }: { workload: WorkloadRunObservation }) {
  const { t } = useTranslation();
  const formatDuration = useWorkloadDurationFormatter();
  const duration = workloadDurationSeconds(workload);
  if (duration === null) return null;
  return (
    <span className="tabular-nums" data-testid="background-work-duration">
      {t("task:backgroundWorkDuration", { duration: formatDuration(duration) })}
    </span>
  );
}

export function WorkloadTiming({
  workload,
  className,
}: {
  workload: WorkloadRunObservation;
  className?: string;
}) {
  if (workloadStartedAt(workload) === null) return null;
  return (
    <div
      className={cn(
        "flex min-w-0 max-w-full flex-wrap gap-x-2 text-[11px] text-muted-foreground",
        className,
      )}
      data-testid="background-work-timing"
    >
      <WorkloadStartTime workload={workload} />
      {isActiveWorkload(workload) ? (
        <WorkloadElapsedTime workload={workload} />
      ) : (
        <WorkloadDuration workload={workload} />
      )}
    </div>
  );
}
