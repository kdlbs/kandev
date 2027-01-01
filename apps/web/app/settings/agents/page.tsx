"use client";

import { useMemo, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { SettingsGroup } from "@/components/settings/settings-group";
import Link from "@/components/routing/app-link";
import { IconAlertTriangle, IconDownload } from "@tabler/icons-react";
import { Card, CardContent } from "@kandev/ui/card";
import { Button } from "@kandev/ui/button";
import { useAppStore } from "@/components/state-provider";
import type {
  AgentUpdateJob,
  AgentUpdateMode,
  AgentUpdatePreview,
  AgentUpdateStatus,
  InstallJob,
} from "@/lib/api";
import { AgentProfilesSubList } from "@/components/settings/agents/agent-profiles-section";
import { CustomTUIMcpCard } from "@/components/settings/custom-tui-mcp-card";
import { AgentsPageActions } from "@/components/settings/agents-page-actions";
import { InstalledAgentCard } from "@/components/settings/installed-agent-card";
import { AgentProfileAddLine } from "@/components/settings/installed-agent-card-actions";
import {
  AgentReadinessList,
  buildReadinessItems,
  readinessPositionClassName,
  type ReadinessAnnouncement,
  type ReadinessListItem,
} from "@/components/settings/agents/agent-readiness-list";
import { agentReadiness, type AgentReadiness } from "@/lib/agent-readiness";
import { useAgentReadinessGroups } from "@/hooks/domains/settings/use-agent-readiness-groups";
import { DynamicAgentsCard } from "@/components/settings/dynamic-agents-card";
import { HeldProfilesCard } from "@/components/settings/agents/held-profiles-card";
import { AGENTS_BROWSE_SETTINGS_HREF } from "@/lib/settings-discovery/catalog/agents";
import {
  DYNAMIC_AGENT_NAME,
  orderAgentsForDisplay,
  orphanedAgents,
  type DiscoveredAgent,
} from "@/lib/settings/agent-display-order";
import { RuntimePolicyControllers } from "@/components/settings/agent-runtime-policies";
import { AgentRuntimeUpdateManager } from "@/components/settings/agent-runtime-update-manager";
import { RuntimeUpdateTargetActions } from "@/components/settings/runtime-update-target-actions";
import { useAgentRuntimeUpdateManager } from "@/hooks/domains/settings/use-agent-runtime-update-manager";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type {
  AgentDiscovery,
  Agent,
  AntigravityRuntimeVariant,
  CapabilityStatus,
  HostSetup,
  RuntimeUpdate,
} from "@/lib/types/http";
import { useProfileOrder } from "@/hooks/domains/settings/use-profile-order";
import { useAgentPageState } from "@/hooks/domains/settings/use-agent-page-state";
import type { AgentSetupCheck } from "@/hooks/domains/settings/use-agent-setup";

const installedAgentsActionClassName = settingsActionClassName("cursor-pointer");

type InstalledAgentsSectionProps = {
  installedAgents: AgentDiscovery[];
  /** The full scan, detected or not — the backend's ranking of every agent. */
  discoveryOrder: AgentDiscovery[];
  savedAgents: Agent[];
  discoveryLoading: boolean;
  /** False until host discovery and the available-agent catalog have both answered once. */
  inventoryLoaded: boolean;
  savedAgentsByName: Map<string, Agent>;
  resolveDisplayName: (name: string) => string;
  resolveCapabilityStatus: (name: string) => CapabilityStatus | undefined;
  resolveLoginCommand: (name: string) => AgentDiscovery["login_command"];
  resolveHostSetup: (name: string) => HostSetup | undefined;
  resolveRuntimeVariant: (name: string) => AntigravityRuntimeVariant | undefined;
  resolveRuntimeUpdate: (name: string) => RuntimeUpdate | undefined;
  resolveRuntimeUpdateStatus: (name: string) => AgentUpdateStatus | undefined;
  installJobs: Record<string, InstallJob>;
  setupChecks: Record<string, AgentSetupCheck>;
  checkHostSetup: (agentName: string) => Promise<unknown>;
  updateJobs: Record<string, AgentUpdateJob>;
  previewUpdate: (
    name: string,
    targetVersion?: string,
    useDefault?: boolean,
    targetFamily?: "v2",
  ) => Promise<AgentUpdatePreview>;
  startUpdate: (
    name: string,
    targetVersion: string,
    useDefault?: boolean,
    updateMode?: AgentUpdateMode | "v2",
    expectedRuntimeRevision?: number,
  ) => Promise<AgentUpdateJob>;
  handleRescan: () => Promise<void>;
  canManage: boolean;
  reinstallOpenCodeHref?: string;
  onOpenRuntime: (agentName: string, opener: HTMLElement) => void;
};

type AgentCard = { key: string; agent: AgentDiscovery; detected: boolean };

/**
 * Every agent worth a card, in the backend's rank order: the ones the scan
 * found, plus configured agents it did not, the latter given a synthetic
 * discovery record so a missing CLI never hides its profiles.
 */
function agentCards(
  installedAgents: AgentDiscovery[],
  savedAgents: Agent[],
  discoveryOrder: DiscoveredAgent[],
): AgentCard[] {
  const detected: AgentCard[] = installedAgents.map((agent) => ({
    key: agent.name,
    agent,
    detected: true,
  }));
  const orphans: AgentCard[] = orphanedAgents(installedAgents, savedAgents)
    .filter((agent) => agent.name !== DYNAMIC_AGENT_NAME)
    .map((agent) => ({
      key: agent.name,
      agent: {
        name: agent.name,
        supports_mcp: agent.supports_mcp,
        mcp_config_path: agent.mcp_config_path ?? null,
        installation_paths: [],
        available: false,
        matched_path: null,
      },
      detected: false,
    }));
  // Rank by name against the same list the menu ranks against, so the two
  // surfaces cannot order the same agents differently.
  const ordered = orderAgentsForDisplay(
    discoveryOrder,
    [...detected, ...orphans].map((card) => ({ name: card.agent.name, profiles: [], card })),
  );
  return ordered.map((entry) => entry.card);
}

/**
 * Each agent's readiness group, with the rows in group order. A transient
 * result keeps its settled group, and the announcement names an agent that
 * just moved to Ready.
 */
function useReadinessRows(
  cards: AgentCard[],
  inventoryLoaded: boolean,
  inputs: Pick<
    InstalledAgentsSectionProps,
    "resolveDisplayName" | "resolveHostSetup" | "resolveCapabilityStatus" | "setupChecks"
  >,
) {
  const { t } = useTranslation();
  // Nothing is classified before both sources answer. A saved agent would read as
  // not installed without discovery, and as unverified without the catalog.
  const readiness = new Map<string, AgentReadiness>(
    inventoryLoaded
      ? cards.map(({ agent }) => [
          agent.name,
          agentReadiness({
            agentName: agent.name,
            available: agent.available,
            hostSetup: inputs.resolveHostSetup(agent.name),
            capabilityStatus: inputs.resolveCapabilityStatus(agent.name),
            setupCheck: inputs.setupChecks[agent.name],
          }),
        ])
      : [],
  );
  const { groups, moved } = useAgentReadinessGroups(readiness);
  const items: ReadinessListItem<AgentCard>[] = buildReadinessItems(cards, groups);
  const announcement: ReadinessAnnouncement | null = moved
    ? {
        key: moved.sequence,
        text: t("agents:readinessMovedToReady", { name: inputs.resolveDisplayName(moved.name) }),
      }
    : null;
  return { items, announcement };
}

type InstalledAgentCardsProps = Pick<
  InstalledAgentsSectionProps,
  | "savedAgentsByName"
  | "resolveDisplayName"
  | "resolveCapabilityStatus"
  | "resolveLoginCommand"
  | "resolveHostSetup"
  | "resolveRuntimeVariant"
  | "resolveRuntimeUpdate"
  | "resolveRuntimeUpdateStatus"
  | "installJobs"
  | "setupChecks"
  | "checkHostSetup"
  | "updateJobs"
  | "canManage"
  | "reinstallOpenCodeHref"
  | "previewUpdate"
  | "startUpdate"
  | "handleRescan"
  | "onOpenRuntime"
> & {
  items: readonly ReadinessListItem<AgentCard>[];
  announcement: ReadinessAnnouncement | null;
  nativeCodexAvailable: boolean;
  requestProfileOrder: (agentId: string, profileIds: string[]) => void;
};

type InstalledAgentRowItem = Extract<ReadinessListItem<AgentCard>, { kind: "row" }>;

function InstalledAgentRow({
  item: {
    card: { agent, detected },
    readiness,
    position,
  },
  context,
}: {
  item: InstalledAgentRowItem;
  context: Omit<InstalledAgentCardsProps, "items" | "announcement">;
}) {
  const {
    savedAgentsByName,
    resolveDisplayName,
    resolveCapabilityStatus,
    resolveLoginCommand,
    resolveHostSetup,
    resolveRuntimeVariant,
    resolveRuntimeUpdate,
    resolveRuntimeUpdateStatus,
    installJobs,
    setupChecks,
    checkHostSetup,
    updateJobs,
    canManage,
    reinstallOpenCodeHref,
    previewUpdate,
    startUpdate,
    handleRescan,
    requestProfileOrder,
    onOpenRuntime,
  } = context;
  const savedAgent = savedAgentsByName.get(agent.name);
  const profileCreationDisabled =
    agent.name === "codex-app-server" && !context.nativeCodexAvailable;
  const detectedProps = detected
    ? {
        capabilityStatus: resolveCapabilityStatus(agent.name),
        runtimeUpdate: resolveRuntimeUpdate(agent.name),
        runtimeUpdateStatus: resolveRuntimeUpdateStatus(agent.name),
        installJob: installJobs[agent.name],
        updateJob: updateJobs[agent.name],
        onPreview: canManage ? previewUpdate : undefined,
        onUpdate: canManage ? startUpdate : undefined,
        onOpenRuntime,
        onAuthComplete: () => void handleRescan(),
      }
    : {};
  return (
    <InstalledAgentCard
      agent={agent}
      readiness={readiness}
      className={readinessPositionClassName(position)}
      savedAgent={savedAgent}
      displayName={resolveDisplayName(agent.name)}
      profileCreationDisabled={profileCreationDisabled}
      runtimeVariant={resolveRuntimeVariant(agent.name)}
      loginCommand={resolveLoginCommand(agent.name)}
      hostSetup={resolveHostSetup(agent.name)}
      setupCheck={setupChecks[agent.name]}
      canManage={canManage}
      onCheckHostSetup={() => checkHostSetup(agent.name)}
      reinstallHref={agent.name === "opencode-acp" ? reinstallOpenCodeHref : undefined}
      {...detectedProps}
    >
      <AgentProfilesSubList
        savedAgent={savedAgent}
        agentName={agent.name}
        canManage={canManage}
        onReorder={requestProfileOrder}
        addAction={
          <AgentProfileAddLine
            agentName={agent.name}
            configured={Boolean(savedAgent?.profiles.length)}
            hasAgentRecord={Boolean(savedAgent)}
            agentHref={`/settings/agents/${encodeURIComponent(agent.name)}`}
            disabled={profileCreationDisabled}
          />
        }
      />
      <CustomTUIMcpCard agent={savedAgent} />
    </InstalledAgentCard>
  );
}

function renderInstalledAgentCards(props: InstalledAgentCardsProps) {
  return (
    <AgentReadinessList
      items={props.items}
      announcement={props.announcement}
      renderRow={(item) => <InstalledAgentRow item={item} context={props} />}
    />
  );
}

function InstalledAgentsSection({
  installedAgents,
  discoveryOrder,
  savedAgents,
  discoveryLoading,
  inventoryLoaded,
  savedAgentsByName,
  resolveDisplayName,
  resolveCapabilityStatus,
  resolveLoginCommand,
  resolveHostSetup,
  resolveRuntimeVariant,
  resolveRuntimeUpdate,
  resolveRuntimeUpdateStatus,
  installJobs,
  setupChecks,
  checkHostSetup,
  updateJobs,
  previewUpdate,
  startUpdate,
  handleRescan,
  canManage,
  reinstallOpenCodeHref,
  onOpenRuntime,
}: InstalledAgentsSectionProps) {
  const { t } = useTranslation();
  const nativeCodexAvailable = useAppStore((state) => state.features?.codexAppServer ?? false);
  const requestProfileOrder = useProfileOrder();

  // One ranked list rather than "detected, then the rest". Two groups meant an
  // agent the scan misses always sorted below every detected one — which put
  // the dev-only mock agent, ranked last by the backend, ahead of real agents
  // whose CLI happened to be absent. Undetected agents still render, via a
  // synthetic discovery record, so their profiles never vanish; they just keep
  // their rank. The settings menu ranks the same way — see `agent-display-order`.
  const cards = agentCards(installedAgents, savedAgents, discoveryOrder);
  const { items, announcement } = useReadinessRows(cards, inventoryLoaded, {
    resolveDisplayName,
    resolveHostSetup,
    resolveCapabilityStatus,
    setupChecks,
  });

  return (
    <SettingsGroup
      title={null}
      showHeader={false}
      frame="none"
      contentClassName="space-y-4 divide-y-0"
    >
      <DynamicAgentsCard agent={savedAgentsByName.get(DYNAMIC_AGENT_NAME)} />

      {(!inventoryLoaded || cards.length === 0) && (
        <Card>
          <CardContent className="py-8 text-center">
            <div className="flex items-center justify-center gap-2 text-sm text-muted-foreground">
              {discoveryLoading || !inventoryLoaded ? (
                <span>{t("agents:scanningForInstalledAgents")}</span>
              ) : (
                <>
                  <IconAlertTriangle className="h-4 w-4" />
                  {t("agents:noInstalledAgentsDetected")}
                </>
              )}
            </div>
          </CardContent>
        </Card>
      )}

      {renderInstalledAgentCards({
        items,
        announcement,
        savedAgentsByName,
        resolveDisplayName,
        nativeCodexAvailable,
        resolveCapabilityStatus,
        resolveLoginCommand,
        resolveHostSetup,
        resolveRuntimeVariant,
        resolveRuntimeUpdate,
        resolveRuntimeUpdateStatus,
        installJobs,
        setupChecks,
        checkHostSetup,
        updateJobs,
        canManage,
        reinstallOpenCodeHref,
        previewUpdate,
        startUpdate,
        handleRescan,
        requestProfileOrder,
        onOpenRuntime,
      })}
    </SettingsGroup>
  );
}

function InstalledAgentsSettingsSection({
  state,
  manager,
}: {
  state: ReturnType<typeof useAgentPageState>;
  manager: ReturnType<typeof useAgentRuntimeUpdateManager>;
}) {
  return (
    <InstalledAgentsSection
      canManage={state.canManage}
      reinstallOpenCodeHref={state.reinstallOpenCodeHref}
      installedAgents={state.installedAgents}
      discoveryOrder={state.discoveryAgents}
      savedAgents={state.savedAgents}
      discoveryLoading={state.discoveryLoading}
      inventoryLoaded={state.inventoryLoaded}
      savedAgentsByName={state.savedAgentsByName}
      resolveDisplayName={state.resolveDisplayName}
      resolveCapabilityStatus={state.resolveCapabilityStatus}
      resolveLoginCommand={state.resolveLoginCommand}
      resolveHostSetup={state.resolveHostSetup}
      resolveRuntimeVariant={state.resolveRuntimeVariant}
      resolveRuntimeUpdate={state.resolveRuntimeUpdate}
      resolveRuntimeUpdateStatus={state.resolveRuntimeUpdateStatus}
      installJobs={state.installJobs}
      setupChecks={state.setupChecks}
      checkHostSetup={state.checkHostSetup}
      updateJobs={state.updateJobs}
      previewUpdate={state.previewUpdate}
      startUpdate={state.startUpdate}
      handleRescan={state.handleRescan}
      onOpenRuntime={manager.openRuntime}
    />
  );
}

function AgentsPageHeader({ canManage, actions }: { canManage: boolean; actions: ReactNode }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h2 className="text-2xl font-bold">{t("common:agents")}</h2>
      <div className="flex items-center gap-2">
        {actions}
        {/* The page's primary action: everything else on this page manages what
            is already installed. */}
        {canManage && (
          <Button
            className={installedAgentsActionClassName}
            asChild
            data-testid="install-agents-button"
          >
            <Link href={AGENTS_BROWSE_SETTINGS_HREF}>
              <IconDownload className="h-4 w-4 mr-2" />
              {t("agents:installAgents")}
            </Link>
          </Button>
        )}
      </div>
    </div>
  );
}

