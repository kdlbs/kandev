import type { TFunction } from "i18next";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import type { CommandWait } from "@/lib/types/http";

function isSubagentWork(work: WorkloadRunObservation): boolean {
  return work.kind === "subagent";
}

function waitForBackgroundJobs(
  wait: CommandWait,
  subagentIds: ReadonlySet<string>,
  workloads: readonly WorkloadRunObservation[],
  running: readonly WorkloadRunObservation[],
): CommandWait {
  if (subagentIds.size === 0) return wait;
  const liveIds = wait.live_work_ids ?? [];
  const finishedIds = wait.finished_work_ids ?? [];
  const unconfirmedIds = wait.unconfirmed_work_ids ?? [];
  const live = liveIds.filter((id) => !subagentIds.has(id));
  const finished = finishedIds.filter((id) => !subagentIds.has(id));
  const unconfirmed = unconfirmedIds.filter((id) => !subagentIds.has(id));
  const subagentFinished = finishedIds.filter((id) => subagentIds.has(id));
  const byId = new Map<string, WorkloadRunObservation>();
  for (const work of [...running, ...workloads]) {
    if (!byId.has(work.work_id)) byId.set(work.work_id, work);
  }
  let completed = 0;
  let failed = 0;
  let interrupted = 0;
  for (const id of subagentFinished) {
    const state = byId.get(id)?.state;
    if (state === "completed") completed++;
    else if (state === "failed") failed++;
    else interrupted++;
  }
  return {
    ...wait,
    active: Math.max(0, wait.active - (liveIds.length - live.length)),
    completed: Math.max(0, wait.completed - completed),
    failed: Math.max(0, wait.failed - failed),
    interrupted: Math.max(0, wait.interrupted - interrupted),
    ...(wait.live_work_ids ? { live_work_ids: live } : {}),
    ...(wait.finished_work_ids ? { finished_work_ids: finished } : {}),
    ...(wait.unconfirmed_work_ids ? { unconfirmed_work_ids: unconfirmed } : {}),
  };
}

export function summarizeBackgroundWork(
  running: WorkloadRunObservation[],
  workloads: WorkloadRunObservation[],
  wait: CommandWait | null | undefined,
  t: TFunction,
) {
  const subagentIds = new Set(
    [...running, ...workloads].filter(isSubagentWork).map((work) => work.work_id),
  );
  const backgroundRunning = running.filter((work) => !isSubagentWork(work));
  const backgroundWorkloads = workloads.filter((work) => !isSubagentWork(work));
  if (!wait) return { count: backgroundRunning.length, workloads: backgroundRunning };
  const backgroundWait = waitForBackgroundJobs(wait, subagentIds, workloads, running);
  const live = new Set(backgroundWait.live_work_ids);
  const finished = new Set(backgroundWait.finished_work_ids);
  const unconfirmed = new Set(backgroundWait.unconfirmed_work_ids);
  const otherRunning = backgroundRunning.filter(
    ({ work_id }) => !live.has(work_id) && !finished.has(work_id) && !unconfirmed.has(work_id),
  );
  const waitRows = backgroundWorkloads.filter(
    (work) =>
      (live.has(work.work_id) && work.state === "running") ||
      unconfirmed.has(work.work_id) ||
      (finished.has(work.work_id) &&
        ["completed", "failed", "interrupted", "ended"].includes(work.state)),
  );
  const count = backgroundWait.active + otherRunning.length;
  const outcome = backgroundWait.active ? undefined : outcomeLabel(backgroundWait, t);
  const label = outcome && count ? `${t("task:backgroundCount", { count })} · ${outcome}` : outcome;
  const safeRows = waitRows.map((work) =>
    work.title && work.title === work.command ? { ...work, title: "" } : work,
  );
  return { count, label, workloads: [...safeRows, ...otherRunning] };
}

export function outcomeLabel(wait: CommandWait, t: TFunction) {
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
