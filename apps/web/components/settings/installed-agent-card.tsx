"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconLoader2 } from "@tabler/icons-react";
import { NotInstalledBadge } from "@/components/settings/record-badges";
import { Card } from "@kandev/ui/card";
import { Collapsible, CollapsibleContent } from "@kandev/ui/collapsible";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { useCollapsedAgentBlocks } from "@/hooks/domains/settings/use-collapsed-agent-blocks";
import { AgentLogo } from "@/components/agent-logo";
import { AgentLifecycleBadge } from "@/components/settings/agent-lifecycle-badge";
import { AgentSignInAction } from "@/components/settings/agent-sign-in-action";
import { isHostSetupAgent } from "@/lib/host-setup-agent";
import { cn } from "@/lib/utils";
import { agentReadiness, readinessReasonKeys, type AgentReadiness } from "@/lib/agent-readiness";
import type { AgentSetupCheck } from "@/hooks/domains/settings/use-agent-setup";
import type {
  AgentUpdateJob,
  AgentUpdateMode,
  AgentUpdatePreview,
  AgentUpdateStatus,
  InstallJob,
} from "@/lib/api";
import type {
  Agent,
  AgentDiscovery,
  AntigravityRuntimeVariant,
  CapabilityStatus,
  HostSetup,
  RuntimeUpdate,
} from "@/lib/types/http";
import { AgentRowActions } from "./agent-row-actions";
import {
  AgentCollapseControl,
  OpenCodeReinstallAction,
  ProfileCountLabel,
  agentExpandControlId,
} from "./installed-agent-card-actions";

type Props = {
  agent: AgentDiscovery;
  savedAgent: Agent | undefined;
  displayName: string;
  profileCreationDisabled?: boolean;
  /** Capability status from the host utility probe ("ok", "auth_required", etc.). */
  capabilityStatus?: CapabilityStatus;
  hostSetup?: HostSetup;
  setupCheck?: AgentSetupCheck;
  /**
   * The readiness result the page resolved, with its group retained across
   * checks. Without it the card classifies its own inputs.
   */
  readiness?: AgentReadiness;
  canManage?: boolean;
  onCheckHostSetup?: () => Promise<unknown>;
  runtimeVariant?: AntigravityRuntimeVariant;
  loginCommand?: AgentDiscovery["login_command"];
  runtimeUpdate?: RuntimeUpdate;
  runtimeUpdateStatus?: AgentUpdateStatus;
  updateJob?: AgentUpdateJob;
  installJob?: InstallJob;
  onPreview?: (
    agentName: string,
    targetVersion?: string,
    useDefault?: boolean,
    targetFamily?: "v2",
  ) => Promise<AgentUpdatePreview>;
  onUpdate?: (
    agentName: string,
    targetVersion: string,
    useDefault?: boolean,
    targetFamily?: "v2" | AgentUpdateMode,
    expectedRuntimeRevision?: number,
  ) => Promise<AgentUpdateJob>;
  /**
   * Opens the page-owned runtime manager on this agent's details. Installed
   * cards use this instead of mounting an update dialog of their own.
   */
  onOpenRuntime?: (agentName: string, opener: HTMLElement) => void;
  /**
   * Called when a sign-in surface completes so the page can refresh discovery
   * and availability. Without this the Sign in button stays after success.
   */
  onAuthComplete?: () => void;
  /** Opens the install catalogue focused on a missing managed OpenCode runtime. */
  reinstallHref?: string;
  /** The agent's profiles sub-list, rendered inside the group card. */
  children?: ReactNode;
  /** Border and corner classes that frame the row inside its readiness group. */
  className?: string;
};

function safelyToggleCollapsedAgent(
  setCollapsed: ReturnType<typeof useCollapsedAgentBlocks>["setCollapsed"],
  agentName: string,
  isCollapsed: boolean,
) {
  try {
    setCollapsed(agentName, !isCollapsed);
  } catch {
    // The current preference remains usable when persistence is unavailable.
  }
}

