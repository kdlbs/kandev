"use client";

import { useEffect, useMemo, useState } from "react";
import type { RecoverySummary } from "@/lib/types/http";
import {
  effectiveRecoveryStage,
  RECOVERY_NEXT_STEP_AFTER_MS,
  RECOVERY_SLOW_AFTER_MS,
  recoveryProgressSignature,
  recoveryProgressTimestampMs,
  type RecoverySessionLike,
} from "@/lib/session-recovery-flow";

const RECOVERY_PROGRESS_STORAGE_PREFIX = "kandev.recoveryProgress.";

type StoredAnchor = { signature: string; at: number };

function storageKey(taskId: string | undefined, sessionId: string | undefined): string {
  return `${RECOVERY_PROGRESS_STORAGE_PREFIX}${taskId ?? ""}:${sessionId ?? ""}`;
}

function readStoredAnchor(key: string, signature: string): number | null {
  if (typeof window === "undefined") return null;
  try {
    const raw = window.sessionStorage.getItem(key);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<StoredAnchor>;
    return parsed.signature === signature &&
      typeof parsed.at === "number" &&
      Number.isFinite(parsed.at)
      ? parsed.at
      : null;
  } catch {
    return null;
  }
}

function writeStoredAnchor(key: string, anchor: StoredAnchor | null) {
  if (typeof window === "undefined") return;
  try {
    if (anchor === null) window.sessionStorage.removeItem(key);
    else window.sessionStorage.setItem(key, JSON.stringify(anchor));
  } catch {
    // Storage can be unavailable in private or restricted contexts.
  }
}

function progressAnchor(input: {
  key: string;
  signature: string | null;
  serverAnchor: number | null;
  now: number;
}): number | null {
  if (!input.signature && input.serverAnchor === null) return null;
  if (input.serverAnchor !== null) return input.serverAnchor;
  return readStoredAnchor(input.key, input.signature ?? "") ?? input.now;
}

/**
 * Keeps recovery timing anchored to genuine progress and stable across polls,
 * tab switches and reloads. Only the presentation clock ticks here.
 */
export function useRecoveryProgressClock(
  session: RecoverySessionLike | null | undefined,
  summary: RecoverySummary | null | undefined,
) {
  const signature = recoveryProgressSignature(summary, session);
  const serverAnchor = recoveryProgressTimestampMs(summary?.last_progress_at);
  const key = storageKey(session?.task_id, session?.id);
  const [, setTick] = useState(0);
  const now = Date.now();
  const anchorMs = useMemo(
    () => progressAnchor({ key, signature, serverAnchor, now }),
    // The clock only re-evaluates when identity, progress or the tick changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps -- now is refreshed by the timer effect
    [key, signature, serverAnchor],
  );
  const stage = effectiveRecoveryStage(summary ?? null);
  const activeSignature = signature;

  useEffect(() => {
    if (!activeSignature) {
      writeStoredAnchor(key, null);
      return;
    }
    if (serverAnchor !== null) return;
    if (readStoredAnchor(key, activeSignature) === null && anchorMs !== null) {
      writeStoredAnchor(key, { signature: activeSignature, at: anchorMs });
    }
  }, [activeSignature, anchorMs, key, serverAnchor, stage]);

  useEffect(() => {
    if (!activeSignature || anchorMs === null) return;
    const elapsed = Math.max(0, Date.now() - anchorMs);
    let nextBoundary: number | null = null;
    if (elapsed < RECOVERY_SLOW_AFTER_MS) nextBoundary = RECOVERY_SLOW_AFTER_MS;
    else if (elapsed < RECOVERY_NEXT_STEP_AFTER_MS) nextBoundary = RECOVERY_NEXT_STEP_AFTER_MS;
    if (nextBoundary === null) return;
    const timer = window.setTimeout(
      () => setTick((tick) => tick + 1),
      Math.max(0, nextBoundary - elapsed),
    );
    return () => window.clearTimeout(timer);
  }, [activeSignature, anchorMs, now]);

  return { now, anchorMs };
}
