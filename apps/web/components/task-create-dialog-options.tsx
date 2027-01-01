"use client";

import { useExecutorAvailability } from "@/hooks/domains/system/use-executor-policy";
import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { t } from "@/lib/i18n";
import { IconAlertTriangle, IconGitBranch, IconTerminal2 } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";
import { ScrollOnOverflow } from "@kandev/ui/scroll-on-overflow";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import type {
  LocalRepository,
  Repository,
  Branch,
  Executor,
  ExecutorProfile,
} from "@/lib/types/http";
import type { AvailableAgent } from "@/lib/types/http-agents";
import type { AgentProfileOption } from "@/lib/state/slices";
import { useAvailableAgents } from "@/hooks/domains/settings/use-available-agents";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { isSelectableAgentProfile } from "@/lib/state/slices/settings/types";
import { cn, formatUserHomePath, truncateRepoPath } from "@/lib/utils";
import { getExecutorIcon } from "@/lib/executor-icons";
import {
  executorProfileUnavailableReason,
  executorProfilePolicyReason,
  localizedExecutorProviderMessage,
  executorProviderRetentionText,
} from "@/lib/executor-provider-display";
import { AgentLogo } from "@/components/agent-logo";
import { getCapabilityWarning } from "@/lib/capability-warning";
import { normalizeRecoveryEstimate } from "@/lib/session-recovery-summary";
import { recoveryEstimateOutputText, recoveryWorkspaceLifetimeText } from "@/lib/recovery-display";
import { ExecutorRecoveryEstimateInfo } from "@/components/executor-recovery-estimate";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { branchOptionValue, buildBranchKeywords } from "./branch-picker-options";
import {
  ensureAgentProfileRecentUseLoaded,
  orderAgentProfilesByRecentUse,
} from "@/lib/agent-profile-recent-use";
import type { AgentProfileRecentUseContext } from "@/lib/types/http-agent-profile-recent-use";

type OptionItem = {
  value: string;
  label: string;
  renderLabel: () => React.ReactNode;
  renderTriggerLabel?: () => React.ReactNode;
  disabled?: boolean;
  disabledReason?: string;
  description?: string;
  renderOptionAction?: () => React.ReactNode;
};

function ModelProbeWarning({ note }: { note: string }) {
  const usesTouchDrawer = useTouchDrawer();
  const [drawerOpen, setDrawerOpen] = useState(false);
  const trigger = (
    <button
      type="button"
      className="inline-flex min-h-0 min-w-8 shrink-0 cursor-help items-center justify-center rounded-sm border-0 bg-transparent p-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring [@media(pointer:coarse)]:min-h-11 [@media(pointer:coarse)]:min-w-11"
      aria-label={note}
      aria-expanded={usesTouchDrawer ? drawerOpen : undefined}
      aria-haspopup={usesTouchDrawer ? "dialog" : undefined}
      data-testid="agent-profile-model-probe-warning"
      onPointerDown={(event) => event.stopPropagation()}
      onClick={(event) => event.stopPropagation()}
    >
      <IconAlertTriangle className="size-3.5 text-amber-500" aria-hidden />
    </button>
  );

  if (usesTouchDrawer) {
    return (
      <Drawer open={drawerOpen} onOpenChange={setDrawerOpen}>
        <DrawerTrigger asChild>{trigger}</DrawerTrigger>
        <DrawerContent style={{ zIndex: 80 }}>
          <DrawerHeader>
            <DrawerTitle className="sr-only">{note}</DrawerTitle>
            <DrawerDescription>{note}</DrawerDescription>
          </DrawerHeader>
        </DrawerContent>
      </Drawer>
    );
  }

  return (
    <Tooltip>
      <TooltipTrigger asChild>{trigger}</TooltipTrigger>
      <TooltipContent side="top" style={{ zIndex: 80 }}>
        {note}
      </TooltipContent>
    </Tooltip>
  );
}

function ModelProbeWarningIndicator({ note }: { note: string }) {
  return <IconAlertTriangle className="size-3.5 text-amber-500" title={note} aria-hidden />;
}

