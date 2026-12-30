import type { TFunction } from "i18next";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import type { CommandWait } from "@/lib/types/http";

export function summarizeBackgroundWork(
  running: WorkloadRunObservation[],
  workloads: WorkloadRunObservation[],
  wait: CommandWait | null | undefined,
  t: TFunction,
) {
  if (!wait) return { count: running.length, workloads: running };
  const live = new Set(wait.live_work_ids);
  const finished = new Set(wait.finished_work_ids);
  const unconfirmed = new Set(wait.unconfirmed_work_ids);
  const otherRunning = running.filter(
    ({ work_id }) => !live.has(work_id) && !finished.has(work_id) && !unconfirmed.has(work_id),
  );
  const waitRows = workloads.filter(
    (work) =>
      (live.has(work.work_id) && work.state === "running") ||
      unconfirmed.has(work.work_id) ||
      (finished.has(work.work_id) &&
        ["completed", "failed", "interrupted", "ended"].includes(work.state)),
  );
  const count = wait.active + otherRunning.length;
  const outcome = wait.active ? undefined : outcomeLabel(wait, t);
  const label = outcome && count ? `${t("task:backgroundCount", { count })} · ${outcome}` : outcome;
  const safeRows = waitRows.map((work) =>
    work.title && work.title === work.command ? { ...work, title: "" } : work,
  );
  return { count, label, workloads: [...safeRows, ...otherRunning] };
}

function outcomeLabel(wait: CommandWait, t: TFunction) {
  const count = wait.unconfirmed_work_ids?.length ?? 0;
  if (count) return t("task:commandWaitUnconfirmedCount", { count });
  if (wait.failed) return t("task:commandWaitFailedCount", { count: wait.failed });
  if (wait.interrupted) return t("task:commandWaitInterruptedCount", { count: wait.interrupted });
  if (wait.completed) return t("task:commandWaitFinishedCount", { count: wait.completed });
}

export function commandWaitFooter(wait: CommandWait, t: TFunction) {
  switch (wait.phase) {
    case "live":
      return t("task:commandWaitContinues", { count: wait.active });
    case "awaiting":
      return t("task:commandWaitContinuePending");
    case "inspect":
      return t("task:commandWaitSendToContinue");
    case "lost":
      return t("task:commandWaitCheckingAgain");
    case "unknown":
      return t("task:commandWaitCheckBeforeSending", {
        count: wait.unconfirmed_work_ids?.length ?? 0,
      });
  }
}
