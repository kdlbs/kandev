import type {
  WorkflowMoveEntryOptions,
  WorkflowMovePreviewDefaults,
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
};

/** Patch that returns every control to its default, naming each optional field. */
export const STEP_SETTINGS_RESET: Partial<WorkflowMoveStepSettingsDraft> = {
  ...EMPTY_STEP_SETTINGS,
  planMode: undefined,
  autoStart: undefined,
  modelBaseline: undefined,
};

/** The model and options that differ from the baseline. */
function modelChanges(draft: WorkflowMoveStepSettingsDraft) {
  return stepSettingsModelPatch(
    { model: draft.model.trim(), config_options: draft.configOptions },
    draft.modelBaseline,
  );
}

/**
 * The model and options to send. A model or option override replaces the
 * step's whole session rule, so an option-only change also carries the
 * predicted model and its other options.
 */
function modelPayload(draft: WorkflowMoveStepSettingsDraft) {
  const changes = modelChanges(draft);
  const baseline = draft.modelBaseline;
  if (changes.model || Object.keys(changes.configOptions).length === 0 || !baseline?.id) {
    return changes;
  }
  return {
    model: baseline.id,
    configOptions: { ...baseline.config_options, ...changes.configOptions },
  };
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
  const { model, configOptions } = modelPayload(draft);
  if (model) payload.model = model;
  if (Object.keys(configOptions).length > 0) payload.config_options = configOptions;
  if (draft.sessionMode) payload.session_mode = draft.sessionMode;
  if (draft.planMode !== undefined) payload.plan_mode = draft.planMode;
  if (draft.autoStart !== undefined) payload.auto_start = draft.autoStart;
  return payload;
}

export type StepSettingsField = "profile" | "model" | "mode" | "planMode" | "autoStart";

/** Controls whose value differs from the default; a model and its options are one. */
export function stepSettingsChangedFields(
  draft: WorkflowMoveStepSettingsDraft,
): StepSettingsField[] {
  const changed: [StepSettingsField, boolean][] = [
    ["profile", Boolean(draft.agentProfileId)],
    ["model", stepSettingsChangesModel(draft)],
    ["mode", Boolean(draft.sessionMode)],
    ["planMode", draft.planMode !== undefined],
    ["autoStart", draft.autoStart !== undefined],
  ];
  return changed.filter(([, isChanged]) => isChanged).map(([field]) => field);
}

/** Number of step settings controls that differ from the predicted defaults. */
export function stepSettingsOverrideCount(draft: WorkflowMoveStepSettingsDraft): number {
  return stepSettingsChangedFields(draft).length;
}

/** Draft value for an On/Off choice: choosing the known default clears it. */
export function stepSettingsToggleValue(
  next: boolean,
  fallback: WorkflowMovePreviewToggle | undefined,
): boolean | undefined {
  return fallback?.known && fallback.enabled === next ? undefined : next;
}

/**
 * Patch that clears On/Off choices equal to their known default, or null when
 * none do. A default can change after the choice, for example when another
 * profile is chosen; a choice equal to the default is not an override.
 */
export function stepSettingsTogglesAtDefault(
  draft: WorkflowMoveStepSettingsDraft,
  defaults: Pick<WorkflowMovePreviewDefaults, "plan_mode" | "auto_start"> | undefined,
): Partial<WorkflowMoveStepSettingsDraft> | null {
  const patch: Partial<WorkflowMoveStepSettingsDraft> = {};
  const atDefault = (value: boolean | undefined, fallback?: WorkflowMovePreviewToggle) =>
    value !== undefined && stepSettingsToggleValue(value, fallback) === undefined;
  if (atDefault(draft.planMode, defaults?.plan_mode)) patch.planMode = undefined;
  if (atDefault(draft.autoStart, defaults?.auto_start)) patch.autoStart = undefined;
  return Object.keys(patch).length > 0 ? patch : null;
}

function sameModelValue(
  left: WorkflowMovePreviewModelValue,
  right: WorkflowMovePreviewModelValue,
): boolean {
  const leftOptions = left.config_options ?? {};
  const rightOptions = right.config_options ?? {};
  return (
    left.id === right.id &&
    Object.keys(leftOptions).length === Object.keys(rightOptions).length &&
    Object.entries(leftOptions).every(([key, value]) => rightOptions[key] === value)
  );
}

/**
 * Patch that rebases model, options, and mode on new defaults, or null when
 * the draft already matches them. Defaults change when another profile is
 * chosen. Only the user's differences from the old defaults are kept, and of
 * those only the ones the new defaults do not already use. Without a baseline
 * every drafted value is the user's own.
 */
export function stepSettingsRebased(
  draft: WorkflowMoveStepSettingsDraft,
  defaults: Pick<WorkflowMovePreviewDefaults, "model"> | undefined,
): Partial<WorkflowMoveStepSettingsDraft> | null {
  const next = defaults?.model.known ? defaults.model : undefined;
  if (!next) return null;
  const patch: Partial<WorkflowMoveStepSettingsDraft> = {};
  const baselineMoved = draft.modelBaseline
    ? !sameModelValue(draft.modelBaseline, next)
    : stepSettingsChangesModel(draft);
  if (baselineMoved) {
    const explicit = modelChanges(draft);
    const rebased = stepSettingsModelPatch(
      { model: explicit.model, config_options: explicit.configOptions },
      next,
    );
    patch.model = rebased.model;
    patch.configOptions = rebased.configOptions;
    patch.modelBaseline = next;
  }
  if (draft.sessionMode && next.mode && draft.sessionMode === next.mode) patch.sessionMode = "";
  return Object.keys(patch).length > 0 ? patch : null;
}

/**
 * Patch that keeps the draft relative to the current defaults, or null when
 * it already is: clears On/Off choices equal to their default, rebases model,
 * options, and mode, and drops a mode a first start cannot apply.
 */
export function stepSettingsReconcilePatch(
  draft: WorkflowMoveStepSettingsDraft,
  defaults: WorkflowMovePreviewDefaults | undefined,
  sessionless: boolean,
): Partial<WorkflowMoveStepSettingsDraft> | null {
  const patch = {
    ...stepSettingsTogglesAtDefault(draft, defaults),
    ...stepSettingsRebased(draft, defaults),
    ...(sessionless && draft.sessionMode ? { sessionMode: "" } : {}),
  };
  return Object.keys(patch).length > 0 ? patch : null;
}

/**
 * Reports whether changed step settings reflect the latest preview, so a
 * submit sends only real overrides. Unchanged settings and a form without a
 * preview need no wait.
 */
export function stepSettingsSettled(
  draft: WorkflowMoveStepSettingsDraft,
  context:
    | { defaults?: WorkflowMovePreviewDefaults; pending: boolean; sessionless?: boolean }
    | undefined,
): boolean {
  if (!context || stepSettingsOverrideCount(draft) === 0) return true;
  return (
    !context.pending &&
    !stepSettingsReconcilePatch(draft, context.defaults, Boolean(context.sessionless))
  );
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
    modelBaseline: undefined,
  };
}
