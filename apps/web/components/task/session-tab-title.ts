import {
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

/**
 * Catalog name, then the model config option that lists the ID, then the ID.
 * The caller-supplied ID is used rather than modelConfig.currentValue, so live
 * model switches show in the tab title immediately.
 */
function resolveModelTitle(
  args: ResolveSessionTabTitleArgs,
  modelId: string | null,
): string | null {
  if (!modelId) return null;

  const catalogName = args.modelOptions.find((option) => option.id === modelId)?.name;
  if (catalogName) return catalogName;
  const modelConfig = args.configOptions.find(isModelConfigOption);
  return modelConfig?.options?.find((item) => item.value === modelId)?.name ?? modelId;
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

export function resolveSessionTabTitle(
  args: ResolveSessionTabTitleArgs,
  includeModelInName = true,
): string | null {
  const modelConfig = args.configOptions.find(isModelConfigOption);
  const currentModelId = args.currentModelId || modelConfig?.currentValue || null;
  const model = resolveModelTitle(args, currentModelId || args.activeModelId);
  if (args.customName) {
    if (!model) return args.customName;
    const purpose = sessionPurpose(args, args.customName, model);
    return includeModelInName ? model + separator + purpose : purpose;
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

export function persistedSessionModels(session: AppState["taskSessions"]["items"][string]) {
  return buildPolicyAwareSessionModelsState(session).sessionModels?.bySessionId[session.id];
}

/** Live model state wins; metadata names the model until the session is opened. */
function sessionTitleArgs(
  state: AppState,
  session: AppState["taskSessions"]["items"][string],
  sessionId: string,
): ResolveSessionTabTitleArgs {
  const live = state.sessionModels.bySessionId[sessionId];
  const sessionModels = live ?? persistedSessionModels(session);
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
  includeModelInName = true,
): string | null {
  return session
    ? resolveSessionTabTitle(sessionTitleArgs(state, session, sessionId), includeModelInName)
    : null;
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
