import type { WakeupHoldProjection } from "@/lib/types/background-work";

export type { WakeupHoldProjection } from "@/lib/types/background-work";

type UnknownRecord = Record<string, unknown>;

function asRecord(value: unknown): UnknownRecord | null {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as UnknownRecord)
    : null;
}

function isWakeupHoldState(value: unknown): value is WakeupHoldProjection["state"] {
  return value === "arming" || value === "held" || value === "blocked";
}

function readBlockedWakeup(value: unknown): WakeupHoldProjection["blocked"] {
  const rawBlocked = asRecord(value);
  if (!rawBlocked) return undefined;

  const blocked: NonNullable<WakeupHoldProjection["blocked"]> = {};
  if (typeof rawBlocked.cause === "string") blocked.cause = rawBlocked.cause;
  if (typeof rawBlocked.title === "string") blocked.title = rawBlocked.title;
  if (typeof rawBlocked.exit_code === "number" || rawBlocked.exit_code === null) {
    blocked.exit_code = rawBlocked.exit_code;
  }
  if (typeof rawBlocked.first_tool_title === "string") {
    blocked.first_tool_title = rawBlocked.first_tool_title;
  }
  if (typeof rawBlocked.resumable === "boolean") blocked.resumable = rawBlocked.resumable;
  return blocked;
}

export function readWakeupHold(value: unknown): WakeupHoldProjection | null {
  const hold = asRecord(value);
  if (
    !hold ||
    typeof hold.revision !== "string" ||
    !hold.revision ||
    !isWakeupHoldState(hold.state)
  ) {
    return null;
  }
  const blocked = readBlockedWakeup(hold.blocked);
  return {
    revision: hold.revision,
    state: hold.state,
    resume_requested: hold.resume_requested === true,
    ...(blocked ? { blocked } : {}),
  };
}