function AgentsRuntimeManagerOverlay({
  manager,
  isMobile,
  statuses,
  statusLoading,
  statusFailed,
  updateJobs,
  installJobs,
  canManage,
  hasRuntimeControl,
  resolveDisplayName,
  resolveRuntimeUpdate,
  previewUpdate,
  startUpdate,
  refresh,
}: {
  manager: ReturnType<typeof useAgentRuntimeUpdateManager>;
  isMobile: boolean;
  statuses: AgentUpdateStatus[];
  statusLoading: boolean;
  statusFailed: boolean;
  updateJobs: Record<string, AgentUpdateJob>;
  installJobs: Record<string, InstallJob>;
  canManage: boolean;
  hasRuntimeControl: (agentName: string) => boolean;
  resolveDisplayName: (agentName: string) => string;
  resolveRuntimeUpdate: (agentName: string) => RuntimeUpdate | undefined;
  previewUpdate: (
    agentName: string,
    targetVersion?: string,
    useDefault?: boolean,
    targetFamily?: "v2",
  ) => Promise<AgentUpdatePreview>;
  startUpdate: (
    agentName: string,
    targetVersion: string,
    useDefault?: boolean,
    targetFamily?: "v2" | AgentUpdateMode,
    expectedRuntimeRevision?: number,
  ) => Promise<AgentUpdateJob>;
  refresh: () => Promise<boolean>;
}) {
  if (manager.view.kind === "closed") return null;
  return (
    <AgentRuntimeUpdateManager
      view={manager.view}
      isMobile={isMobile}
      statuses={statuses}
      statusLoading={statusLoading}
      refreshFailed={statusFailed}
      updateJobs={updateJobs}
      installJobs={installJobs}
      canManage={canManage}
      hasRuntimeControl={hasRuntimeControl}
      resolveDisplayName={resolveDisplayName}
      resolveRuntimeUpdate={resolveRuntimeUpdate}
      previewUpdate={previewUpdate}
      startUpdate={startUpdate}
      refresh={refresh}
      onClose={manager.close}
      onBack={manager.back}
      onOpenRuntime={manager.openRuntime}
    />
  );
}

