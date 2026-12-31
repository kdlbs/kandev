"use client";

import { useState } from "react";
import { IconLoader2 } from "@tabler/icons-react";
import {
  AgentReadinessList,
  buildReadinessItems,
  type ReadinessListItem,
} from "@/components/settings/agents/agent-readiness-list";
import {
  OnboardingAgentRow,
  type OnboardingAgentRowProps,
} from "@/components/onboarding/onboarding-agent-row";
import { OnboardingInstallSection } from "@/components/onboarding/onboarding-install-section";
import { installCandidates } from "@/components/settings/install-agent-card";
import type { AgentSetting, OnboardingAgentDraft } from "@/components/onboarding/agent-settings";
import { useAgentReadinessGroups } from "@/hooks/domains/settings/use-agent-readiness-groups";
import { hasPostInstallReadiness, useAgentSetup } from "@/hooks/domains/settings/use-agent-setup";
import { isHostSetupAgent } from "@/lib/host-setup-agent";
import { agentReadiness } from "@/lib/agent-readiness";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import type { AvailableAgent, CapabilityStatus, ToolStatus } from "@/lib/types/http";
import { Trans, useTranslation } from "react-i18next";

export type { AgentSetting, OnboardingAgentDraft };

type SetupState = ReturnType<typeof useAgentSetup>;

/** An install started here stays in the install section until its first sign-in check lands. */
function initiatedInstallPending(agent: AvailableAgent, setup: SetupState) {
  if (!isHostSetupAgent(agent.name)) return false;
  const initiatedJobId = setup.initiatedInstallJobIds[agent.name];
  const job = setup.installJobs[agent.name];
  return (
    initiatedJobId !== undefined &&
    job?.job_id === initiatedJobId &&
    !hasPostInstallReadiness(job, agent.host_setup)
  );
}

function partitionAgents(
  availableAgents: AvailableAgent[],
  tools: ToolStatus[],
  setup: SetupState,
) {
  const actuallyInstalledAgents = availableAgents.filter((agent) => agent.available);
  const initiatedInstallActive = actuallyInstalledAgents.some((agent) =>
    initiatedInstallPending(agent, setup),
  );
  const installedAgents = actuallyInstalledAgents.filter(
    (agent) => !initiatedInstallPending(agent, setup),
  );
  const notInstalledAgents = [
    ...installCandidates(availableAgents),
    ...actuallyInstalledAgents.filter((agent) => initiatedInstallPending(agent, setup)),
  ];
  const notInstalledTools = tools.filter((tool) => !tool.available);
  return { installedAgents, notInstalledAgents, notInstalledTools, initiatedInstallActive };
}

function useStepReadiness(
  installedAgents: AvailableAgent[],
  availableAgents: AvailableAgent[],
  setup: SetupState,
) {
  const { t } = useTranslation();
  const readiness = new Map(
    installedAgents.map((agent) => [
      agent.name,
      agentReadiness({
        agentName: agent.name,
        available: agent.available,
        hostSetup: agent.host_setup,
        capabilityStatus: agent.model_config.status as CapabilityStatus | undefined,
        setupCheck: setup.checks[agent.name],
      }),
    ]),
  );
  const { groups, moved } = useAgentReadinessGroups(readiness);
  const cards = installedAgents.map((agent) => ({ key: agent.name, agent }));
  const items = buildReadinessItems(cards, groups);
  const movedName = moved
    ? (availableAgents.find((agent) => agent.name === moved.name)?.display_name ?? moved.name)
    : "";
  const announcement = moved
    ? { key: moved.sequence, text: t("agents:readinessMovedToReady", { name: movedName }) }
    : null;
  return { items, announcement };
}

export function StepAgents({
  availableAgents,
  tools,
  agentSettings,
  loading,
  onUpdateSetting,
  onModelResolutionChange,
  onRefreshAgents,
}: {
  availableAgents: AvailableAgent[];
  tools: ToolStatus[];
  agentSettings: Record<string, AgentSetting>;
  loading: boolean;
  onUpdateSetting: (agentName: string, patch: Partial<OnboardingAgentDraft>) => void;
  onModelResolutionChange?: (profileId: string, pending: boolean) => void;
  onRefreshAgents?: () => Promise<AvailableAgent[]>;
}) {
  const { t } = useTranslation();
  const canManage = useIsAdmin();
  const [openAgent, setOpenAgent] = useState<string | null>(null);
  const setup = useAgentSetup(onRefreshAgents ?? (async () => []));
  const { installedAgents, notInstalledAgents, notInstalledTools, initiatedInstallActive } =
    partitionAgents(availableAgents, tools, setup);
  const { items, announcement } = useStepReadiness(installedAgents, availableAgents, setup);
  const checkSignIn = (agentName: string) => setup.checkSignIn(agentName);
  const completeSignIn = (agent: AvailableAgent) =>
    isHostSetupAgent(agent.name)
      ? setup.checkSignIn(agent.name)
      : Promise.resolve(onRefreshAgents?.());
  const renderRow = (
    item: Extract<ReadinessListItem<{ key: string; agent: AvailableAgent }>, { kind: "row" }>,
  ) => {
    const rowProps: OnboardingAgentRowProps = {
      agent: item.card.agent,
      readiness: item.readiness,
      position: item.position,
      setting: agentSettings[item.card.agent.name],
      isOpen: openAgent === item.card.agent.name,
      canManage,
      setupCheck: setup.checks[item.card.agent.name],
      onToggle: (open) => setOpenAgent(open ? item.card.agent.name : null),
      onUpdateSetting,
      onModelResolutionChange,
      onCheckSignIn: () => checkSignIn(item.card.agent.name),
      onAuthComplete: () => completeSignIn(item.card.agent),
    };
    return <OnboardingAgentRow {...rowProps} />;
  };
  if (loading) {
    return (
      <div className="flex flex-col items-center justify-center h-full gap-3 text-sm text-muted-foreground">
        <IconLoader2 className="h-6 w-6 animate-spin" />
        {t("common:discoveringAgents")}
      </div>
    );
  }
  return (
    <div className="space-y-4">
      <AgentReadinessList items={items} announcement={announcement} renderRow={renderRow} />
      {(notInstalledAgents.length > 0 || notInstalledTools.length > 0) && (
        <OnboardingInstallSection
          hasInstalledAgents={installedAgents.length > 0}
          initiatedInstallActive={initiatedInstallActive}
          agents={notInstalledAgents}
          tools={notInstalledTools}
          canManage={canManage}
          installJobs={setup.installJobs}
          initiatedInstallJobIds={setup.initiatedInstallJobIds}
          onInstall={setup.install}
          setupChecks={setup.checks}
          onCheckSignIn={checkSignIn}
        />
      )}
      <p className="text-xs text-muted-foreground">{t("common:onboardingAgentsHelp")}</p>
      <p className="text-xs text-muted-foreground">
        <Trans i18nKey="common:onboardingAgentsAutoApproveWarning">
          <span className="text-yellow-500 font-medium">Careful:</span> The default Agent Profiles
          run with Auto Approve enabled (YOLO mode).
        </Trans>
      </p>
    </div>
  );
}
