import type { WorkflowMoveEntryOptions } from "@/lib/api/domains/kanban-api";

/** "default" keeps the destination step's own setting for this entry. */
export type WorkflowMoveTriState = "default" | "on" | "off";

/** One-off step settings drafted in the move options form. */
export type WorkflowMoveStepSettingsDraft = {
  agentProfileId: string;
  model: string;
  configOptions: Record<string, string>;
  sessionMode: string;
  planMode: WorkflowMoveTriState;
  autoStart: WorkflowMoveTriState;
};

export const EMPTY_STEP_SETTINGS: WorkflowMoveStepSettingsDraft = {
  agentProfileId: "",
  model: "",
  configOptions: {},
  sessionMode: "",
  planMode: "default",
  autoStart: "default",
};

function triStateValue(value: WorkflowMoveTriState): boolean | undefined {
  if (value === "default") return undefined;
  return value === "on";
}

/** Converts drafted step settings into entry-option fields, omitting defaults. */
export function stepSettingsPayload(
  draft: WorkflowMoveStepSettingsDraft,
): WorkflowMoveEntryOptions {
  const payload: WorkflowMoveEntryOptions = {};
  if (draft.agentProfileId) payload.agent_profile_id = draft.agentProfileId;
  if (draft.model.trim()) payload.model = draft.model.trim();
  if (Object.keys(draft.configOptions).length > 0) payload.config_options = draft.configOptions;
  if (draft.sessionMode) payload.session_mode = draft.sessionMode;
  const planMode = triStateValue(draft.planMode);
  if (planMode !== undefined) payload.plan_mode = planMode;
  const autoStart = triStateValue(draft.autoStart);
  if (autoStart !== undefined) payload.auto_start = autoStart;
  return payload;
}

/** Number of step settings that differ from the destination step's defaults. */
export function stepSettingsOverrideCount(draft: WorkflowMoveStepSettingsDraft): number {
  return Object.keys(stepSettingsPayload(draft)).length;
}

type ProfileAgent = { id: string; agent_name: string; cli_passthrough?: boolean };

/**
 * Patch for choosing a recipient profile. Model, options, and mode belong to
 * one agent and do not apply to passthrough sessions, so they are cleared when
 * the recipient's agent changes or the new recipient uses passthrough.
 */
export function stepSettingsProfilePatch(
  profiles: ProfileAgent[],
  current: WorkflowMoveStepSettingsDraft,
  agentProfileId: string,
  stepDefaultProfileId: string | undefined,
): Partial<WorkflowMoveStepSettingsDraft> {
  const profileOf = (id: string) =>
    profiles.find((profile) => profile.id === (id || stepDefaultProfileId));
  const next = profileOf(agentProfileId);
  const keepsSettings =
    !next?.cli_passthrough && next?.agent_name === profileOf(current.agentProfileId)?.agent_name;
  if (keepsSettings) return { agentProfileId };
  return { agentProfileId, model: "", configOptions: {}, sessionMode: "" };
}