export function useRepositoryOptions(
  repositories: Repository[],
  discoveredRepositories: LocalRepository[],
) {
  const repositoryOptions = useMemo(() => {
    const normalizeRepoPath = (path: string) => path.replace(/\\/g, "/").replace(/\/+$/g, "");
    const workspaceRepoPaths = new Set(
      repositories
        .map((repo: Repository) => repo.local_path)
        .filter(Boolean)
        .map((path: string) => normalizeRepoPath(path)),
    );
    const localRepoOptions = discoveredRepositories.filter(
      (repo: LocalRepository) => !workspaceRepoPaths.has(normalizeRepoPath(repo.path)),
    );
    return [
      ...repositories.map((repo: Repository) => ({
        value: repo.id,
        label: repo.name,
        renderLabel: () => (
          <span className="flex min-w-0 flex-1 items-center gap-2 overflow-hidden">
            <span className="shrink-0">{repo.name}</span>
            {repo.local_path ? (
              <Badge
                variant="secondary"
                className="text-xs text-muted-foreground max-w-[140px] min-w-0 truncate ml-auto"
                title={formatUserHomePath(repo.local_path)}
              >
                {truncateRepoPath(repo.local_path, 24)}
              </Badge>
            ) : null}
          </span>
        ),
      })),
      ...localRepoOptions.map((repo: LocalRepository) => ({
        value: repo.path,
        label: truncateRepoPath(repo.path, 24),
        renderLabel: () => (
          <span
            className="flex min-w-0 flex-1 items-center overflow-hidden"
            title={formatUserHomePath(repo.path)}
          >
            <span className="truncate">{truncateRepoPath(repo.path, 28)}</span>
          </span>
        ),
      })),
    ];
  }, [repositories, discoveredRepositories]);

  const headerRepositoryOptions = useMemo(() => {
    return repositoryOptions.map((opt) => ({
      ...opt,
      renderLabel: () => <span className="truncate">{opt.label}</span>,
    }));
  }, [repositoryOptions]);

  return { repositoryOptions, headerRepositoryOptions };
}

export function useBranchOptions(branchOptionsRaw: Branch[]) {
  return useMemo(() => {
    return branchOptionsRaw.map((branchObj: Branch) => {
      const displayName = branchOptionValue(branchObj);
      // Keywords give the scorer extra surfaces to match against: the leaf
      // branch name, every path segment, and (for remotes) the remote name.
      const keywords = buildBranchKeywords(branchObj.name, branchObj.remote);
      return {
        value: displayName,
        label: displayName,
        keywords,
        renderLabel: () => (
          <span className="flex min-w-0 flex-1 items-center justify-between gap-2">
            <span className="flex min-w-0 items-center gap-1.5">
              <IconGitBranch className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
              <span className="truncate" title={displayName}>
                {displayName}
              </span>
            </span>
            <Badge variant="outline" className="text-xs">
              {branchObj.type === "local" ? "local" : branchObj.remote || "remote"}
            </Badge>
          </span>
        ),
      };
    });
  }, [branchOptionsRaw]);
}

// advertisedModelIDs returns the currently advertised model IDs for an agent
// from the host-utility probe cache (empty when the probe has not landed).
function advertisedModelIDs(availableAgents: AvailableAgent[], agentName: string): string[] {
  const agent = availableAgents.find((a) => a.name === agentName);
  return agent?.model_config?.available_models?.map((m) => m.id) ?? [];
}

/** Drops the lock from the closed selector when the dialog already states the sign-in. */
function warningForTrigger(
  profile: AgentProfileOption,
  warning: ReturnType<typeof getCapabilityWarning>,
  coveredProfileId: string | undefined,
) {
  const covered = profile.id === coveredProfileId && profile.capability_status === "auth_required";
  return covered ? null : warning;
}

