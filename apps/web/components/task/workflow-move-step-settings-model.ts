import type {
  WorkflowMoveEntryOptions,
  WorkflowMovePreviewModelValue,
  WorkflowMovePreviewToggle,
} from "@/lib/api/domains/kanban-api";

/**
 * One-off step settings drafted in the move options form. Each field holds
 * only the user's change; an empty or undefined value keeps the default.
 */
export type WorkflowMoveStepSettingsDraft = {
  agentProfileId: string;
  model: string;
  configOptions: Record<string, string>;
  sessionMode: string;
  planMode?: boolean;
  autoStart?: boolean;
  setAsOriginal: boolean;
  /**
   * The predicted model and options when the model was last changed. The
   * model picker owns `model` and `configOptions`, so values equal to this
   * baseline are dropped when the payload is built, not while editing.
   */
  modelBaseline?: WorkflowMovePreviewModelValue;
};

export const EMPTY_STEP_SETTINGS: WorkflowMoveStepSettingsDraft = {
  agentProfileId: "",
  model: "",
  configOptions: {},
  sessionMode: "",
  setAsOriginal: false,
};

/** The model and options that differ from the baseline. */
function modelChanges(draft: WorkflowMoveStepSettingsDraft) {
  return stepSettingsModelPatch(
    { model: draft.model.trim(), config_options: draft.configOptions },
    draft.modelBaseline,
  );
}

/** Reports whether the draft changes the recipient's model or options. */
export function stepSettingsChangesModel(draft: WorkflowMoveStepSettingsDraft): boolean {
  const { model, configOptions } = modelChanges(draft);
  return Boolean(model) || Object.keys(configOptions).length > 0;
}

/** Converts drafted step settings into entry-option fields, omitting defaults. */
export function stepSettingsPayload(
  draft: WorkflowMoveStepSettingsDraft,
): WorkflowMoveEntryOptions {
  const payload: WorkflowMoveEntryOptions = {};
  if (draft.agentProfileId) payload.agent_profile_id = draft.agentProfileId;
  const { model, configOptions } = modelChanges(draft);
  if (model) payload.model = model;
  if (Object.keys(configOptions).length > 0) payload.config_options = configOptions;
  if (draft.sessionMode) payload.session_mode = draft.sessionMode;
  if (draft.planMode !== undefined) payload.plan_mode = draft.planMode;
  if (draft.autoStart !== undefined) payload.auto_start = draft.autoStart;
  if (draft.setAsOriginal && stepSettingsChangesModel(draft)) payload.set_as_original = true;
  return payload;
}

/** Number of step settings that differ from the predicted defaults. */
export function stepSettingsOverrideCount(draft: WorkflowMoveStepSettingsDraft): number {
  const { set_as_original: _setAsOriginal, ...overrides } = stepSettingsPayload(draft);
  return Object.keys(overrides).length;
}

/** Draft value for an On/Off choice: choosing the known default clears it. */
export function stepSettingsToggleValue(
  next: boolean,
  fallback: WorkflowMovePreviewToggle | undefined,
): boolean | undefined {
  return fallback?.known && fallback.enabled === next ? undefined : next;
}

/** Keeps only the model and option values that differ from the defaults. */
export function stepSettingsModelPatch(
  next: { model?: string; config_options?: Record<string, string> },
  fallback: WorkflowMovePreviewModelValue | undefined,
): Pick<WorkflowMoveStepSettingsDraft, "model" | "configOptions"> {
  const defaultOptions = fallback?.config_options ?? {};
  const model = next.model && next.model !== fallback?.id ? next.model : "";
  const configOptions = Object.fromEntries(
    Object.entries(next.config_options ?? {}).filter(
      ([key, value]) => defaultOptions[key] !== value,
    ),
  );
  return { model, configOptions };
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
  return {
    agentProfileId,
    model: "",
    configOptions: {},
    sessionMode: "",
    setAsOriginal: false,
    modelBaseline: undefined,
  };
}
