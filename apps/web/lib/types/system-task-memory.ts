export type TaskMemoryMode = "off" | "automatic" | "custom";
export type TaskMemoryState =
  | "off"
  | "active"
  | "paused"
  | "restart_required"
  | "inherited"
  | "unavailable";
export type TaskMemoryReason =
  | ""
  | "unsupported_platform"
  | "cgroup_v2_missing"
  | "user_manager_missing"
  | "linger_disabled"
  | "setup_failed";

export interface TaskMemorySettingsValue {
  mode: TaskMemoryMode;
  custom_gib: number;
  remote: boolean;
}

export interface TaskMemorySettingsPatch {
  mode?: TaskMemoryMode;
  custom_gib?: number;
  remote?: boolean;
  paused?: boolean;
}

export interface TaskMemorySettingsResponse {
  settings: TaskMemorySettingsValue;
  usable_bytes: number;
  automatic_bytes: number;
  effective_bytes: number | null;
  state: TaskMemoryState;
  reason: TaskMemoryReason;
  enable_command?: string;
  kill_count: number | null;
}
