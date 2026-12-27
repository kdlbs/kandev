"use client";

import { useCallback, useMemo } from "react";
import { useAppStore } from "@/components/state-provider";
import { useExecutorProfileOptions } from "@/components/task-create-dialog-options";
import {
  deriveExecutorSourcePolicy,
  executorSourceIncompatibilityReasonKey,
} from "@/components/task-create-dialog-executor-source-policy";
import { getMultiRepoExecutorDisabledReason } from "@/components/task-create-dialog-multi-repo-guard";
import {
  isHostRepositorySelection,
  useSelectedRemoteOriginInspection,
} from "@/components/task-create-dialog-remote-origin-inspection";
import { useExecutorAvailabilityQuery } from "@/hooks/domains/system/use-executor-policy";
import { useRemoteAuthSpecs } from "@/hooks/domains/settings/use-remote-auth-specs";
import { getWorkspaceSourceCapabilities } from "@/components/workspace-source-picker/executor-capabilities";
import { isAgentConfiguredOnExecutor } from "@/lib/agent-executor-compat";
import { formatEnvironmentLabel } from "@/lib/environment-label";
import { isRemoteExecutorType } from "@/lib/remote-session-metrics";
import { t } from "@/lib/i18n";
import type { Executor, ExecutorProfile } from "@/lib/types/http";
import type { AgentProfileOption, QuickChatLastUsedState } from "@/lib/state/slices/settings/types";
import type { QuickChatDestination } from "./quick-chat-creation";
import {
  resolveQuickChatEnvironmentPreference,
  type QuickChatEnvironmentFailure,
} from "./quick-chat-environment-model";
import type { QuickChatEnvironmentOption } from "./quick-chat-environment-action";
import type { QuickChatSourcesResult } from "./use-quick-chat-sources";

type ProfileOption = ReturnType<typeof useExecutorProfileOptions>[number];

export type QuickChatEnvironmentSources = Pick<
  QuickChatSourcesResult,
  "selections" | "repositories" | "remoteOriginFormState"
>;

type QuickChatEnvironmentArgs = {
  workspaceId: string;
  agentProfileId: string;
  lastUsed?: QuickChatLastUsedState;
  destination?: QuickChatDestination;
  destinationExplicit: boolean;
  sources: QuickChatEnvironmentSources;
};

type SourceCounts = {
  sourceCount: number;
  repositoryCount: number;
  folderCount: number;
  localRepositoryCount: number;
  remoteOriginRepositoryCount: number;
};

type SourceStatus = {
  reason?: string;
  checkingOrigin: boolean;
};

type QuickChatEnvironmentContext = {
  executors: Executor[];
  settingsLoaded: boolean;
  visible: boolean;
  workspace: ReturnType<typeof useQuickChatWorkspace>;
  agentProfiles: AgentProfileOption[];
  agent: AgentProfileOption | undefined;
  availability: ReturnType<typeof useExecutorAvailabilityQuery>;
  auth: ReturnType<typeof useRemoteAuthSpecs>;
  profiles: ExecutorProfile[];
  profileOptionById: Map<string, ProfileOption>;
  sourceCounts: SourceCounts;
  originInspection: ReturnType<typeof useSelectedRemoteOriginInspection>;
  selectedProfile?: ExecutorProfile;
  sourceStatusFor: (profile: ExecutorProfile) => SourceStatus;
};

function useQuickChatWorkspace(workspaceId: string) {
  return useAppStore((state) =>
    state.workspaces.items.find((candidate) => candidate.id === workspaceId),
  );
}