/** The short reason an Other agent is not ready. Empty for other groups and for not-installed agents, which show their own badge. */
function ReadinessReasonText({ readiness }: { readiness: AgentReadiness }) {
  const { t } = useTranslation();
  const keys = readinessReasonKeys(readiness);
  if (keys.length === 0) return null;
  return (
    <span
      className="min-w-0 truncate text-sm text-muted-foreground"
      data-testid="agent-readiness-reason"
    >
      {keys.map((key) => t(key)).join(" ")}
    </span>
  );
}

function InstalledAgentIdentity({
  agent,
  displayName,
  profileCount,
  probing,
  readiness,
  crowded,
}: {
  agent: AgentDiscovery;
  displayName: string;
  profileCount: number;
  probing: boolean;
  readiness: AgentReadiness;
  /** Check progress sits in the row, so a phone row has less space. */
  crowded: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex min-w-0 flex-1 basis-0 items-center gap-2 overflow-hidden">
      <AgentLogo agentName={agent.name} size={16} className="shrink-0" />
      <h4 className="min-w-0 shrink truncate text-base font-semibold">{displayName}</h4>
      <AgentLifecycleBadge agentName={agent.name} />
      <ProfileCountLabel
        agentName={agent.name}
        count={profileCount}
        yieldsWhenNarrow={profileCount === 0 || crowded}
      />
      {/* The profiles are still listed and editable, so the row has to say why none can run. */}
      {!agent.available && <NotInstalledBadge />}
      <ReadinessReasonText readiness={readiness} />
      {probing && (
        <Tooltip>
          <TooltipTrigger asChild>
            <span
              data-testid={`probing-icon-${agent.name}`}
              className="flex shrink-0 items-center text-muted-foreground cursor-help"
              aria-label={t("agents:checkingAuthentication")}
            >
              <IconLoader2 className="h-3.5 w-3.5 animate-spin" />
            </span>
          </TooltipTrigger>
          <TooltipContent>{t("agents:checkingCapabilitiesAndAuth")}</TooltipContent>
        </Tooltip>
      )}
    </div>
  );
}

function checkedHostSetup(card: Props) {
  return card.setupCheck?.status === "checked" ? card.setupCheck.setup : undefined;
}

function codexRevision(card: Props) {
  const { agent } = card;
  if (agent.name !== "codex-acp" && agent.name !== "codex-app-server") return undefined;
  return (checkedHostSetup(card) ?? card.hostSetup)?.runtime_revision;
}

/** The row's sign-in control for host setup agents and provider sign-in agents. */
function InstalledAgentSignIn({ card, readiness }: { card: Props; readiness: AgentReadiness }) {
  const { agent, displayName, runtimeVariant } = card;
  const hostAgent = isHostSetupAgent(agent.name);
  return (
    <AgentSignInAction
      agentName={agent.name}
      displayName={displayName}
      canManage={card.canManage ?? false}
      showSignIn={readiness.group === "sign-in" && !readiness.checking}
      checking={hostAgent && readiness.checking}
      checkFailed={hostAgent && readiness.checkFailed}
      revision={codexRevision(card)}
      loginCommand={card.loginCommand ?? agent.login_command}
      runtimeVariant={runtimeVariant}
      onCheckSignIn={hostAgent ? card.onCheckHostSetup : undefined}
      onSignedIn={() => (hostAgent ? card.onCheckHostSetup?.() : card.onAuthComplete?.())}
      getFallbackFocus={() => document.getElementById(agentExpandControlId(agent.name))}
    />
  );
}

