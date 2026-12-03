import { fetchJson, type ApiRequestOptions } from "../client";
import { nativeDashboard, nativeHistory, nativeTasks } from "@/lib/control-ui/native-control";
import type { NativeDashboard, NativeHistory, NativeTaskList } from "@/lib/types/control-native";

export class NativeControlContractError extends Error {}

function checked<T>(value: unknown, check: (value: unknown) => value is T): T {
  if (!check(value)) {
    // i18n-exempt: transport diagnostic; rendered copy is localized.
    throw new NativeControlContractError("Unsupported native control projection");
  }
  return value;
}

const root = (id: string) => `/api/v1/office/workspaces/${encodeURIComponent(id)}`;

export async function readNativeDashboard(id: string, options?: ApiRequestOptions) {
  return checked(
    await fetchJson<unknown>(`${root(id)}/dashboard?view=control`, options),
    (v): v is NativeDashboard => nativeDashboard(v, id),
  );
}

/** One workspace's recorded events of the trailing 24 hours. */
export async function readNativeHistory(id: string, options?: ApiRequestOptions) {
  return checked(
    await fetchJson<unknown>(`${root(id)}/activity?view=control&window_hours=24`, options),
    (v): v is NativeHistory => nativeHistory(v, id),
  );
}

/** The server caps one page at this many rows; the list reports `truncated` beyond it. */
export const NATIVE_TASK_LIMIT = 500;

export async function readNativeTasks(
  id: string,
  filter: "all" | "waiting",
  options?: ApiRequestOptions,
) {
  const query = new URLSearchParams({ view: "control", filter, limit: String(NATIVE_TASK_LIMIT) });
  return checked(
    await fetchJson<unknown>(`${root(id)}/tasks?${query}`, options),
    (v): v is NativeTaskList => nativeTasks(v, id, filter),
  );
}