function useQuickChatEnvironmentContext(
  args: QuickChatEnvironmentArgs,
): QuickChatEnvironmentContext {
  const executors = useAppStore((state) => state.executors.items ?? []);
  const settingsLoaded = useAppStore((state) => state.settingsData.executorsLoaded);
  const workspace = useQuickChatWorkspace(args.workspaceId);
  const agentProfiles = useAppStore((state) => state.agentProfiles.items);
  const agent = agentProfiles.find((candidate) => candidate.id === args.agentProfileId);
  const availability = useExecutorAvailabilityQuery(true);
  const auth = useRemoteAuthSpecs();
  const profiles = useMemo(() => flattenExecutorProfiles(executors), [executors]);
  const visible = useMemo(
    () => settingsLoaded && profiles.some((profile) => isRemoteExecutorType(profile.executor_type)),
    [profiles, settingsLoaded],
  );
  const profileOptions = useExecutorProfileOptions(profiles);
  const sourceCounts = useMemo(() => countSources(args.sources), [args.sources]);
  const selectedProfile = useMemo(() => {
    if (!args.destinationExplicit || !args.destination?.profileId) {
      return undefined;
    }
    return profiles.find(
      (profile) =>
        profile.id === args.destination?.profileId &&
        profile.executor_id === args.destination.executorId,
    );
  }, [args.destination, args.destinationExplicit, profiles]);
  const inspectionProfile = useMemo(
    () =>
      getInspectionProfile({
        profiles,
        selectedProfile,
        rememberedExecutorId: args.lastUsed?.executorId ?? undefined,
        rememberedProfileId: args.lastUsed?.executorProfileId ?? undefined,
        workspaceDefaultExecutorId: workspace?.default_executor_id,
        hasRepositories: sourceCounts.repositoryCount > 0,
      }),
    [
      args.lastUsed?.executorId,
      args.lastUsed?.executorProfileId,
      profiles,
      selectedProfile,
      sourceCounts.repositoryCount,
      workspace?.default_executor_id,
    ],
  );
  const originInspection = useSelectedRemoteOriginInspection(
    args.sources.remoteOriginFormState,
    args.workspaceId,
    inspectionProfile?.executor_type,
    args.sources.repositories,
  );
  const sourceStatusFor = useCallback(
    (profile: ExecutorProfile) =>
      getSourceStatus(profile, sourceCounts, args.sources, originInspection),
    [args.sources, originInspection, sourceCounts],
  );
  const profileOptionById = useMemo(
    () => new Map(profileOptions.map((option) => [option.value, option])),
    [profileOptions],
  );
  return {
    executors,
    settingsLoaded,
    visible,
    workspace,
    agent,
    agentProfiles,
    availability,
    auth,
    profiles,
    profileOptionById,
    sourceCounts,
    originInspection,
    selectedProfile,
    sourceStatusFor,
  };
}

function useQuickChatEnvironmentPreference(
  args: QuickChatEnvironmentArgs,
  context: QuickChatEnvironmentContext,
) {
  const {
    agent,
    agentProfiles,
    auth,
    executors,
    profileOptionById,
    profiles,
    sourceCounts,
    sourceStatusFor,
    workspace,
    originInspection,
  } = context;
  const isUsable = useCallback(
    (profile: ExecutorProfile) => {
      const executor = executors.find((candidate) => candidate.id === profile.executor_id);
      if (!executor || executor.status !== "active") return false;
      const option = profileOptionById.get(profile.id);
      if (option?.disabled || sourceStatusFor(profile).reason) return false;
      if (!auth.loaded || !agent) return true;
      return isAgentConfiguredOnExecutor(agent, profile, auth.specs, agentProfiles);
    },
    [agent, agentProfiles, auth.loaded, auth.specs, executors, profileOptionById, sourceStatusFor],
  );
  return useMemo(
    () =>
      resolveQuickChatEnvironmentPreference({
        profiles,
        remembered: args.lastUsed?.executorId
          ? {
              executorId: args.lastUsed.executorId,
              ...(args.lastUsed.executorProfileId
                ? { profileId: args.lastUsed.executorProfileId }
                : {}),
            }
          : undefined,
        workspaceDefaultExecutorId: workspace?.default_executor_id,
        hasRepositories: sourceCounts.repositoryCount > 0,
        chooserVisible: context.visible,
        isUsable,
      }),
    [
      args.lastUsed?.executorId,
      args.lastUsed?.executorProfileId,
      context.visible,
      isUsable,
      profiles,
      sourceCounts.repositoryCount,
      workspace?.default_executor_id,
      originInspection.states,
      originInspection.enabled,
    ],
  );
}

function getDisabledReason(
  profile: ExecutorProfile,
  option: ProfileOption | undefined,
  context: QuickChatEnvironmentContext,
): string | undefined {
  if (option?.disabledReason) return option.disabledReason;
  const sourceStatus = context.sourceStatusFor(profile);
  if (sourceStatus.reason) return sourceStatus.reason;
  if (
    context.auth.loaded &&
    context.agent &&
    !isAgentConfiguredOnExecutor(context.agent, profile, context.auth.specs, context.agentProfiles)
  ) {
    return t("task:agentNotConfiguredOnExecutor", {
      agent: context.agent.label,
      target: formatEnvironmentLabel(profile.executor_name, profile.name),
    });
  }
  const executor = context.executors.find((candidate) => candidate.id === profile.executor_id);
  if (executor && executor.status !== "active") return t("system:executorPolicyUnavailable");
  return undefined;
}