export function useAgentProfileOptions(
  agentProfiles: AgentProfileOption[],
  context?: AgentProfileRecentUseContext,
  /** A profile whose missing sign-in is already stated next to the trigger. */
  signInCoveredProfileId?: string,
): OptionItem[] {
  const { t } = useTranslation();
  const { items: availableAgents } = useAvailableAgents();
  const dynamicRoutingEnabled = useFeature("dynamicAgentRouting");
  const storeApi = useAppStoreApi();
  const recentUseLoaded = useAppStore((state) => !context || state.agentProfileRecentUse.loaded);
  const recentProfileIds = useAppStore((state) =>
    context ? state.agentProfileRecentUse?.records[context]?.profileIds : undefined,
  );
  useEffect(() => {
    if (!context || recentUseLoaded) return;
    void ensureAgentProfileRecentUseLoaded(storeApi);
  }, [context, recentUseLoaded, storeApi]);
  return useMemo(() => {
    // Disabled profiles stay in the store (existing sessions keep their
    // labels) but are never offered as a choice for new work.
    const selectable = agentProfiles.filter((profile) =>
      isSelectableAgentProfile(profile, dynamicRoutingEnabled),
    );
    const orderedProfiles = context
      ? orderAgentProfilesByRecentUse(selectable, recentProfileIds)
      : selectable;
    return orderedProfiles.map((profile: AgentProfileOption) => {
      const parts = profile.label.split(" \u2022 ");
      const agentLabel = parts[0] ?? profile.label;
      const profileLabel = parts[1] ?? "";
      const isPassthrough = profile.cli_passthrough === true;
      const warning = getCapabilityWarning(profile.capability_status, profile.capability_error);
      // The host-utility probe is an editing hint only. The selected
      // executor owns the launch-time model catalog, so a host-only mismatch
      // must never remove a profile from the task selector.
      const advertised = advertisedModelIDs(availableAgents, profile.agent_name);
      const startModelGone = Boolean(
        profile.model && advertised.length > 0 && !advertised.includes(profile.model),
      );
      let modelProbeNote: string | undefined;
      if (startModelGone) {
        modelProbeNote = t("settings:profileStartModelNotAdvertisedOnHost", {
          model: profile.model,
        });
      }
      const triggerWarning = warningForTrigger(profile, warning, signInCoveredProfileId);
      const renderProfileLabel = (
        modelProbeWarning: React.ReactNode,
        shownWarning: typeof warning = warning,
      ) => (
        <span className="flex min-w-0 flex-1 flex-col gap-1">
          <span className="flex shrink-0 items-center justify-between gap-2">
            <span className="flex shrink-0 items-center gap-1.5">
              <AgentLogo agentName={profile.agent_name} className="shrink-0" />
              <span>{agentLabel}</span>
              {shownWarning && (
                <shownWarning.Icon
                  className={`size-3.5 ${shownWarning.color}`}
                  title={shownWarning.title}
                />
              )}
              {modelProbeWarning}
            </span>
            <span className="flex shrink-0 items-center gap-1.5">
              {isPassthrough && (
                <IconTerminal2
                  className="size-3.5 text-muted-foreground"
                  title={t("common:cliModeYourPromptWillBe")}
                />
              )}
              {profileLabel ? (
                <ScrollOnOverflow className="rounded-full border border-border px-2 py-0.5 text-xs">
                  {profileLabel}
                </ScrollOnOverflow>
              ) : null}
            </span>
          </span>
        </span>
      );
      return {
        value: profile.id,
        label: profile.label,
        disabled: undefined,
        disabledReason: undefined,
        renderLabel: () =>
          renderProfileLabel(modelProbeNote ? <ModelProbeWarning note={modelProbeNote} /> : null),
        renderTriggerLabel: () =>
          renderProfileLabel(
            modelProbeNote ? <ModelProbeWarningIndicator note={modelProbeNote} /> : null,
            triggerWarning,
          ),
      };
    });
  }, [
    agentProfiles,
    availableAgents,
    context,
    dynamicRoutingEnabled,
    recentProfileIds,
    signInCoveredProfileId,
    t,
  ]);
}

export function useExecutorOptions(executors: Executor[]): OptionItem[] {
  return useMemo(() => {
    return executors.map((executor: Executor) => {
      const Icon = getExecutorIcon(executor.type);
      return {
        value: executor.id,
        label: executor.name,
        renderLabel: () => (
          <span className="flex min-w-0 flex-1 items-center gap-2">
            <Icon className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
            <span className="truncate">{executor.name}</span>
          </span>
        ),
      };
    });
  }, [executors]);
}

