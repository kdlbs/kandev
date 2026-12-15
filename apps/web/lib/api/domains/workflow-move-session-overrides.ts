import type { WorkflowMoveEntryOptions } from "./kanban-api";

const RESERVED_CONFIG_OPTION_KEYS = new Set(["model", "mode"]);

function normalizeMoveConfigOptions(
  options: Record<string, string> | undefined,
): Record<string, string> | undefined {
  const clean: Record<string, string> = {};
  for (const [rawKey, rawValue] of Object.entries(options ?? {})) {
    const key = rawKey.trim();
    const value = rawValue.trim();
    if (key && value && !RESERVED_CONFIG_OPTION_KEYS.has(key)) clean[key] = value;
  }
  return Object.keys(clean).length > 0 ? clean : undefined;
}

/** Mirrors the backend normalization of the human-only session overrides. */
export function normalizeWorkflowMoveSessionOverrides(
  options: WorkflowMoveEntryOptions,
): WorkflowMoveEntryOptions {
  const normalized: WorkflowMoveEntryOptions = {};
  const profile = options.agent_profile_id?.trim();
  if (profile) normalized.agent_profile_id = profile;
  const model = options.model?.trim();
  if (model) normalized.model = model;
  const configOptions = normalizeMoveConfigOptions(options.config_options);
  if (configOptions) normalized.config_options = configOptions;
  const sessionMode = options.session_mode?.trim();
  if (sessionMode) normalized.session_mode = sessionMode;
  if (typeof options.plan_mode === "boolean") normalized.plan_mode = options.plan_mode;
  if (typeof options.auto_start === "boolean") normalized.auto_start = options.auto_start;
  if (options.set_as_original === true && (normalized.model || normalized.config_options)) {
    normalized.set_as_original = true;
  }
  return normalized;
}
