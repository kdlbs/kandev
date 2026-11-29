"use client";

import { useCallback, useMemo } from "react";
import { useTranslation } from "react-i18next";
import { AgentHostSetupActions } from "@/components/settings/agent-host-setup-actions";
import { useAppStore } from "@/components/state-provider";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { useAgentSetup } from "@/hooks/domains/settings/use-agent-setup";
import { listAvailableAgents } from "@/lib/api";
import { isHostSetupAgent } from "@/lib/host-setup-agent";
import { matchesTaskHostSetupContext } from "@/lib/task-host-setup-context";

export function TaskCreateDialogAgentHostSetup({
  agentProfileId,
  executorProfileId,
  selectedRepositories = [],
  repositories = [],
}: {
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
  const setAvailableAgents = useAppStore((state) => state.setAvailableAgents);
  const canManage = useIsAdmin();
  const selectedProfile = profiles.find((profile) => profile.id === agentProfileId);
  const agentName = selectedProfile?.agent_name;

  const refreshHostSetup = useCallback(async () => {
    const response = await listAvailableAgents({ cache: "no-store" });
    setAvailableAgents(response.agents, response.tools ?? []);
  }, [setAvailableAgents]);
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

  if (!agentName || !isHostSetupAgent(agentName) || !matchesHost) return null;
  const availableAgent = availableAgents.find((agent) => agent.name === agentName);
  if (!availableAgent) return null;

  return (
    <div className="mt-2 min-w-0" data-testid="task-agent-host-setup">
      <p className="mb-1 text-xs text-muted-foreground">
        {t("agents:taskHostSetupPrompt", { name: availableAgent.display_name })}
      </p>
      <AgentHostSetupActions
        agentName={agentName}
        displayName={availableAgent.display_name}
        available={availableAgent.available}
        hostSetup={availableAgent.host_setup}
        loginCommand={availableAgent.login_command}
        canManage={canManage}
        check={setup.checks[agentName]}
        onCheckSignIn={() => setup.checkSignIn(agentName)}
      />
    </div>
  );
}