export function useIsLocalExecutor(executors: Executor[], executorId: string): boolean {
  return useMemo(() => {
    const selected = executors.find((e: Executor) => e.id === executorId);
    return selected?.type === "local" || selected?.type === "local_pc";
  }, [executors, executorId]);
}

export function computeExecutorHint(
  executors: Executor[],
  executorId: string,
  repoCount: number,
  sourceCount = repoCount,
  folderCount = 0,
): string | null {
  const selectedExecutor = executors.find((e: Executor) => e.id === executorId);
  if (!selectedExecutor) return null;
  return executorHintForType(selectedExecutor.type, repoCount, sourceCount, folderCount);
}

function executorHintForType(
  executorType: string,
  repoCount: number,
  sourceCount: number,
  folderCount: number,
): string | null {
  if (sourceCount === 0) return t("task:executorHintScratch");
  if (folderCount > 0 && repoCount === 0) return t("task:executorHintFolderOnly");
  if (folderCount > 0) return t("task:executorHintMixedSources");
  if (executorType === "worktree") {
    if (repoCount > 1) {
      return t("task:executorHintWorktreeMulti");
    }
    return t("task:executorHintWorktreeSingle");
  }
  if (executorType === "local_docker" || executorType === "remote_docker") {
    return t("task:executorHintDocker");
  }
  if (executorType === "local" || executorType === "local_pc")
    return t("task:executorHintLocal", { count: repoCount });
  return null;
}

export function useExecutorHint(
  executors: Executor[],
  executorId: string,
  repoCount: number,
  sourceCount = repoCount,
  folderCount = 0,
): string | null {
  return useMemo(
    () => computeExecutorHint(executors, executorId, repoCount, sourceCount, folderCount),
    [executors, executorId, repoCount, sourceCount, folderCount],
  );
}

export type ExecutorProfileOptionItem = OptionItem & {
  executorType?: string;
  executorName?: string;
  recoveryEstimate?: import("@/lib/types/http").RecoveryEstimate | null;
};

export type ExecutorProfileOptionsConfig = {
  /**
   * Returns a tooltip string when the given profile should render disabled.
   * Used by the kanban task-create dialog for repository-mode executor
   * capability gates.
   */
  disabledReasonFor?: (profile: ExecutorProfile) => string | null;
  /** Replaces inline recovery facts with an option-level disclosure action. */
  showRecoveryEstimateAction?: boolean;
};

const POLICY_REASON_KEYS = {
  deployment: "system:executorPolicyDeployment",
  local_dependency: "system:executorPolicyDependency",
  administrator: "system:executorPolicyUnavailable",
} as const;

function profileRecoveryEstimate(profile: ExecutorProfile) {
  return normalizeRecoveryEstimate(profile.recovery_estimate);
}

type ExecutorProfileOptionContext = {
  t: ReturnType<typeof useTranslation>["t"];
  effective: NonNullable<NonNullable<ReturnType<typeof useExecutorAvailability>>["effective"]>;
  disabledReasonFor?: (profile: ExecutorProfile) => string | null;
  showRecoveryEstimateAction: boolean;
};

