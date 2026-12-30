"use client";

import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { AgentHostSetupActions } from "@/components/settings/agent-host-setup-actions";
import { useAppStore } from "@/components/state-provider";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { useAgentSetup } from "@/hooks/domains/settings/use-agent-setup";
import { useRefreshAvailableAgents } from "@/hooks/domains/settings/use-available-agents";
import { isHostSetupAgent } from "@/lib/host-setup-agent";
import { matchesTaskHostSetupContext } from "@/lib/task-host-setup-context";
import type { AvailableAgent } from "@/lib/types/http";
import type { AgentSetupCheck } from "@/hooks/domains/settings/use-agent-setup";

function shouldShowSetup(availableAgent: AvailableAgent, check: AgentSetupCheck | undefined) {
  if (!check && availableAgent.host_setup?.state !== "sign_in_required") return false;
  return (
    check?.status !== "checked" || (check.setup ?? availableAgent.host_setup)?.state !== "ready"
  );
}

export function TaskCreateDialogAgentHostSetup({
  triggerId,
  agentProfileId,
  executorProfileId,
  selectedRepositories = [],
  repositories = [],
}: {
  triggerId: string;
  agentProfileId: string;
  executorProfileId: string;
  selectedRepositories?: Array<{ repositoryId?: string; localPath?: string }>;
  repositories?: import("@/lib/types/http").Repository[];
}) {
  const { t } = useTranslation();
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
      matchesTaskHostSetupContext({
        profileId: agentProfileId,
        executorProfileId,
        profiles,
        configuredAgents,
        executors,
        availableAgents,
        selectedRepositories,
        repositories,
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
    ],
  );

  const isHostAgent = agentName && isHostSetupAgent(agentName) && matchesHost;
  const availableAgent = isHostAgent
    ? availableAgents.find((agent) => agent.name === agentName)
    : undefined;
  const check = availableAgent ? setup.checks[availableAgent.name] : undefined;
  if (!availableAgent || !shouldShowSetup(availableAgent, check)) return null;

  return (
    <div className="mt-2 min-w-0" data-testid="task-agent-host-setup">
      <p className="sr-only">
        {t("agents:taskHostSetupPrompt", { name: availableAgent.display_name })}
      </p>
      <AgentHostSetupActions
        focusFallbackId={triggerId}
        agentName={availableAgent.name}
        displayName={availableAgent.display_name}
        available={availableAgent.available}
        hostSetup={availableAgent.host_setup}
        loginCommand={availableAgent.login_command}
        canManage={canManage}
        check={check}
        onCheckSignIn={() => setup.checkSignIn(availableAgent.name)}
      />
    </div>
  );
}
