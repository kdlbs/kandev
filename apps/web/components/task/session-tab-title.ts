import {
  displayModelName,
  isModelConfigOption,
  usableConfigOptions,
  type DynamicConfigOption,
  type ModelSelectorOption,
} from "@/components/model-config-selector";
import type { AppState } from "@/lib/state/store";
import { buildSessionModelsState as buildPolicyAwareSessionModelsState } from "@/lib/state/slices/session-runtime/model-hydration";

type ResolveSessionTabTitleArgs = {
  customName?: string | null;
  agentLabel: string | null;
  activeModelId: string | null;
  currentModelId: string | null;
  snapshotModel: string | null;
  modelOptions: ModelSelectorOption[];
  configOptions: DynamicConfigOption[];
};

function optionName(option: DynamicConfigOption, value: string): string {
  return option.options?.find((item) => item.value === value)?.name ?? value;
}

function resolveModelTitle(
  args: ResolveSessionTabTitleArgs,
  modelId: string | null,
): string | null {
  if (!modelId) return null;

  const modelConfig = args.configOptions.find(isModelConfigOption);
  let modelLabel = displayModelName(args.modelOptions, modelId);
  if (modelConfig) {
    // Use caller-supplied modelId, not modelConfig.currentValue, so live
    // active/current model switches are reflected immediately in the tab title.
    modelLabel = optionName(modelConfig, modelId);
  }
  return modelLabel;
}

const separator = " · ";

function sessionPurpose(args: ResolveSessionTabTitleArgs, name: string, model: string) {
  const split = name.indexOf(separator);
  if (split <= 0) return name;
  const prefix = name.slice(0, split);
  const suffix = name.slice(split + separator.length);
  // A historical model can disappear from the provider's current catalog.
  const recognized =
    prefix === model ||
    prefix === "Opus 5.6" ||
    args.modelOptions.some((option) => option.name === prefix) ||
    args.configOptions.find(isModelConfigOption)?.options?.some((option) => option.name === prefix);
  return recognized && suffix.trim() ? suffix : name;
}

export function resolveSessionTabTitle(args: ResolveSessionTabTitleArgs): string | null {
  const modelConfig = args.configOptions.find(isModelConfigOption);
  const currentModelId = args.currentModelId || modelConfig?.currentValue || null;
  const model = resolveModelTitle(args, currentModelId || args.activeModelId);
  if (args.customName) {
    return model
      ? model + separator + sessionPurpose(args, args.customName, model)
      : args.customName;
  }
  return model ?? args.agentLabel ?? resolveModelTitle(args, args.snapshotModel);
}

function resolveAgentLabel(state: AppState, agentProfileId?: string): string | null {
  if (!agentProfileId) return null;
  const profile = state.agentProfiles.items.find((item) => item.id === agentProfileId);
  if (!profile) return null;
  const parts = profile.label.split(" \u2022 ");
  return parts[1] || parts[0] || profile.label;
}

function profileSnapshotModel(session: AppState["taskSessions"]["items"][string]): string | null {
  return typeof session?.agent_profile_snapshot?.model === "string"
    ? session.agent_profile_snapshot.model
    : null;
}

function persistedSessionModels(
  session: AppState["taskSessions"]["items"][string],
  sessionId: string,
) {
  return buildPolicyAwareSessionModelsState(session).sessionModels?.bySessionId[sessionId];
}

/** Live model state wins; metadata names the model until the session is opened. */
function sessionTitleArgs(
  state: AppState,
  session: AppState["taskSessions"]["items"][string],
  sessionId: string,
): ResolveSessionTabTitleArgs {
  const live = state.sessionModels.bySessionId[sessionId];
  const sessionModels = live ?? persistedSessionModels(session, sessionId);
  const activeModelId = state.activeModel.bySessionId[sessionId] || null;
  const reportedModelId = sessionModels?.currentModelId || null;

  return {
    customName: session.name ?? null,
    agentLabel: resolveAgentLabel(state, session.agent_profile_id),
    activeModelId,
    currentModelId: live ? reportedModelId : activeModelId || reportedModelId,
    snapshotModel: profileSnapshotModel(session),
    modelOptions:
      sessionModels?.models.map((model) => ({
        id: model.modelId,
        name: model.name,
        description: model.description,
        usageMultiplier: model.usageMultiplier,
      })) ?? [],
    configOptions: usableConfigOptions(sessionModels?.configOptions),
  };
}

/** Selects the same live label used by task session tabs for one loaded session. */
export function selectSessionTabTitle(
  state: AppState,
  sessionId: string,
  session = state.taskSessions.items[sessionId],
): string | null {
  return session ? resolveSessionTabTitle(sessionTitleArgs(state, session, sessionId)) : null;
}

/** The model the session is known to run, or null so callers can apply their own fallback. */
export function selectKnownModelTitle(
  state: AppState,
  sessionId: string,
  session = state.taskSessions.items[sessionId],
): string | null {
  if (!session) return null;
  return resolveSessionTabTitle({
    ...sessionTitleArgs(state, session, sessionId),
    customName: null,
    agentLabel: null,
    snapshotModel: null,
  });
}