function renderExecutorProfileOptionLabel({
  profile,
  Icon,
  executorLabel,
  description,
  recoveryDescription,
  includeRecovery,
  isTrigger = false,
}: {
  profile: ExecutorProfile;
  Icon: ReturnType<typeof getExecutorIcon>;
  executorLabel: string;
  description?: string;
  recoveryDescription: string | null;
  includeRecovery: boolean;
  isTrigger?: boolean;
}) {
  return (
    <span className="flex min-w-0 flex-1 items-center gap-2">
      <Icon className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
      <span className="flex min-w-0 flex-1 flex-col gap-0.5 py-1">
        <span className="flex min-w-0 items-center justify-between gap-2">
          <span data-testid="executor-profile-option-name" className="min-w-0 flex-1 truncate">
            {profile.name}
          </span>
          {executorLabel && !(isTrigger && executorLabel === profile.name) && (
            <Badge
              data-testid="executor-profile-option-provider"
              aria-hidden={!isTrigger && executorLabel === profile.name}
              variant="outline"
              className={cn(
                "hidden min-w-0 shrink-0 overflow-hidden text-xs sm:flex",
                isTrigger ? "whitespace-nowrap" : "max-w-[35%] md:max-w-[40%]",
              )}
            >
              <span className="block min-w-0 max-w-full truncate">{executorLabel}</span>
            </Badge>
          )}
        </span>
        {description && (
          <span className="min-w-0 break-words text-xs text-muted-foreground">{description}</span>
        )}
        {includeRecovery && recoveryDescription && (
          <span className="min-w-0 break-words text-[11px] text-muted-foreground">
            {recoveryDescription}
          </span>
        )}
      </span>
    </span>
  );
}

function renderRecoveryEstimateAction(
  profileName: string,
  estimate: import("@/lib/types/http").RecoveryEstimate | null,
  enabled: boolean,
) {
  if (!enabled || !estimate) return undefined;
  return () => (
    <ExecutorRecoveryEstimateInfo estimate={estimate} profileName={profileName} nested />
  );
}

function buildExecutorProfileOption(
  profile: ExecutorProfile,
  context: ExecutorProfileOptionContext,
): ExecutorProfileOptionItem {
  const { t, effective, disabledReasonFor, showRecoveryEstimateAction } = context;
  const Icon = getExecutorIcon(profile.executor_type ?? "local");
  const providerUnavailableReason = executorProfileUnavailableReason(profile, t);
  const source = executorProfilePolicyReason(profile, effective);
  const policyReason = source ? t(POLICY_REASON_KEYS[source]) : null;
  const disabledReason =
    policyReason ?? providerUnavailableReason ?? disabledReasonFor?.(profile) ?? null;
  const retentionText = executorProviderRetentionText(profile.provider, t);
  const description = policyReason ?? providerUnavailableReason ?? retentionText ?? undefined;
  const executorLabel = localizedExecutorProviderMessage(
    profile.provider,
    "display_name",
    profile.provider?.display_name ?? profile.executor_name ?? "",
    t,
  );
  const recoveryEstimate = profileRecoveryEstimate(profile);
  const recoveryDescription = recoveryEstimate
    ? [
        recoveryWorkspaceLifetimeText(recoveryEstimate.workspace_lifetime, t),
        recoveryEstimateOutputText(recoveryEstimate.output_recovery, t),
      ].join(" · ")
    : null;
  const renderLabel = (includeRecovery: boolean, isTrigger = false) =>
    renderExecutorProfileOptionLabel({
      profile,
      Icon,
      executorLabel,
      description,
      recoveryDescription,
      includeRecovery,
      isTrigger,
    });
  return {
    value: profile.id,
    label: profile.name,
    description,
    recoveryEstimate,
    executorType: profile.executor_type,
    executorName: profile.executor_name,
    disabled: !!disabledReason,
    disabledReason: disabledReason ?? undefined,
    renderLabel: () => renderLabel(!showRecoveryEstimateAction),
    renderTriggerLabel: () => renderLabel(false, true),
    renderOptionAction: renderRecoveryEstimateAction(
      profile.name,
      recoveryEstimate,
      showRecoveryEstimateAction,
    ),
  };
}

export function useExecutorProfileOptions(
  allProfiles: ExecutorProfile[],
  config?: ExecutorProfileOptionsConfig,
): ExecutorProfileOptionItem[] {
  const { t } = useTranslation();
  const effective = useExecutorAvailability()?.effective ?? {};
  const disabledReasonFor = config?.disabledReasonFor;
  const showRecoveryEstimateAction = config?.showRecoveryEstimateAction ?? false;
  return useMemo(
    () =>
      allProfiles.map((profile) =>
        buildExecutorProfileOption(profile, {
          t,
          effective,
          disabledReasonFor,
          showRecoveryEstimateAction,
        }),
      ),
    [allProfiles, disabledReasonFor, effective, showRecoveryEstimateAction, t],
  );
}