export default function AgentsSettingsPage() {
  const state = useAgentPageState();
  const {
    canManage,
    installedAgents,
    resolveRuntimeUpdate,
    statusByAgent,
    runtimeStatusLoading,
    runtimeStatusFailed,
    refreshRuntimeUpdateStatuses,
    installJobs,
    updateJobs,
    previewUpdate,
    startUpdate,
  } = state;
  const { isMobile } = useResponsiveBreakpoint();
  const manager = useAgentRuntimeUpdateManager();
  const statuses = useMemo(() => Object.values(statusByAgent), [statusByAgent]);
  const hasRuntimeControl = (name: string) =>
    installedAgents.some((agent) => agent.name === name) &&
    Boolean(resolveRuntimeUpdate(name)?.supported);

  return (
    <RuntimePolicyControllers statuses={statuses}>
      <div className="space-y-6">
        <AgentsPageHeader
          canManage={canManage}
          actions={
            <AgentsPageActions
              state={state}
              manager={manager}
              statuses={statuses}
              hasRuntimeControl={hasRuntimeControl}
            />
          }
        />

        <HeldProfilesCard />

        <InstalledAgentsSettingsSection state={state} manager={manager} />

        <AgentsRuntimeManagerOverlay
          manager={manager}
          isMobile={isMobile}
          statuses={statuses}
          statusLoading={runtimeStatusLoading}
          statusFailed={runtimeStatusFailed}
          updateJobs={updateJobs}
          installJobs={installJobs}
          canManage={canManage}
          hasRuntimeControl={hasRuntimeControl}
          resolveDisplayName={state.resolveDisplayName}
          resolveRuntimeUpdate={resolveRuntimeUpdate}
          previewUpdate={previewUpdate}
          startUpdate={startUpdate}
          refresh={refreshRuntimeUpdateStatuses}
        />

        <RuntimeUpdateTargetActions
          statuses={statuses}
          onOpenOverview={() => manager.openOverview()}
          onOpenRuntime={(agentName) => manager.openRuntime(agentName)}
        />
      </div>
    </RuntimePolicyControllers>
  );
}