function buildEnvironmentOptions(
  context: QuickChatEnvironmentContext,
): QuickChatEnvironmentOption[] {
  return context.profiles.map((profile) => {
    const base = context.profileOptionById.get(profile.id);
    const label = formatEnvironmentLabel(profile.executor_name, profile.name) || profile.name;
    const status = context.sourceStatusFor(profile);
    const disabledReason = status.checkingOrigin
      ? undefined
      : getDisabledReason(profile, base, context);
    return {
      value: profile.id,
      label,
      executorLabel: profile.executor_name,
      ...(base?.renderLabel ? { renderLabel: base.renderLabel } : {}),
      ...(disabledReason
        ? {
            disabledReason,
            description: disabledReason,
            disabledReasonInLabel: base?.description === disabledReason,
          }
        : {}),
      disabled: Boolean(disabledReason),
    };
  });
}

export function useQuickChatEnvironment(args: QuickChatEnvironmentArgs) {
  const context = useQuickChatEnvironmentContext(args);
  const preference = useQuickChatEnvironmentPreference(args, context);
  const resolved = resolveEnvironmentSelection(args, context, preference);
  const options = buildEnvironmentOptions(context);
  return {
    executors: context.executors,
    profiles: context.profiles,
    options,
    preference,
    profile: resolved.profile,
    destination: resolved.destination,
    source: resolved.source,
    loading: resolved.loading,
    failed: resolved.failed,
    visible: context.visible,
    failure: resolved.failure,
    profileSelectionRequired: resolved.profileSelectionRequired,
    rememberedInvalid: resolved.rememberedInvalid,
    incompatibleAgent: resolved.incompatibleAgent,
    selectedDisabledReason: resolved.selectedDisabledReason,
    selectedLabel: resolved.selectedLabel,
    isLocalExecutor: resolved.isLocalExecutor,
    executorSourcePolicy: resolved.sourcePolicy,
    folderDisabledReason: getFolderDisabledReason(resolved.sourcePolicy?.folderDisabledReason),
    sourcePolicyReason: resolved.selectedDisabledReason,
    remoteOriginStates: context.originInspection.states,
    refreshRemoteOrigins: context.originInspection.refresh,
    ready: resolved.ready,
  };
}

function resolveEnvironmentSelection(
  args: QuickChatEnvironmentArgs,
  context: QuickChatEnvironmentContext,
  preference: ReturnType<typeof resolveQuickChatEnvironmentPreference<ExecutorProfile>>,
) {
  const hasCurrentDestination = args.destinationExplicit;
  const profile = hasCurrentDestination ? context.selectedProfile : preference.profile;
  const destination = resolveDestination(args.destination, profile, hasCurrentDestination);
  const selectedOption = profile ? context.profileOptionById.get(profile.id) : undefined;
  const selectedSourceStatus = profile ? context.sourceStatusFor(profile) : undefined;
  const selectedDisabledReason = getSelectedDisabledReason(
    profile,
    selectedSourceStatus,
    selectedOption,
    context,
  );
  const loading = isEnvironmentLoading(context, selectedSourceStatus);
  const failed = context.availability.isError || !context.availability.data;
  const profileSelectionRequired = hasCurrentDestination ? !profile : preference.requiresProfile;
  const failure = resolveEnvironmentFailure(profile, hasCurrentDestination, preference);
  const sourcePolicy = resolveSelectedSourcePolicy(profile, args, context);
  const ready = isEnvironmentReady({
    profile,
    destination,
    loading,
    failed,
    profileSelectionRequired,
    selectedDisabledReason,
  });
  return {
    profile,
    destination,
    source: getEnvironmentSource(args, preference.source),
    loading,
    failed,
    failure,
    profileSelectionRequired,
    rememberedInvalid: !hasCurrentDestination && preference.rememberedInvalid,
    incompatibleAgent: isAgentIncompatible(profile, context),
    selectedDisabledReason,
    selectedLabel: getEnvironmentLabel(profile),
    isLocalExecutor: isLocalEnvironment(profile),
    sourcePolicy,
    ready,
  };
}

function resolveEnvironmentFailure(
  profile: ExecutorProfile | undefined,
  hasCurrentDestination: boolean,
  preference: ReturnType<typeof resolveQuickChatEnvironmentPreference<ExecutorProfile>>,
): QuickChatEnvironmentFailure | undefined {
  if (profile) return undefined;
  return hasCurrentDestination ? "missing-profile" : preference.failure;
}

