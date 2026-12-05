import { fetchJson, type ApiRequestOptions } from "../client";
import { nativeDashboard } from "@/lib/control-ui/native-control";
import type { NativeDashboard } from "@/lib/types/control-native";

export class NativeControlContractError extends Error {}

export async function readNativeDashboard(id: string, options?: ApiRequestOptions) {
  const value = await fetchJson<unknown>(
    `/api/v1/office/workspaces/${encodeURIComponent(id)}/dashboard?view=control`,
    options,
  );
  if (!nativeDashboard(value, id)) {
    // i18n-exempt: transport diagnostic; rendered copy is localized.
    throw new NativeControlContractError("Unsupported native control projection");
  }
  return value as NativeDashboard;
}

const waitingReasons = [
  "failed",
  "hold",
  "approval",
  "blocked",
  "wip_queue",
  "waiting_input",
  "queued_messages",
] as const;
type WaitingReason = (typeof waitingReasons)[number];
type WaitingTask = { task_id: string; title: string; wait_reason: WaitingReason };

function waitingTask(value: unknown): value is WaitingTask {
  if (typeof value !== "object" || !value) return false;
  const row = value as Partial<WaitingTask>;
  return (
    typeof row.task_id === "string" &&
    row.task_id.length > 0 &&
    typeof row.title === "string" &&
    waitingReasons.some((reason) => reason === row.wait_reason)
  );
}

export async function readNativeWaitingTasks(id: string, options?: ApiRequestOptions) {
  const response = await fetchJson<{ kind: string; filter: string; tasks: unknown }>(
    `/api/v1/office/workspaces/${encodeURIComponent(id)}/tasks?view=control&filter=waiting&limit=5`,
    options,
  );
  if (
    response?.kind !== "tasks" ||
    response.filter !== "waiting" ||
    !Array.isArray(response.tasks) ||
    !response.tasks.every(waitingTask)
  ) {
    // i18n-exempt: transport diagnostic; rendered copy is localized.
    throw new NativeControlContractError("Unsupported native waiting task projection");
  }
  return { tasks: response.tasks };
}
