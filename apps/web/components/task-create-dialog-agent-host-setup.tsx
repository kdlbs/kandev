"use client";

import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { AgentSignInAction } from "@/components/settings/agent-sign-in-action";
import { TaskCreateDialogSupportingNotice } from "@/components/task-create-dialog-supporting-notice";
import { useAppStore } from "@/components/state-provider";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { useAgentSetup } from "@/hooks/domains/settings/use-agent-setup";
import { useRefreshAvailableAgents } from "@/hooks/domains/settings/use-available-agents";
import { isHostSetupAgent } from "@/lib/host-setup-agent";
import { matchesTaskHostSetupContext } from "@/lib/task-host-setup-context";
import type { Agent, AvailableAgent, Executor } from "@/lib/types/http";
import type { AgentProfileOption } from "@/lib/state/slices";
import type { AgentSetupCheck } from "@/hooks/domains/settings/use-agent-setup";

function shouldShowSetup(availableAgent: AvailableAgent, check: AgentSetupCheck | undefined) {
  if (!check && availableAgent.host_setup?.state !== "sign_in_required") return false;
  return (
    check?.status !== "checked" || (check.setup ?? availableAgent.host_setup)?.state !== "ready"
  );
}

export type TaskCreateDialogAgentHostSetupProps = {
  triggerId: string;
  agentProfileId: string;
  executorProfileId: string;
  selectedRepositories?: Array<{ repositoryId?: string; localPath?: string }>;
  repositories?: import("@/lib/types/http").Repository[];
  executorHint?: string | null;
  executorSourceNotice?: string | null;
};

function resolveSetup(availableAgent: AvailableAgent | undefined, check?: AgentSetupCheck) {
  return check?.status === "checked" && check.setup ? check.setup : availableAgent?.host_setup;
}

/** A checked result that is neither ready nor sign-in-required could not be verified. */
function isUnverified(check: AgentSetupCheck | undefined, setup: AvailableAgent["host_setup"]) {
  return (
    check?.status === "checked" && setup?.state !== "sign_in_required" && setup?.state !== "ready"
  );
}

function setupPresentation(availableAgent: AvailableAgent | undefined, check?: AgentSetupCheck) {
  const visible = Boolean(availableAgent && shouldShowSetup(availableAgent, check));
  const setup = resolveSetup(availableAgent, check);
  const codex = availableAgent?.name === "codex-acp" || availableAgent?.name === "codex-app-server";
  return {
    visible,
    checking: visible && check?.status === "checking",
    checkFailed: visible && check?.status === "failed",
    unverified: visible && isUnverified(check, setup),
    revision: codex ? setup?.runtime_revision : undefined,
  };
}

function hostSetupMatches({
  agentProfileId,
  executorProfileId,
  profiles,
  configuredAgents,
  executors,
  availableAgents,
  selectedRepositories,
  repositories,
}: TaskCreateDialogAgentHostSetupProps & {
  profiles: AgentProfileOption[];
  configuredAgents: Agent[];
  executors: Executor[];
  availableAgents: AvailableAgent[];
}) {
  return matchesTaskHostSetupContext({
    profileId: agentProfileId,
    executorProfileId,
    profiles,
    configuredAgents,
    executors,
    availableAgents,
    selectedRepositories: selectedRepositories ?? [],
    repositories: repositories ?? [],
  });
}

function TaskHostSetupRow({
  availableAgent,
  setup,
  canManage,
  triggerId,
  presentation,
}: {
  availableAgent: AvailableAgent;
  setup: ReturnType<typeof useAgentSetup>;
  canManage: boolean;
  triggerId: string;
  presentation: ReturnType<typeof setupPresentation>;
}) {
  const { t } = useTranslation();
  return (
    <div
      className={
        presentation.visible
          ? "flex w-full min-w-0 flex-wrap items-center gap-x-2 gap-y-1 max-md:justify-between"
          : "hidden"
      }
      data-testid={presentation.visible ? "task-agent-host-setup" : undefined}
    >
      {presentation.visible && (
        <span className="text-xs text-muted-foreground" data-testid="task-agent-host-setup-message">
          {presentation.unverified
            ? t("agents:hostSetupUnverified")
            : t("agents:taskHostSetupNotSignedIn", { name: availableAgent.display_name })}
        </span>
      )}
      <AgentSignInAction
        agentName={availableAgent.name}
        displayName={availableAgent.display_name}
        canManage={canManage}
        showSignIn={presentation.visible && !presentation.checking && !presentation.unverified}
        checking={presentation.checking}
        checkFailed={presentation.checkFailed}
        recheck={presentation.unverified}
        revision={presentation.revision}
        loginCommand={availableAgent.login_command}
        runtimeVariant={availableAgent.model_config.runtime_variant}
        onCheckSignIn={() => setup.checkSignIn(availableAgent.name)}
        onSignedIn={() => setup.checkSignIn(availableAgent.name)}
        getFallbackFocus={() => document.getElementById(triggerId)}
      />
    </div>
  );
}

export function TaskCreateDialogAgentHostSetup({
  triggerId,
  agentProfileId,
  executorProfileId,
  selectedRepositories = [],
  repositories = [],
  executorHint,
  executorSourceNotice,
}: TaskCreateDialogAgentHostSetupProps) {
  const profiles = useAppStore((state) => state.agentProfiles.items);
  const configuredAgents = useAppStore((state) => state.settingsAgents.items);
  const executors = useAppStore((state) => state.executors.items);
  const availableAgents = useAppStore((state) => state.availableAgents.items);
  const canManage = useIsAdmin();
  const selectedProfile = profiles.find((profile) => profile.id === agentProfileId);
  const agentName = selectedProfile?.agent_name;

  const refreshHostSetup = useRefreshAvailableAgents();
  const setup = useAgentSetup(refreshHostSetup);
  const matchesHost = useMemo(
    () =>
      hostSetupMatches({
        triggerId,
        agentProfileId,
        executorProfileId,
        selectedRepositories,
        repositories,
        profiles,
        configuredAgents,
        executors,
        availableAgents,
      }),
    [
      agentProfileId,
      availableAgents,
      configuredAgents,
      executorProfileId,
      executors,
      profiles,
      repositories,
      selectedRepositories,
      triggerId,
    ],
  );

  const isHostAgent = Boolean(agentName && isHostSetupAgent(agentName) && matchesHost);
  const availableAgent = isHostAgent
    ? availableAgents.find((agent) => agent.name === agentName)
    : undefined;
  const check = availableAgent ? setup.checks[availableAgent.name] : undefined;
  const presentation = setupPresentation(availableAgent, check);
  return (
    <>
      {availableAgent && (
        <TaskHostSetupRow
          availableAgent={availableAgent}
          setup={setup}
          canManage={canManage}
          triggerId={triggerId}
          presentation={presentation}
        />
      )}
      <TaskCreateDialogSupportingNotice
        executorHint={presentation.visible ? null : executorHint}
        executorSourceNotice={executorSourceNotice}
      />
    </>
  );
}
