import type { ApiClient } from "./api-client";
import type {
  TaskMemorySettingsPatch,
  TaskMemorySettingsResponse,
  TaskMemorySettingsValue,
  TaskMemoryState,
} from "../../lib/types/system-task-memory";

export const TASK_MEMORY_SETTINGS_PATH = "/api/v1/system/task-memory/settings";
export const TASK_MEMORY_GIB = 1024 ** 3;

export async function requestTaskMemorySettings(
  apiClient: ApiClient,
  method: "GET" | "PATCH",
  patch?: TaskMemorySettingsPatch,
): Promise<TaskMemorySettingsResponse> {
  const response = await apiClient.rawRequest(method, TASK_MEMORY_SETTINGS_PATH, patch);
  if (!response.ok) {
    throw new Error(
      `${method} ${TASK_MEMORY_SETTINGS_PATH} failed (${response.status}): ${await response.text()}`,
    );
  }
  return response.json() as Promise<TaskMemorySettingsResponse>;
}

export async function restoreTaskMemorySettings(
  apiClient: ApiClient,
  baseline: TaskMemorySettingsValue,
): Promise<void> {
  const current = await requestTaskMemorySettings(apiClient, "GET");
  const patch: TaskMemorySettingsPatch = {};
  if (current.settings.mode !== baseline.mode) patch.mode = baseline.mode;
  if (
    (baseline.mode === "custom" || baseline.custom_gib > 0) &&
    current.settings.custom_gib !== baseline.custom_gib
  ) {
    patch.custom_gib = baseline.custom_gib;
  }
  if (current.settings.remote !== baseline.remote) patch.remote = baseline.remote;
  if (Object.keys(patch).length === 0) return;
  await requestTaskMemorySettings(apiClient, "PATCH", patch);
}

export type TaskMemoryResponseOverrides = {
  settings?: Partial<TaskMemorySettingsValue>;
  usable_bytes?: number;
  automatic_bytes?: number;
  effective_bytes?: number | null;
  state?: TaskMemoryState;
  reason?: TaskMemorySettingsResponse["reason"];
  enable_command?: string;
  kill_count?: number | null;
};

export function taskMemoryResponse(
  overrides: TaskMemoryResponseOverrides = {},
): TaskMemorySettingsResponse {
  const settings: TaskMemorySettingsValue = {
    mode: "off",
    custom_gib: 0,
    remote: false,
    ...overrides.settings,
  };
  const usable = overrides.usable_bytes ?? 22 * TASK_MEMORY_GIB;
  const automatic = overrides.automatic_bytes ?? 16.5 * TASK_MEMORY_GIB;
  const state = overrides.state ?? (settings.mode === "off" ? "off" : "active");
  let effective: number | null = overrides.effective_bytes ?? null;
  if (overrides.effective_bytes === undefined && state === "active") {
    effective = settings.mode === "custom" ? settings.custom_gib * TASK_MEMORY_GIB : automatic;
  }
  return {
    settings,
    usable_bytes: usable,
    automatic_bytes: automatic,
    effective_bytes: effective,
    state,
    reason: overrides.reason ?? "",
    ...(overrides.enable_command ? { enable_command: overrides.enable_command } : {}),
    kill_count: overrides.kill_count === undefined ? 3 : overrides.kill_count,
  };
}

export function formatTaskMemorySize(bytes: number): string {
  const gib = Math.round((bytes / TASK_MEMORY_GIB) * 10) / 10;
  return `${Number.isInteger(gib) ? gib : gib.toFixed(1)} GB`;
}
