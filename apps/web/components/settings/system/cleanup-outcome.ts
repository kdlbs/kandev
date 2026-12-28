import type { CleanupRunView } from "@/lib/types/database-cleanup";
import { formatBytes } from "@/lib/utils/format-bytes";

export type CleanupOutcomeAction = "cancel" | "retry" | "retry_shrink" | null;

export type CleanupOutcomeLine = {
  key: string;
  values?: Record<string, string | number>;
  tone: "running" | "success" | "warning";
  action: CleanupOutcomeAction;
  step?: { current: number; total: number };
};

const PREFIX = "system:databaseCleanup.outcome.";

const PHASE_KEYS: Record<string, string> = {
  backing_up: "system:databaseCleanup.run.phaseBackingUp",
  verifying_backup: "system:databaseCleanup.run.phaseVerifyingBackup",
  removing: "system:databaseCleanup.run.phaseRemoving",
  finalizing: "system:databaseCleanup.run.phaseFinalizing",
  shrinking: "system:databaseCleanup.run.phaseShrinking",
};

function runningStep(run: CleanupRunView) {
  const backup = run.backup?.choice !== "skip";
  const shrink = run.shrink?.requested === true;
  const total = 1 + Number(backup) + Number(shrink);
  if (run.phase === "shrinking") return { current: total, total };
  if (run.phase === "removing" || run.phase === "finalizing") {
    return { current: 1 + Number(backup), total };
  }
  return { current: 1, total };
}

function runningLine(run: CleanupRunView): CleanupOutcomeLine {
  return {
    key: PHASE_KEYS[run.phase] ?? "system:databaseCleanup.run.phasePreparing",
    tone: "running",
    action: run.phase === "shrinking" || run.cancel_allowed === false ? null : "cancel",
    step: runningStep(run),
  };
}

function line(
  name: string,
  tone: CleanupOutcomeLine["tone"],
  action: CleanupOutcomeAction,
  values?: CleanupOutcomeLine["values"],
): CleanupOutcomeLine {
  return { key: PREFIX + name, tone, action, ...(values ? { values } : {}) };
}

function shrinkFailedLine(run: CleanupRunView, size: string): CleanupOutcomeLine {
  const name = run.shrink?.error === "insufficient_space" ? "shrinkNoSpace" : "shrinkFailed";
  return line(name, "warning", run.stale ? null : "retry_shrink", { size });
}

function succeededLine(run: CleanupRunView, size: string): CleanupOutcomeLine {
  const missing = run.backup?.unavailable_turns ?? 0;
  if (missing > 0) return line("removedMissingHistory", "success", null, { size, count: missing });
  if (run.shrink?.state === "succeeded" && run.shrink.size_after !== undefined) {
    const after = formatBytes(run.shrink.size_after);
    return line("removedShrunk", "success", null, { size, after });
  }
  return line("removed", "success", null, { size });
}

function backupFailed(run: CleanupRunView): boolean {
  return run.phase === "backup_failed" || run.backup?.state === "failed";
}

function unfinishedLine(run: CleanupRunView, size: string): CleanupOutcomeLine {
  // Only a run with no applied rows may claim that nothing was removed.
  if ((run.applied_rows ?? 0) > 0) return line("stopped", "warning", "retry", { size });
  if (run.state === "cancelled") return line("cancelled", "warning", "retry");
  const code = run.error;
  if (code === "capacity_unknown") return line("capacityUnknown", "warning", "retry");
  if (backupFailed(run)) {
    const name = code === "insufficient_space" ? "backupNoSpace" : "backupFailed";
    return line(name, "warning", "retry");
  }
  return line("cleanupFailed", "warning", "retry");
}

/** One sentence naming what a run did, with at most one next step. */
export function cleanupOutcomeLine(run: CleanupRunView): CleanupOutcomeLine {
  if (run.state === "running") return runningLine(run);
  const size = formatBytes(run.removed_bytes ?? 0);
  if (
    run.shrink?.requested &&
    run.shrink.state === "failed" &&
    run.cleanup?.state === "succeeded"
  ) {
    return shrinkFailedLine(run, size);
  }
  if (run.state === "succeeded") return succeededLine(run, size);
  return unfinishedLine(run, size);
}