function isEnvironmentLoading(
  context: QuickChatEnvironmentContext,
  sourceStatus: SourceStatus | undefined,
) {
  return (
    context.availability.isLoading ||
    !context.settingsLoaded ||
    !context.auth.loaded ||
    sourceStatus?.checkingOrigin === true
  );
}

function isAgentIncompatible(
  profile: ExecutorProfile | undefined,
  context: QuickChatEnvironmentContext,
) {
  if (!profile || !context.auth.loaded || !context.agent) return false;
  return !isAgentConfiguredOnExecutor(
    context.agent,
    profile,
    context.auth.specs,
    context.agentProfiles,
  );
}

function isEnvironmentReady(args: {
  profile: ExecutorProfile | undefined;
  destination: QuickChatDestination | undefined;
  loading: boolean;
  failed: boolean;
  profileSelectionRequired: boolean;
  selectedDisabledReason: string | undefined;
}) {
  return Boolean(
    args.profile &&
    args.destination &&
    !args.loading &&
    !args.failed &&
    !args.profileSelectionRequired &&
    !args.selectedDisabledReason,
  );
}

function resolveSelectedSourcePolicy(
  profile: ExecutorProfile | undefined,
  args: QuickChatEnvironmentArgs,
  context: QuickChatEnvironmentContext,
) {
  if (!profile) return undefined;
  return sourcePolicyFor(profile, context.sourceCounts, args.sources, context.originInspection);
}

function getEnvironmentLabel(profile: ExecutorProfile | undefined) {
  if (!profile) return "";
  return formatEnvironmentLabel(profile.executor_name, profile.name);
}

function isLocalEnvironment(profile: ExecutorProfile | undefined) {
  return profile?.executor_type === "local" || profile?.executor_type === "local_pc";
}

function getSelectedDisabledReason(
  profile: ExecutorProfile | undefined,
  status: SourceStatus | undefined,
  option: ProfileOption | undefined,
  context: QuickChatEnvironmentContext,
): string | undefined {
  if (!profile) return undefined;
  if (status?.checkingOrigin) return t("task:checkingRepositoryOrigin");
  return getDisabledReason(profile, option, context);
}

function getEnvironmentSource(args: QuickChatEnvironmentArgs, preferenceSource: string): string {
  if (args.destinationExplicit) return "explicit";
  return preferenceSource;
}

function getFolderDisabledReason(reason: string | undefined): string | undefined {
  if (!reason) return undefined;
  if (reason === "unknown_executor") return t("task:addFolderExecutorUnknown");
  return t("task:foldersRequireHostExecutor");
}

function countSources(sources: QuickChatEnvironmentSources): SourceCounts {
  const selections = sources.selections.filter(hasSourceValue);
  const repositories = selections.filter((selection) => selection.kind !== "folder");
  const localRepositories = selections.filter((selection) =>
    isHostRepositorySelection(selection, sources.repositories),
  );
  return {
    sourceCount: selections.length,
    repositoryCount: repositories.length,
    folderCount: selections.length - repositories.length,
    localRepositoryCount: localRepositories.length,
    remoteOriginRepositoryCount: selections.filter((selection) => selection.kind === "remote")
      .length,
  };
}

function hasSourceValue(selection: QuickChatEnvironmentSources["selections"][number]): boolean {
  if (selection.kind === "folder") return Boolean(selection.localPath.trim());
  if (selection.kind === "remote") return Boolean(selection.url.trim());
  return Boolean(selection.repositoryId || selection.localPath?.trim());
}

function getSourceStatus(
  profile: ExecutorProfile,
  counts: SourceCounts,
  sources: QuickChatEnvironmentSources,
  inspection: ReturnType<typeof useSelectedRemoteOriginInspection>,
): SourceStatus {
  const capabilities = getWorkspaceSourceCapabilities(profile.executor_type);
  if (counts.repositoryCount === 0 && profile.executor_type === "worktree") {
    return { reason: t("task:worktreeExecutorRequiresRepository"), checkingOrigin: false };
  }
  if (counts.folderCount > 0 && !capabilities.canAddFolders) {
    return { reason: t("task:foldersRequireHostExecutor"), checkingOrigin: false };
  }
  if (counts.repositoryCount > 1) {
    const reason = getMultiRepoExecutorDisabledReason(profile.executor_type);
    if (reason) return { reason, checkingOrigin: false };
  }
  const sourcePolicy = sourcePolicyFor(profile, counts, sources, inspection);
  if (sourcePolicy.incompatibleReason === "repository_requires_remote_origin") {
    const checkingOrigin = Boolean(
      sourcePolicy.capabilities.requiresCloneableLocalRepository &&
      inspection.enabled &&
      inspection.candidates.some((candidate) => {
        const state = inspection.states[candidate.key];
        return !state || state.status === "checking";
      }),
    );
    if (checkingOrigin) return { checkingOrigin: true };
    return {
      reason: t(
        sourcePolicy.capabilities.requiresCloneableLocalRepository &&
          inspection.candidates.some((candidate) => {
            const state = inspection.states[candidate.key];
            return state?.status === "unavailable" || state?.status === "error";
          })
          ? "task:noUsableRepositoryOrigin"
          : "task:repositoryRequiresRemoteOrigin",
      ),
      checkingOrigin: false,
    };
  }
  if (sourcePolicy.incompatibleReason === "repository_origin_unavailable") {
    return { reason: t("task:noUsableRepositoryOrigin"), checkingOrigin: false };
  }
  const reasonKey = executorSourceIncompatibilityReasonKey(sourcePolicy.incompatibleReason);
  return { reason: reasonKey ? t(reasonKey) : undefined, checkingOrigin: false };
}

