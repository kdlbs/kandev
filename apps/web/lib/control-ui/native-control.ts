import type {
  NativeDashboard,
  NativeHistory,
  NativeTaskList,
  NativeWaitReason,
} from "@/lib/types/control-native";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";

export const nativeRecord = (v: unknown): v is Record<string, unknown> =>
  v !== null && typeof v === "object" && !Array.isArray(v);
const count = (v: unknown) => typeof v === "number" && Number.isSafeInteger(v) && v >= 0;
const texts = (v: Record<string, unknown>, keys: string[]) =>
  keys.every((key) => typeof v[key] === "string");
const time = (v: unknown) => (typeof v === "string" ? parseStrictRfc3339Timestamp(v) : null);
function nativeWindow(v: Record<string, unknown>, id: string) {
  const end = time(v.generated_at),
    start = time(v.since);
  return (
    v.workspace_id === id &&
    end !== null &&
    start !== null &&
    end - start === BigInt("86400000000000")
  );
}
export function nativeDashboard(v: unknown, id: string): v is NativeDashboard {
  if (
    !nativeRecord(v) ||
    !nativeWindow(v, id) ||
    v.basis !== "recorded_task_session_queue_transition_state" ||
    v.inference_state !== "unknown"
  )
    return false;
  return (
    [v.tasks, v.sessions].every((m) => nativeRecord(m) && Object.values(m).every(count)) &&
    [v.waiting_input_tasks, v.queued_messages, v.transitions_24h, v.completed_tasks_24h].every(
      count,
    ) &&
    (v.wip_waiting_tasks === undefined || count(v.wip_waiting_tasks)) &&
    (v.task_stages === undefined ||
      (Array.isArray(v.task_stages) &&
        v.task_stages.every(
          (row) =>
            nativeRecord(row) &&
            texts(row, ["state", "step_id", "step_name", "stage_type"]) &&
            count(row.count),
        )))
  );
}

const optionalTexts = (v: Record<string, unknown>, keys: string[]) =>
  keys.every((key) => v[key] === undefined || typeof v[key] === "string");

export function nativeHistory(v: unknown, id: string): v is NativeHistory {
  if (
    !nativeRecord(v) ||
    !nativeWindow(v, id) ||
    typeof v.coverage !== "string" ||
    typeof v.truncated !== "boolean" ||
    !nativeRecord(v.sources) ||
    !Array.isArray(v.events)
  )
    return false;
  const start = time(v.since)!,
    end = time(v.generated_at)!;
  const sources = Object.values(v.sources).every(
    (s) =>
      nativeRecord(s) &&
      ["known", "unavailable"].includes(String(s.state)) &&
      (s.total === null || count(s.total)) &&
      count(s.returned) &&
      typeof s.truncated === "boolean",
  );
  return (
    sources &&
    v.events.every((e) => {
      if (!nativeRecord(e) || !texts(e, ["id", "kind", "occurred_at"]) || !e.id) return false;
      const at = time(e.occurred_at);
      return (
        at !== null &&
        at >= start &&
        at <= end &&
        optionalTexts(e, ["task_id", "session_id", "title", "state"])
      );
    })
  );
}

const WAIT_REASONS: ReadonlySet<string> = new Set<NativeWaitReason>([
  "failed",
  "hold",
  "approval",
  "blocked",
  "wip_queue",
  "waiting_input",
  "queued_messages",
]);

export function nativeTasks(v: unknown, id: string, filter: string): v is NativeTaskList {
  if (
    !nativeRecord(v) ||
    v.kind !== "tasks" ||
    v.filter !== filter ||
    !count(v.total) ||
    !Array.isArray(v.tasks) ||
    v.tasks.length > Number(v.total) ||
    typeof v.truncated !== "boolean" ||
    time(v.generated_at) === null
  )
    return false;
  return v.tasks.every(
    (r) =>
      nativeRecord(r) &&
      r.workspace_id === id &&
      texts(r, [
        "task_id",
        "title",
        "state",
        "step_id",
        "step_name",
        "stage_type",
        "session_id",
        "session_state",
        "updated_at",
      ]) &&
      Boolean(r.task_id) &&
      time(r.updated_at) !== null &&
      count(r.running_sessions) &&
      (r.wait_reason === undefined || WAIT_REASONS.has(String(r.wait_reason))),
  );
}
