import type { TFunction } from "i18next";
import { formatCompactDuration, formatRelativeTime, formatTime } from "@/lib/i18n/formats";

const SESSION_STATE_LABEL_KEYS: Record<string, string> = {
  CREATED: "common:sessionStateCreated",
  STARTING: "common:sessionStateStarting",
  RUNNING: "common:sessionStateRunning",
  IDLE: "common:sessionStateIdle",
  WAITING_FOR_INPUT: "common:sessionStateWaitingForInput",
  COMPLETED: "common:sessionStateCompleted",
  FAILED: "common:sessionStateFailed",
  CANCELLED: "common:sessionStateCancelled",
};

/** Task states in the shared `common:taskState*` wording; an unknown state keeps its code. */
const TASK_STATE_LABEL_KEYS: Record<string, string> = {
  TODO: "common:taskStateTodo",
  CREATED: "common:taskStateCreated",
  SCHEDULING: "common:taskStateScheduling",
  IN_PROGRESS: "common:taskStateInProgress",
  REVIEW: "common:taskStateReview",
  WAITING_FOR_INPUT: "common:taskStateWaitingForInput",
  BLOCKED: "common:taskStateBlocked",
  COMPLETED: "common:taskStateCompleted",
  FAILED: "common:taskStateFailed",
  CANCELLED: "common:taskStateCancelled",
  NOT_STARTED: "common:taskStateNotStarted",
};

export function sessionStateLabel(t: TFunction, state: string | undefined): string {
  if (!state) return "";
  const key = SESSION_STATE_LABEL_KEYS[state];
  return key ? t(key) : state;
}

export function taskStateLabel(t: TFunction, state: string | undefined): string {
  if (!state) return "";
  const key = TASK_STATE_LABEL_KEYS[state.toUpperCase()];
  return key ? t(key) : state;
}

/** Elapsed time since an ISO timestamp as a compact duration, or "" when absent. */
export function durationSince(iso: string | undefined, now: number = Date.now()): string {
  if (!iso) return "";
  const at = new Date(iso).getTime();
  if (Number.isNaN(at)) return "";
  const minutes = Math.max(0, Math.floor((now - at) / 60_000));
  if (minutes < 60) return formatCompactDuration(minutes, "minute");
  if (minutes < 24 * 60) return formatCompactDuration(minutes / 60, "hour");
  return formatCompactDuration(minutes / (24 * 60), "day");
}

/** "12 minutes ago" in the active locale, or "" when absent. */
export function relativeTime(iso: string | undefined, now: number = Date.now()): string {
  if (!iso) return "";
  return formatRelativeTime(iso, now);
}

/**
 * When something happened as a fixed clock reading: today's `HH:mm`, and
 * `MM-DD HH:mm` for anything earlier. A list left open keeps reading true,
 * which a relative reading does not; the relative reading stays on hover.
 */
export function occurredTime(iso: string | undefined, now: number = Date.now()): string {
  if (!iso) return "";
  const at = new Date(iso);
  if (Number.isNaN(at.getTime())) return "";
  const today = new Date(now);
  const sameDay =
    at.getFullYear() === today.getFullYear() &&
    at.getMonth() === today.getMonth() &&
    at.getDate() === today.getDate();
  const clock = formatTime(at, { hour: "2-digit", minute: "2-digit", hourCycle: "h23" });
  if (sameDay) return clock;
  const month = String(at.getMonth() + 1).padStart(2, "0");
  const day = String(at.getDate()).padStart(2, "0");
  return `${month}-${day} ${clock}`;
}

export function shortId(id: string): string {
  return id.length > 8 ? id.slice(0, 8) : id;
}
