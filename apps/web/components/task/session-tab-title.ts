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

function persistedSessionModelsForNamedSession(
  session: AppState["taskSessions"]["items"][string],
  sessionId: string,
) {
  if (!session.name) return undefined;
  return buildPolicyAwareSessionModelsState(session).sessionModels?.bySessionId[sessionId];
}

/** Selects the same live label used by task session tabs for one loaded session. */
export function selectSessionTabTitle(
  state: AppState,
  sessionId: string,
  session = state.taskSessions.items[sessionId],
): string | null {
  if (!session) return null;

  const liveSessionModels = state.sessionModels.bySessionId[sessionId];
  const persistedSessionModels = persistedSessionModelsForNamedSession(session, sessionId);
  const sessionModels = liveSessionModels ?? persistedSessionModels;
  const activeModelId = state.activeModel.bySessionId[sessionId] || null;

  return resolveSessionTabTitle({
    customName: session.name ?? null,
    agentLabel: resolveAgentLabel(state, session.agent_profile_id),
    activeModelId,
    currentModelId: liveSessionModels
      ? liveSessionModels.currentModelId || null
      : activeModelId || persistedSessionModels?.currentModelId || null,
    snapshotModel: profileSnapshotModel(session),
    modelOptions:
      sessionModels?.models.map((model) => ({
        id: model.modelId,
        name: model.name,
        description: model.description,
        usageMultiplier: model.usageMultiplier,
      })) ?? [],
    configOptions: usableConfigOptions(sessionModels?.configOptions),
  });
}

/** Chat panels keep profile labels when unnamed while named sessions show live model labels. */
export function selectSessionPanelTitle(state: AppState, sessionId: string): string | null {
  const session = state.taskSessions.items[sessionId];
  return session?.name
    ? selectSessionTabTitle(state, sessionId)
    : resolveAgentLabel(state, session?.agent_profile_id);
}
