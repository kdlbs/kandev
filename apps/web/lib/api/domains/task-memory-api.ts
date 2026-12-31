import { fetchJson, fetchJsonWithRetry, type ApiRequestOptions } from "../client";
import type {
  TaskMemorySettingsPatch,
  TaskMemorySettingsResponse,
} from "@/lib/types/system-task-memory";

const TASK_MEMORY_SETTINGS_PATH = "/api/v1/system/task-memory/settings";

/** Fetches the saved task memory settings and the current host state. */
export async function fetchTaskMemorySettings(
  options?: ApiRequestOptions,
): Promise<TaskMemorySettingsResponse> {
  return fetchJsonWithRetry<TaskMemorySettingsResponse>(TASK_MEMORY_SETTINGS_PATH, {
    ...options,
    cache: "no-store",
  });
}

/** Applies a partial task memory update, including immediate pause or resume. */
export async function updateTaskMemorySettings(
  payload: TaskMemorySettingsPatch,
  options?: ApiRequestOptions,
): Promise<TaskMemorySettingsResponse> {
  return fetchJson<TaskMemorySettingsResponse>(TASK_MEMORY_SETTINGS_PATH, {
    ...options,
    init: {
      ...(options?.init ?? {}),
      method: "PATCH",
      body: JSON.stringify(payload),
    },
  });
}