function sourcePolicyFor(
  profile: ExecutorProfile,
  counts: SourceCounts,
  sources: QuickChatEnvironmentSources,
  inspection: ReturnType<typeof useSelectedRemoteOriginInspection>,
) {
  const inspectedOriginCount = sources.selections.filter((selection) => {
    if (selection.kind !== "local" || !hasSourceValue(selection)) return false;
    const state = inspection.states[selection.key];
    if (state?.status !== "ready" || !state.result.origin) return false;
    if (selection.expectedOrigin && selection.expectedOrigin !== state.result.origin) return false;
    const branchNames = new Set(state.result.branches.map((branch) => branch.name));
    return [selection.baseBranch, selection.branch].every((branch) => {
      const normalized = branch?.trim().replace(/^origin\//, "") ?? "";
      return normalized === "" || branchNames.has(normalized);
    });
  }).length;
  const policy = deriveExecutorSourcePolicy({
    executorType: profile.executor_type,
    counts: {
      ...counts,
      remoteOriginRepositoryCount: counts.remoteOriginRepositoryCount + inspectedOriginCount,
    },
  });
  const originUnavailable =
    policy.incompatibleReason === "repository_requires_remote_origin" &&
    inspection.enabled &&
    inspection.candidates.some((candidate) => {
      const state = inspection.states[candidate.key];
      return state?.status === "unavailable" || state?.status === "error";
    });
  return originUnavailable
    ? {
        ...policy,
        incompatible: true,
        incompatibleReason: "repository_origin_unavailable" as const,
      }
    : policy;
}

function getInspectionProfile(args: {
  profiles: ExecutorProfile[];
  selectedProfile?: ExecutorProfile;
  rememberedExecutorId?: string;
  rememberedProfileId?: string;
  workspaceDefaultExecutorId?: string | null;
  hasRepositories: boolean;
}): ExecutorProfile | undefined {
  const isCloneExecutor = (profile: ExecutorProfile | undefined) =>
    Boolean(
      profile &&
      getWorkspaceSourceCapabilities(profile.executor_type).requiresCloneableLocalRepository,
    );
  if (isCloneExecutor(args.selectedProfile)) return args.selectedProfile;
  const remembered = args.profiles.find(
    (profile) =>
      profile.executor_id === args.rememberedExecutorId && profile.id === args.rememberedProfileId,
  );
  if (isCloneExecutor(remembered)) return remembered;
  const defaults = args.profiles.filter(
    (profile) => profile.executor_id === args.workspaceDefaultExecutorId,
  );
  if (defaults.length === 1 && isCloneExecutor(defaults[0])) return defaults[0];
  if (args.hasRepositories) {
    return args.profiles.find(
      (profile) =>
        getWorkspaceSourceCapabilities(profile.executor_type).requiresCloneableLocalRepository,
    );
  }
  return undefined;
}

function resolveDestination(
  destination: QuickChatDestination | undefined,
  profile: ExecutorProfile | undefined,
  hasCurrentDestination: boolean,
): QuickChatDestination | undefined {
  if (hasCurrentDestination) return destination;
  if (!profile) return undefined;
  return { executorId: profile.executor_id, profileId: profile.id };
}

function flattenExecutorProfiles(executors: Executor[]): ExecutorProfile[] {
  return executors.flatMap((executor) =>
    (executor.profiles ?? []).map((profile) => ({
      ...profile,
      executor_type: profile.executor_type ?? executor.type,
      executor_name: profile.executor_name ?? executor.name,
    })),
  );
}
