"use client";

import { memo, useCallback, useMemo, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { t } from "@/lib/i18n";
import { ModeSelector } from "./mode-selector";
import { AgentLogo } from "@/components/agent-logo";
import { resolveModelSelectorAgentName } from "./model-selector-provider";

import {
  configOptionToModelOptions,
  isModelConfigOption,
  ModelConfigSelector,
  triggerLabelText,
  type ModelSelectorOption,
  type SelectConfigOption,
  usableConfigOptions,
} from "@/components/model-config-selector";
import { useAppStore } from "@/components/state-provider";
import { createDebugLogger, isDebug } from "@/lib/debug/log";
import { useAvailableAgents } from "@/hooks/domains/settings/use-available-agents";
import { useSettingsData } from "@/hooks/domains/settings/use-settings-data";
import { useCandidateModelOptions } from "@/hooks/domains/settings/use-candidate-model-options";
import {
  useModelChangeHandlers,
  type SessionModelsEntry,
} from "@/components/task/model-selector-change-handlers";
import { usePickerConfigurationFeedback } from "@/components/task/session-configuration-feedback";
import type { Agent, AgentProfile, AvailableAgent, TaskSession } from "@/lib/types/http";
import type { SessionModelEntry } from "@/lib/state/slices/session-runtime/types";

type ModelSelectorProps = {
  sessionId: string | null;
  triggerClassName?: string;
  showAgentIcon?: boolean;
  includePhoneMode?: boolean;
  renderPhoneControls?: (
    model: ReactNode,
    renderMode?: (close: () => void) => ReactNode,
  ) => ReactNode;
};

function shouldHideModelSelector(input: {
  sessionId: string | null;
  configHydrated: boolean;
  currentModel: string | null;
  modelConfig: SelectConfigOption | undefined;
  restoredModelUnknown: boolean;
  modelOptionsCount: number;
}): boolean {
  if (!input.sessionId || !input.configHydrated) return true;
  const restoredOptionsAvailable = input.restoredModelUnknown && input.modelOptionsCount > 0;
  return !input.currentModel && !input.modelConfig && !restoredOptionsAvailable;
}

const debug = createDebugLogger("model-selector:gate");

function useModelProviderIcon(agentName: string | null) {
  return useMemo(
    () =>
      agentName ? (
        <span aria-hidden="true" className="flex shrink-0" data-testid="model-provider-icon">
          <AgentLogo agentName={agentName} size={14} className="size-3.5 shrink-0" />
        </span>
      ) : undefined,
    [agentName],
  );
}

function debugModelSelectorRender(input: {
  sessionId: string | null;
  configHydrated: boolean;
  currentModel: string | null;
  hasModelConfig: boolean;
  modelOptionsLen: number;
  configOptionIds: string[];
  rawConfigOptionIds: string[];
  requiredKeys: string[];
  willHide: boolean;
}) {
  if (isDebug()) debug("render", input);
}

function configValueKeys(value: unknown): string[] {
  if (!value || typeof value !== "object" || Array.isArray(value)) return [];
  return Object.entries(value)
    .filter((entry): entry is [string, string] => typeof entry[1] === "string" && !!entry[1])
    .map(([key]) => key);
}

function configValue(value: unknown, key: string): string | undefined {
  if (!value || typeof value !== "object" || Array.isArray(value)) return undefined;
  const candidate = (value as Record<string, unknown>)[key];
  return typeof candidate === "string" && candidate ? candidate : undefined;
}

const MODEL_CONFIG_KEY = "model";
// "agent" identifies which agent runs the session. Legacy snapshots can record
// it as an identity or the stale value "default", but provider-defined agent
// options remain required when the provider advertises them.
const AGENT_CONFIG_KEY = "agent";
const LEGACY_AGENT_CONFIG_VALUE = "default";

function isLegacyAgentConfig(session: TaskSession | null, agents: Agent[]): boolean {
  if (!session) return false;
  const snapshot = session.agent_profile_snapshot;
  const profile = agents
    .flatMap((agent) => agent.profiles)
    .find((item) => item.id === session.agent_profile_id);
  const identityValues = new Set(
    [
      configValue(snapshot, "agent_id"),
      configValue(snapshot, "agent_name"),
      profile?.agentId,
      profile?.agentDisplayName,
    ].filter((value): value is string => !!value),
  );
  const optionSources = [
    snapshot?.config_options,
    profile?.configOptions,
    (session.metadata?.runtime_config as Record<string, unknown> | undefined)?.config_options,
    (session.metadata?.runtime_config_overrides as Record<string, unknown> | undefined)
      ?.config_options,
  ];
  return optionSources.some((source) => {
    const value = configValue(source, AGENT_CONFIG_KEY);
    return value === LEGACY_AGENT_CONFIG_VALUE || (!!value && identityValues.has(value));
  });
}

// profileRequiredConfigKeys returns keys the current agent profile itself
// declares (snapshot + matched profile). These stay required even when the
// running agent has not advertised them, because the profile chose them.
function profileRequiredConfigKeys(session: TaskSession, agents: Agent[]): Set<string> {
  const keys = new Set(configValueKeys(session.agent_profile_snapshot?.config_options));
  for (const agent of agents) {
    const profile = agent.profiles.find((item) => item.id === session.agent_profile_id);
    for (const key of Object.keys(profile?.configOptions ?? {})) keys.add(key);
  }
  return keys;
}

// persistedRuntimeConfigKeys returns keys recorded only in the session's
// persisted runtime metadata. A prior agent type may have written keys the
// current agent never advertises; these must not block the selector.
function persistedRuntimeConfigKeys(session: TaskSession): Set<string> {
  const keys = new Set<string>();
  for (const value of [
    session.metadata?.runtime_config,
    session.metadata?.runtime_config_overrides,
  ]) {
    if (!value || typeof value !== "object") continue;
    for (const key of configValueKeys((value as Record<string, unknown>).config_options)) {
      keys.add(key);
    }
  }
  return keys;
}

export function requiredConfigKeys(session: TaskSession | null, agents: Agent[]): string[] {
  if (!session) return [];
  const keys = profileRequiredConfigKeys(session, agents);
  for (const key of persistedRuntimeConfigKeys(session)) keys.add(key);
  return [...keys];
}

// hasUsableAdvertisedCatalog reports whether the session entry carries enough
// provider-advertised model information to render the selector: at least one
// raw config option plus a flat model choice or a usable model-shaped select
// option (including category aliases).
function hasUsableAdvertisedCatalog(sessionModelsData: SessionModelsEntry): boolean {
  if (sessionModelsData.configOptions.length === 0) return false;
  if (sessionModelsData.models.length > 0) return true;
  return usableConfigOptions(sessionModelsData.configOptions).some(isModelConfigOption);
}

export function hasCompleteDynamicConfig(
  session: TaskSession | null,
  sessionModelsData: SessionModelsEntry | undefined,
  agents: Agent[],
): boolean {
  const required = requiredConfigKeys(session, agents);
  if (required.length === 0) return true;
  if (!session || !sessionModelsData) return false;
  const available = new Set(sessionModelsData.configOptions.map((option) => option.id));
  // Flat-model-list agents (e.g. claude-opus) expose their models via the ACP
  // top-level `models` list and switch with session/set_model rather than a
  // SessionConfigOption(category="model"). For those the persisted runtime
  // config still records a "model" key, but it will never appear in
  // configOptions. Treat that key as satisfied when the session has a flat model
  // list — the selector renders fine from it.
  const hasFlatModelList = !!sessionModelsData.models.length;
  const catalogSettled = sessionModelsData.configOptionsSettled === true;
  const hasLegacyAgentConfig = catalogSettled && isLegacyAgentConfig(session, agents);
  // A settled catalog is authoritative for which non-agent config keys apply
  // to the selected model.
  const isUnadvertisedSettledKey = (key: string): boolean =>
    key !== AGENT_CONFIG_KEY && catalogSettled && !available.has(key);
  // Historical runtime keys can survive a move to an agent that never
  // advertises them. A usable advertised catalog is authoritative for the
  // controls it offers, so ignore only keys no profile source still requires.
  const runtimeOnlyKeys = persistedRuntimeConfigKeys(session);
  const profileKeys = profileRequiredConfigKeys(session, agents);
  const hasUsableCatalog = hasUsableAdvertisedCatalog(sessionModelsData);
  const isIgnorableHistoricalKey = (key: string): boolean =>
    key !== AGENT_CONFIG_KEY &&
    hasUsableCatalog &&
    runtimeOnlyKeys.has(key) &&
    !profileKeys.has(key);
  return required.every(
    (key) =>
      available.has(key) ||
      (key === AGENT_CONFIG_KEY && hasLegacyAgentConfig) ||
      (key === MODEL_CONFIG_KEY && hasFlatModelList) ||
      isUnadvertisedSettledKey(key) ||
      isIgnorableHistoricalKey(key),
  );
}

function resolveSessionState(
  sessionId: string | null,
  taskSessions: Record<string, TaskSession>,
  activeModels: Record<string, string>,
  sessionModelsData: SessionModelsEntry | undefined,
) {
  if (!sessionId) {
    return { session: null, activeModel: null, sessionModelsData: undefined };
  }
  return {
    session: taskSessions[sessionId] ?? null,
    activeModel: activeModels[sessionId] || null,
    sessionModelsData,
  };
}

function resolveSnapshotModel(snapshot: unknown): string | null {
  if (!snapshot || typeof snapshot !== "object") return null;
  const model = (snapshot as Record<string, unknown>).model;
  return typeof model === "string" && model ? model : null;
}

function resolveStaticModels(
  agents: Agent[],
  profileId: string | null | undefined,
  availableAgents: AvailableAgent[],
): ModelSelectorOption[] {
  if (!profileId) return [];
  for (const agent of agents) {
    const profile = agent.profiles.find((p: AgentProfile) => p.id === profileId);
    if (!profile) continue;
    const available = availableAgents.find((a: AvailableAgent) => a.name === agent.name);
    const models = available?.model_config?.available_models ?? [];
    return models.map((m) => ({
      ...m,
      description: m.id !== m.name ? m.id : undefined,
    }));
  }
  return [];
}

function sessionModelsToOptions(models: SessionModelEntry[]): ModelSelectorOption[] {
  return models.map((m) => ({
    id: m.modelId,
    name: m.name,
    description: m.description,
    usageMultiplier: m.usageMultiplier,
  }));
}

// annotateFallbackOptions marks the fallback model so the user sees the
// session is not on the configured start model. It returns NEW option objects
// (never mutating the input or shared store state) and reuses the same
// translated suffix as the trigger label so the option and trigger cannot
// disagree. Returns the same array when no fallback note is active.
export function annotateFallbackOptions(
  options: ModelSelectorOption[],
  fallbackModel: string | undefined,
): ModelSelectorOption[] {
  if (!fallbackModel) return options;
  const suffix = t("settings:modelFallbackSuffix");
  return options.map((option) =>
    option.id === fallbackModel && !option.name.endsWith(suffix)
      ? { ...option, name: `${option.name} ${suffix}` }
      : option,
  );
}

export function buildModelOptions(
  availableModels: ModelSelectorOption[],
  currentModel: string | null,
): ModelSelectorOption[] {
  const options = [...availableModels];
  if (currentModel && !options.some((m) => m.id === currentModel)) {
    // The configured/active model is no longer advertised ("gone"). Keep it
    // visible but greyed out so the user is asked to pick a replacement —
    // never silently drop it.
    options.unshift({
      id: currentModel,
      name: currentModel,
      disabled: true,
      disabledReason: t("settings:startModelUnavailable"),
    });
  }
  return options;
}

function resolveProfileModel(profileId: string | null | undefined, agents: Agent[]): string | null {
  if (!profileId) return null;
  for (const agent of agents) {
    const profile = agent.profiles.find((p: AgentProfile) => p.id === profileId);
    if (profile?.model) return profile.model;
  }
  return null;
}

export function resolveCurrentModel(
  activeModel: string | null,
  acpCurrentModel: string | null,
  snapshotModel: string | null,
  profileModel: string | null,
  settingsPolicy?: "provider_restored",
): string | null {
  if (settingsPolicy === "provider_restored") {
    return acpCurrentModel;
  }
  return activeModel || acpCurrentModel || snapshotModel || profileModel;
}

function resolveAvailableModels({
  modelConfig,
  usingAcpModels,
  sessionModels,
  settingsAgents,
  profileId,
  availableAgents,
}: {
  modelConfig: SelectConfigOption | undefined;
  usingAcpModels: boolean;
  sessionModels: SessionModelEntry[];
  settingsAgents: Agent[];
  profileId: string | null | undefined;
  availableAgents: AvailableAgent[];
}): ModelSelectorOption[] {
  if (modelConfig) return configOptionToModelOptions(modelConfig);
  if (usingAcpModels) return sessionModelsToOptions(sessionModels);
  return resolveStaticModels(settingsAgents, profileId, availableAgents);
}

// resolveModelSelectorInputs derives the model list, config options and
// current model from store state, independent of the hook lifecycle.
function resolveModelSelectorInputs({
  session,
  sessionModelsData,
  activeModel,
  settingsAgents,
  availableAgents,
  profileModel,
}: {
  session: TaskSession | null;
  sessionModelsData: SessionModelsEntry | undefined;
  activeModel: string | null;
  settingsAgents: Agent[];
  availableAgents: AvailableAgent[];
  profileModel: string | null;
}) {
  const usingAcpModels = !!sessionModelsData?.models?.length;
  const configOptions = usableConfigOptions(sessionModelsData?.configOptions);
  const modelConfig = configOptions.find(isModelConfigOption);
  const availableModels = resolveAvailableModels({
    modelConfig,
    usingAcpModels,
    sessionModels: sessionModelsData?.models ?? [],
    settingsAgents,
    profileId: session?.agent_profile_id,
    availableAgents,
  });
  const currentModel =
    sessionModelsData?.settingsPolicy !== "provider_restored" &&
    sessionModelsData?.savedModelPreferenceId
      ? sessionModelsData.savedModelPreferenceId
      : resolveCurrentModel(
          activeModel,
          sessionModelsData?.currentModelId || null,
          resolveSnapshotModel(session?.agent_profile_snapshot),
          profileModel,
          sessionModelsData?.settingsPolicy,
        );
  return { configOptions, currentModel, availableModels };
}

/** Read-only model summary shared with the mobile session list. */
function resolveSessionSummaryModel(
  session: TaskSession,
  activeModel: string | null | undefined,
  sessionModelsData: SessionModelsEntry | undefined,
): string | null {
  if (
    sessionModelsData?.settingsPolicy !== "provider_restored" &&
    sessionModelsData?.savedModelPreferenceId
  ) {
    return sessionModelsData.savedModelPreferenceId;
  }
  return resolveCurrentModel(
    activeModel ?? null,
    sessionModelsData?.currentModelId || null,
    resolveSnapshotModel(session.agent_profile_snapshot),
    null,
    sessionModelsData?.settingsPolicy,
  );
}

function resolveSessionSummaryOptions(
  modelConfig: SelectConfigOption | undefined,
  sessionModelsData: SessionModelsEntry | undefined,
  currentModel: string,
): ModelSelectorOption[] {
  if (modelConfig) return configOptionToModelOptions(modelConfig);
  if (sessionModelsData?.models.length) return sessionModelsToOptions(sessionModelsData.models);
  return [{ id: currentModel, name: currentModel }];
}

export function resolveSessionModelSummary(
  session: TaskSession,
  activeModel: string | null | undefined,
  sessionModelsData: SessionModelsEntry | undefined,
  profiles: ReadonlyArray<{ id: string; agent_id: string; agent_name: string }>,
): string | null {
  const configOptions = usableConfigOptions(sessionModelsData?.configOptions);
  const modelConfig = configOptions.find(isModelConfigOption);
  const currentModel = resolveSessionSummaryModel(session, activeModel, sessionModelsData);
  if (!currentModel) {
    return sessionModelsData?.settingsPolicy === "provider_restored" && sessionModelsData
      ? t("common:unknown")
      : null;
  }
  const availableModels = resolveSessionSummaryOptions(
    modelConfig,
    sessionModelsData,
    currentModel,
  );
  const modelOptions = annotateFallbackOptions(
    buildModelOptions(availableModels, currentModel),
    sessionModelsData?.fallbackModel,
  );
  const agentName = resolveModelSelectorAgentName(session, profiles);
  const currentModelSuffix = sessionModelsData?.fallbackModel
    ? ` ${t("settings:modelFallbackSuffix")}`
    : undefined;
  return triggerLabelText(modelOptions, currentModel, configOptions, {
    agentName,
    currentModelSuffix,
  });
}

/** Resolves available models, config options and current model from store state. */
function useModelSelectorState(
  sessionId: string | null,
  feedback: ReturnType<typeof usePickerConfigurationFeedback>,
) {
  useSettingsData(true);

  const settingsAgents = useAppStore((state) => state.settingsAgents.items);
  const taskSessions = useAppStore((state) => state.taskSessions.items);
  const activeModels = useAppStore((state) => state.activeModel.bySessionId);
  const { items: availableAgents } = useAvailableAgents();
  const selectedSessionModels = useAppStore((state) =>
    sessionId ? state.sessionModels.bySessionId[sessionId] : undefined,
  );
  const { session, activeModel, sessionModelsData } = resolveSessionState(
    sessionId,
    taskSessions,
    activeModels,
    selectedSessionModels,
  );
  const profileModel = useMemo(
    () => resolveProfileModel(session?.agent_profile_id, settingsAgents as Agent[]),
    [session?.agent_profile_id, settingsAgents],
  );

  const { configOptions, currentModel, availableModels } = resolveModelSelectorInputs({
    session,
    sessionModelsData,
    activeModel,
    settingsAgents: settingsAgents as Agent[],
    availableAgents,
    profileModel,
  });
  const modelOptions = useMemo(
    () =>
      annotateFallbackOptions(
        buildModelOptions(availableModels, currentModel),
        sessionModelsData?.fallbackModel,
      ),
    [availableModels, currentModel, sessionModelsData?.fallbackModel],
  );
  const restoredModelUnknown =
    sessionModelsData?.settingsPolicy === "provider_restored" && !currentModel;

  const { handleModelChange, handleConfigChange, handleConfigurationApply } =
    useModelChangeHandlers(configOptions, sessionModelsData, feedback);

  return {
    currentModel,
    modelOptions,
    configOptions,
    fallbackModel: sessionModelsData?.fallbackModel ?? null,
    configHydrated: hasCompleteDynamicConfig(session, sessionModelsData, settingsAgents as Agent[]),
    requiredKeys: requiredConfigKeys(session, settingsAgents as Agent[]),
    rawConfigOptionIds: (sessionModelsData?.configOptions ?? []).map((o) => o.id),
    restoredModelUnknown,
    handleModelChange,
    handleConfigChange,
    handleConfigurationApply,
  };
}

function useModelSelectorActionHandlers(
  sessionId: string | null,
  actions: Pick<
    ReturnType<typeof useModelSelectorState>,
    "handleModelChange" | "handleConfigChange" | "handleConfigurationApply"
  >,
) {
  const onModelChange = useCallback(
    (value: string) => {
      if (sessionId) actions.handleModelChange(sessionId, value);
    },
    [actions.handleModelChange, sessionId],
  );
  const onConfigChange = useCallback(
    (configId: string, value: string) => {
      if (sessionId) actions.handleConfigChange(sessionId, configId, value);
    },
    [actions.handleConfigChange, sessionId],
  );
  const onConfigurationApply = useCallback(
    (selection: { model: string; configOptions: Record<string, string> }) => {
      if (sessionId) void actions.handleConfigurationApply(sessionId, selection);
    },
    [actions.handleConfigurationApply, sessionId],
  );
  return { onModelChange, onConfigChange, onConfigurationApply };
}

function useSessionModelResolver(sessionId: string | null) {
  const resolverAgentName = useAppStore((state) =>
    resolveModelSelectorAgentName(
      sessionId ? (state.taskSessions?.items[sessionId] ?? null) : null,
      state.agentProfiles?.items ?? [],
    ),
  );
  const currentModeId = useAppStore((state) =>
    sessionId ? state.sessionMode?.bySessionId[sessionId]?.currentModeId : undefined,
  );
  const resolveConfigurationOptions = useCandidateModelOptions({
    agentName: resolverAgentName ?? "",
    sessionId: sessionId ?? undefined,
    mode: currentModeId,
  });
  return { agentName: resolverAgentName, resolveConfigurationOptions };
}

export const ModelSelector = memo(function ModelSelector({
  sessionId,
  triggerClassName,
  showAgentIcon = false,
  includePhoneMode = false,
  renderPhoneControls,
}: ModelSelectorProps) {
  const { t } = useTranslation();
  const feedback = usePickerConfigurationFeedback(sessionId, "model");
  // Requests can outlive a sheet and settle after the next mode selection.
  const modeFeedback = usePickerConfigurationFeedback(sessionId, "mode");
  const {
    currentModel,
    modelOptions,
    configOptions,
    fallbackModel,
    configHydrated,
    requiredKeys,
    rawConfigOptionIds,
    restoredModelUnknown,
    handleModelChange,
    handleConfigChange,
    handleConfigurationApply,
  } = useModelSelectorState(sessionId, feedback);
  const { agentName, resolveConfigurationOptions } = useSessionModelResolver(sessionId);
  const providerIcon = useModelProviderIcon(showAgentIcon ? agentName : null);
  const { onModelChange, onConfigChange, onConfigurationApply } = useModelSelectorActionHandlers(
    sessionId,
    {
      handleModelChange,
      handleConfigChange,
      handleConfigurationApply,
    },
  );
  const modelConfig = configOptions.find(isModelConfigOption);
  const hideSelector = shouldHideModelSelector({
    sessionId,
    configHydrated,
    currentModel,
    modelConfig,
    restoredModelUnknown,
    modelOptionsCount: modelOptions.length,
  });
  // Explicit "using fallback" signal: annotate the trigger so the user sees
  // the session is not on the configured start model.
  const currentModelSuffix = fallbackModel ? ` ${t("settings:modelFallbackSuffix")}` : undefined;

  debugModelSelectorRender({
    sessionId,
    configHydrated,
    currentModel,
    hasModelConfig: !!modelConfig,
    modelOptionsLen: modelOptions.length,
    configOptionIds: configOptions.map((option) => option.id),
    rawConfigOptionIds,
    requiredKeys,
    willHide: hideSelector,
  });
  const renderMode = includePhoneMode
    ? (close: () => void) => (
        <ModeSelector modeFeedback={modeFeedback} sessionId={sessionId} onEmbeddedSelect={close} />
      )
    : undefined;
  if (hideSelector) return renderPhoneControls?.(null, renderMode) ?? null;

  const selector = (
    <ModelConfigSelector
      renderPhoneOptions={renderMode}
      providerIcon={providerIcon}
      modelOptions={modelOptions}
      currentModel={currentModel}
      configOptions={configOptions}
      onModelChange={onModelChange}
      onConfigChange={onConfigChange}
      onConfigurationApply={onConfigurationApply}
      resolveConfigurationOptions={resolveConfigurationOptions}
      placeholder={restoredModelUnknown ? t("common:unknown") : t("common:model")}
      ariaLabel={t("task:sessionModelSettings")}
      variant="compact"
      popoverSide="top"
      triggerClassName={triggerClassName}
      triggerSummary="chat"
      agentName={agentName}
      currentModelSuffix={currentModelSuffix}
    />
  );
  return renderPhoneControls ? renderPhoneControls(selector) : selector;
});