/** The row's action cluster: sign-in when needed, reinstall, inline actions and the collapse chevron. */
function InstalledAgentActions({
  card,
  readiness,
  isCollapsed,
  onToggle,
}: {
  card: Props;
  readiness: AgentReadiness;
  isCollapsed: boolean;
  onToggle: () => void;
}) {
  const { agent, displayName, runtimeUpdate, runtimeUpdateStatus, runtimeVariant } = card;
  // The details button alone fits beside the name; anything more does not.
  const crowded =
    readiness.group === "sign-in" ||
    isHostSetupAgent(agent.name) ||
    Boolean(card.canManage && runtimeUpdate?.supported) ||
    Boolean(card.reinstallHref);
  return (
    <>
      {/* A narrow row has no room for several actions beside the name, so they get their own line. */}
      <div
        className={cn(
          "flex shrink-0 flex-wrap items-center gap-1",
          crowded && "@max-md:order-last @max-md:basis-full @max-md:pl-6",
        )}
      >
        <InstalledAgentSignIn card={card} readiness={readiness} />
        {card.reinstallHref && (
          <OpenCodeReinstallAction agentName={agent.name} href={card.reinstallHref} />
        )}
        <AgentRowActions
          agent={agent}
          displayName={displayName}
          canManage={card.canManage ?? false}
          runtimeUpdate={runtimeUpdate}
          runtimeUpdateStatus={runtimeUpdateStatus}
          runtimeVariant={runtimeVariant}
          onOpenRuntime={card.onOpenRuntime}
          // A failed check already offers Check again beside its message.
          onCheckSignIn={
            isHostSetupAgent(agent.name) && !readiness.checkFailed
              ? card.onCheckHostSetup
              : undefined
          }
          checkingSignIn={readiness.checking}
        />
      </div>
      <div className="flex shrink-0 items-center">
        <AgentCollapseControl
          agentName={agent.name}
          displayName={displayName}
          isCollapsed={isCollapsed}
          onToggle={onToggle}
        />
      </div>
    </>
  );
}

/** Antigravity's CLI setup guide, shown under the header until the CLI runtime is in use. */
function AntigravityCliGuide({
  agentName,
  runtimeVariant,
}: {
  agentName: string;
  runtimeVariant?: AntigravityRuntimeVariant;
}) {
  const { t } = useTranslation();
  if (agentName !== "antigravity-acp" || runtimeVariant === "cli") return null;
  return (
    <div className="px-3 pb-2 pl-9">
      <a
        href="https://antigravity.google/docs/cli"
        target="_blank"
        rel="noopener noreferrer"
        className="inline-flex h-7 cursor-pointer items-center text-xs text-primary underline underline-offset-4 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        data-testid="antigravity-cli-setup-guide"
      >
        {t("agents:antigravityCLISetupGuide")}
      </a>
    </div>
  );
}

/**
 * One agent row in its readiness group, with its profiles in the expanded area.
 * Its sign-in control comes from the readiness result: one Sign in button in
 * the sign-in group, and the reason in the Other group.
 */
export function InstalledAgentCard(props: Props) {
  const {
    agent,
    savedAgent,
    displayName,
    capabilityStatus,
    hostSetup,
    setupCheck,
    runtimeVariant,
    children,
    className,
  } = props;
  const readiness =
    props.readiness ??
    agentReadiness({
      agentName: agent.name,
      available: agent.available,
      hostSetup,
      capabilityStatus,
      setupCheck,
    });
  const { collapsed, setCollapsed } = useCollapsedAgentBlocks();
  // An absent stored choice follows the group: Ready starts expanded, the rest collapsed.
  const isCollapsed = collapsed(agent.name, readiness.group !== "ready");
  const profileCount = savedAgent?.profiles.length ?? 0;
  const probing = capabilityStatus === "probing";

  return (
    <Card
      id={`installed-agent-${agent.name}`}
      className={`min-w-0 scroll-mt-4 gap-0 py-0 ${className ?? ""}`}
      data-testid={`agent-group-${agent.name}`}
      data-readiness-group={readiness.group}
    >
      <div className="@container px-3 py-2.5" data-testid={`agent-card-header-${agent.name}`}>
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <InstalledAgentIdentity
            agent={agent}
            displayName={displayName}
            profileCount={profileCount}
            probing={probing}
            readiness={readiness}
            crowded={readiness.checking}
          />
          <InstalledAgentActions
            card={props}
            readiness={readiness}
            isCollapsed={isCollapsed}
            onToggle={() => safelyToggleCollapsedAgent(setCollapsed, agent.name, isCollapsed)}
          />
        </div>
      </div>
      <AntigravityCliGuide agentName={agent.name} runtimeVariant={runtimeVariant} />
      {/* Profiles area: full-bleed below the header, split off by a 1px border.
          Hidden while the card is collapsed. */}
      <Collapsible open={!isCollapsed}>
        <CollapsibleContent>{children}</CollapsibleContent>
      </Collapsible>
    </Card>
  );
}
