"use client";

import { useState } from "react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import {
  IconChevronDown,
  IconLoader2,
  IconLock,
  IconPlus,
  IconRefresh,
  IconSettings,
} from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { NotInstalledBadge } from "@/components/settings/record-badges";
import { Button } from "@kandev/ui/button";
import { Card } from "@kandev/ui/card";
import { Collapsible, CollapsibleContent } from "@kandev/ui/collapsible";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { useCollapsedAgentBlocks } from "@/hooks/domains/settings/use-collapsed-agent-blocks";
import { AgentLogo } from "@/components/agent-logo";
import { AgentLoginDialog } from "@/components/settings/agent-login-dialog";
import { AgentHostSetupActions } from "@/components/settings/agent-host-setup-actions";
import { AntigravityLoginDialog } from "@/components/settings/antigravity-login-dialog";
import { AgentRuntimeUpdateControl } from "@/components/settings/agent-runtime-update-control";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { HostShellDialog } from "@/components/settings/host-shell-dialog";
import { isHostSetupAgent } from "@/lib/host-setup-agent";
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
  HostSetup,
  AntigravityRuntimeVariant,
  RuntimeUpdate,
} from "@/lib/types/http";
import { AgentRuntimeSummary } from "./agent-runtime-summary";
import type { AgentSetupCheck } from "@/hooks/domains/settings/use-agent-setup";

type Props = {
  agent: AgentDiscovery;
  savedAgent: Agent | undefined;
  displayName: string;
  profileCreationDisabled?: boolean;
  /** Capability status from the host utility probe ("ok", "auth_required", etc.). */
  capabilityStatus?: string;
  hostSetup?: HostSetup;
  setupCheck?: AgentSetupCheck;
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
   * Called when the auth/shell dialog closes so the page can refresh
   * discovery + availability. Without this the yellow lock stays put even
   * after a successful sign-in, making the recovery flow look broken.
   */
  onAuthComplete?: () => void;
  /** Opens the install catalogue focused on a missing managed OpenCode runtime. */
  reinstallHref?: string;
  /** The agent's profiles sub-list, rendered inside the group card. */
  children?: ReactNode;
};

function authTooltipKey(antigravityLogin: boolean, loginAvailable: boolean): string {
  if (antigravityLogin) return "agents:authRequiredOpenAntigravityLogin";
  if (loginAvailable) return "agents:authRequiredOpenLoginTerminal";
  return "agents:authRequiredOpenShell";
}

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

function InstalledAgentIdentity({
  agent,
  displayName,
  configured,
  probing,
  authRequired,
  loginAvailable,
  antigravityLogin,
  onAuthClick,
  runtime,
  status,
  runtimeVariant,
}: {
  agent: AgentDiscovery;
  displayName: string;
  configured: boolean;
  probing: boolean;
  authRequired: boolean;
  loginAvailable: boolean;
  antigravityLogin: boolean;
  onAuthClick: () => void;
  runtime?: RuntimeUpdate;
  status?: AgentUpdateStatus;
  runtimeVariant?: AntigravityRuntimeVariant;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-1">
      <div className="flex min-w-0 flex-wrap items-center gap-2">
        <AgentLogo agentName={agent.name} size={20} className="shrink-0" />
        <h4 className="min-w-0 truncate text-lg font-semibold">{displayName}</h4>
        {agent.supports_mcp && <Badge variant="secondary">MCP</Badge>}
        {configured && <Badge variant="outline">{t("agents:configured")}</Badge>}
        {/* Its profiles are still listed and editable below, so the card has to
            say why none of them can run. */}
        {!agent.available && <NotInstalledBadge />}
        <div className="ml-auto flex shrink-0 items-center gap-1">
          {probing && (
            <Tooltip>
              <TooltipTrigger asChild>
                <span
                  data-testid={`probing-icon-${agent.name}`}
                  className="flex items-center text-muted-foreground cursor-help"
                  aria-label={t("agents:checkingAuthentication")}
                >
                  <IconLoader2 className="h-3.5 w-3.5 animate-spin" />
                </span>
              </TooltipTrigger>
              <TooltipContent>{t("agents:checkingCapabilitiesAndAuth")}</TooltipContent>
            </Tooltip>
          )}
          {authRequired && (
            <Tooltip>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  onClick={onAuthClick}
                  data-testid={`auth-icon-${agent.name}`}
                  className="flex min-h-11 min-w-11 items-center justify-center gap-1 rounded-md px-1.5 py-0.5 text-xs text-amber-500 cursor-pointer hover:bg-amber-500/10 md:min-h-0 md:min-w-0 [@media(pointer:coarse)]:min-h-11 [@media(pointer:coarse)]:min-w-11"
                  aria-label={t("agents:authenticationRequired")}
                >
                  <IconLock className="h-3.5 w-3.5" />
                </button>
              </TooltipTrigger>
              <TooltipContent>{t(authTooltipKey(antigravityLogin, loginAvailable))}</TooltipContent>
            </Tooltip>
          )}
        </div>
      </div>
      <AgentRuntimeSummary
        agent={agent}
        displayName={displayName}
        runtime={runtime}
        status={status}
        runtimeVariant={runtimeVariant}
      />
    </div>
  );
}

/**
 * The header's collapse toggle. Sized and styled exactly like the runtime
 * update trigger it sits beside (`ghost` + `icon`, grey only on hover, 44px on
 * touch, 28px from `sm` up) so the action cluster reads as one row. The
 * profiles body is a `CollapsibleContent` driven by this button (no Radix
 * trigger — the trigger would live outside the root, so the button owns the
 * state transition).
 */
function AgentCollapseControl({
  agentName,
  displayName,
  isCollapsed,
  onToggle,
}: {
  agentName: string;
  displayName: string;
  isCollapsed: boolean;
  onToggle: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Button
      variant="ghost"
      size="icon"
      // The ghost variant paints `aria-expanded:bg-muted`, which would give a
      // permanent grey while expanded — this button uses aria-expanded as a
      // disclosure state, not a select/trigger visual. Keep it transparent at
      // rest and grey only on hover, matching the update trigger beside it.
      className="cursor-pointer active:scale-95 aria-expanded:bg-transparent hover:bg-muted!"
      onClick={onToggle}
      data-testid={`collapse-agent-${agentName}`}
      aria-expanded={!isCollapsed}
      aria-label={
        isCollapsed
          ? t("agents:expandAgentProfiles", { name: displayName })
          : t("agents:collapseAgentProfiles", { name: displayName })
      }
    >
      <IconChevronDown
        className={`size-4 transition-transform ${isCollapsed ? "" : "rotate-180"}`}
      />
    </Button>
  );
}

/**
 * The profile count shown in the header while the block is collapsed — the
 * same copy the profile list's first line normally shows, so a collapsed block
 * never hides how many profiles the agent has (or that it has none yet). Renders
 * left of the update and collapse buttons.
 */
function CollapsedCountLabel({ agentName, count }: { agentName: string; count: number }) {
  const { t } = useTranslation();
  const label = count === 0 ? t("agents:noProfilesYetShort") : t("agents:profileCount", { count });
  return (
    <span
      className="min-w-0 text-sm text-muted-foreground"
      data-testid={`collapsed-count-${agentName}`}
    >
      {label}
    </span>
  );
}

/**
 * The header's primary action: "New profile" once the agent has a saved
 * record with profiles, "Setup Profile" otherwise (create mode when a saved
 * record exists so the first profile is drafted).
 */
function AgentProfileActionButton({
  agentName,
  configured,
  hasAgentRecord,
  agentHref,
  disabled,
}: {
  agentName: string;
  configured: boolean;
  hasAgentRecord: boolean;
  agentHref: string;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  if (disabled) {
    return (
      <Button
        type="button"
        disabled
        title={t("agents:nativeCodexUnavailable")}
        className={settingsActionClassName("cursor-not-allowed")}
        data-testid={`profile-unavailable-${agentName}`}
      >
        {t("agents:nativeCodexUnavailableShort")}
      </Button>
    );
  }
  if (configured) {
    return (
      <Button className={settingsActionClassName("cursor-pointer")} asChild>
        <Link href={`${agentHref}?mode=create`} data-testid={`new-profile-${agentName}`}>
          <IconPlus className="mr-2 h-4 w-4" />
          {t("agents:newProfile")}
        </Link>
      </Button>
    );
  }
  // Keep the setup action for agents without a usable profile. A saved record
  // needs create mode so its first profile is drafted.
  return (
    <Button className={settingsActionClassName("cursor-pointer")} asChild>
      <Link
        href={hasAgentRecord ? `${agentHref}?mode=create` : agentHref}
        data-testid={`setup-profile-${agentName}`}
      >
        <IconSettings className="mr-2 h-4 w-4" />
        {t("agents:setupProfile")}
      </Link>
    </Button>
  );
}

function InstalledAgentHostSetup({
  agent,
  displayName,
  hostSetup,
  loginCommand,
  canManage,
  setupCheck,
  onCheckHostSetup,
}: Pick<
  Props,
  | "agent"
  | "displayName"
  | "hostSetup"
  | "loginCommand"
  | "canManage"
  | "setupCheck"
  | "onCheckHostSetup"
>) {
  if (!agent.available || !onCheckHostSetup) return null;
  return (
    <div className="border-t px-3 py-2">
      <AgentHostSetupActions
        agentName={agent.name}
        displayName={displayName}
        available={agent.available}
        hostSetup={hostSetup}
        loginCommand={loginCommand}
        canManage={canManage ?? false}
        check={setupCheck}
        onCheckSignIn={onCheckHostSetup}
      />
    </div>
  );
}

/**
 * Card rendered under "Installed Agents" - links to the agent's page (its
 * profile list) once configured, or straight into profile creation otherwise.
 * Surfaces a yellow lock icon when the capability probe reports
 * `auth_required`. Clicking the lock opens a PTY login dialog if the agent
 * type has a registered LoginCommand.
 */
export function InstalledAgentCard(props: Props) {
  const {
    agent,
    savedAgent,
    displayName,
    capabilityStatus,
    hostSetup,
    setupCheck,
    canManage = false,
    onCheckHostSetup,
    runtimeVariant,
    loginCommand: resolvedLoginCommand,
    onAuthComplete,
    children,
  } = props;
  const { collapsed, setCollapsed } = useCollapsedAgentBlocks();
  const isCollapsed = collapsed(agent.name);
  const configured = Boolean(savedAgent && savedAgent.profiles.length > 0);
  const hasAgentRecord = Boolean(savedAgent);
  const agentHref = `/settings/agents/${encodeURIComponent(agent.name)}`;
  const [loginOpen, setLoginOpen] = useState(false);
  const [shellOpen, setShellOpen] = useState(false);
  const [antigravityLoginOpen, setAntigravityLoginOpen] = useState(false);
  const authRequired =
    !isHostSetupAgent(agent.name) &&
    capabilityStatus === "auth_required" &&
    hostSetup?.state !== "sign_in_required";
  const probing = capabilityStatus === "probing";
  const loginCommand = resolvedLoginCommand ?? agent.login_command;
  const loginAvailable = Boolean(loginCommand);
  const antigravityAgent = agent.name === "antigravity-acp";
  const antigravityStandaloneLogin = antigravityAgent && runtimeVariant === "standalone";
  const profileCount = savedAgent?.profiles.length ?? 0;

  // Either we have a registered login command (open the dedicated login PTY)
  // or we don't (open a plain host shell so the user can explore via
  // `<agent> --help`, run their own auth recipe, etc.).
  const handleAuthClick = () => {
    if (antigravityStandaloneLogin) setAntigravityLoginOpen(true);
    else if (loginAvailable) setLoginOpen(true);
    else setShellOpen(true);
  };

  return (
    <Card
      id={`installed-agent-${agent.name}`}
      className="min-w-0 scroll-mt-4 gap-0 py-0"
      data-testid={`agent-group-${agent.name}`}
    >
      <InstalledAgentCardHeader
        props={props}
        configured={configured}
        hasAgentRecord={hasAgentRecord}
        agentHref={agentHref}
        isCollapsed={isCollapsed}
        profileCount={profileCount}
        probing={probing}
        authRequired={authRequired}
        loginAvailable={loginAvailable}
        antigravityLogin={antigravityStandaloneLogin}
        onAuthClick={handleAuthClick}
        onToggle={() => safelyToggleCollapsedAgent(setCollapsed, agent.name, isCollapsed)}
      />
      <InstalledAgentHostSetup
        agent={agent}
        displayName={displayName}
        hostSetup={hostSetup}
        loginCommand={loginCommand}
        canManage={canManage}
        setupCheck={setupCheck}
        onCheckHostSetup={onCheckHostSetup}
      />
      {/* Profiles area: full-bleed below the header, split off by a 1px border.
          Hidden while the card is collapsed. */}
      <Collapsible open={!isCollapsed}>
        <CollapsibleContent>{children}</CollapsibleContent>
      </Collapsible>
      <AuthDialogs
        agent={agent}
        loginOpen={loginOpen}
        setLoginOpen={setLoginOpen}
        shellOpen={shellOpen}
        setShellOpen={setShellOpen}
        loginAvailable={loginAvailable}
        runtimeVariant={runtimeVariant}
        loginCommand={loginCommand}
        antigravityLoginOpen={antigravityLoginOpen}
        setAntigravityLoginOpen={setAntigravityLoginOpen}
        onAuthComplete={onAuthComplete}
      />
    </Card>
  );
}

function InstalledAgentCardHeader({
  props,
  configured,
  hasAgentRecord,
  agentHref,
  isCollapsed,
  profileCount,
  probing,
  authRequired,
  loginAvailable,
  antigravityLogin,
  onAuthClick,
  onToggle,
}: {
  props: Props;
  configured: boolean;
  hasAgentRecord: boolean;
  agentHref: string;
  isCollapsed: boolean;
  profileCount: number;
  probing: boolean;
  authRequired: boolean;
  loginAvailable: boolean;
  antigravityLogin: boolean;
  onAuthClick: () => void;
  onToggle: () => void;
}) {
  const { agent, displayName, reinstallHref, runtimeUpdate, runtimeUpdateStatus, runtimeVariant } =
    props;
  return (
    <div
      className="flex min-w-0 flex-col items-start justify-between gap-3 px-3 py-2.5 md:flex-row md:flex-wrap"
      data-testid={`agent-card-header-${agent.name}`}
    >
      <div className="min-w-0 w-full md:w-auto md:flex-1">
        <InstalledAgentIdentity
          agent={agent}
          displayName={displayName}
          configured={configured}
          probing={probing}
          authRequired={authRequired}
          loginAvailable={loginAvailable}
          antigravityLogin={antigravityLogin}
          onAuthClick={onAuthClick}
          runtime={runtimeUpdate}
          status={runtimeUpdateStatus}
          runtimeVariant={runtimeVariant}
        />
      </div>
      <div className="flex min-w-0 w-full flex-wrap items-center justify-end gap-2 md:w-auto">
        {isCollapsed && <CollapsedCountLabel agentName={agent.name} count={profileCount} />}
        {reinstallHref && <OpenCodeReinstallAction agentName={agent.name} href={reinstallHref} />}
        <RuntimeVersionControl {...props} />
        <AgentCollapseControl
          agentName={agent.name}
          displayName={displayName}
          isCollapsed={isCollapsed}
          onToggle={onToggle}
        />
        <AgentProfileActionButton
          agentName={agent.name}
          configured={configured}
          hasAgentRecord={hasAgentRecord}
          agentHref={agentHref}
          disabled={props.profileCreationDisabled ?? false}
        />
      </div>
    </div>
  );
}

function OpenCodeReinstallAction({ agentName, href }: { agentName: string; href: string }) {
  const { t } = useTranslation();
  return (
    <Button asChild variant="outline" className={settingsActionClassName("cursor-pointer")}>
      <Link href={href} data-testid={`reinstall-${agentName}`}>
        <IconRefresh className="mr-2 h-4 w-4" />
        {t("agents:reinstallOpenCode")}
      </Link>
    </Button>
  );
}

function RuntimeVersionControl({
  agent,
  displayName,
  runtimeUpdate,
  runtimeUpdateStatus,
  updateJob,
  installJob,
  onPreview,
  onUpdate,
  onOpenRuntime,
}: Pick<
  Props,
  | "agent"
  | "displayName"
  | "runtimeUpdate"
  | "runtimeUpdateStatus"
  | "updateJob"
  | "installJob"
  | "onPreview"
  | "onUpdate"
  | "onOpenRuntime"
>) {
  if (!runtimeUpdate?.supported || !onPreview || !onUpdate) return null;
  return (
    <AgentRuntimeUpdateControl
      agentName={agent.name}
      displayName={displayName}
      runtimeUpdate={runtimeUpdate}
      runtimeUpdateStatus={runtimeUpdateStatus}
      job={updateJob}
      installJob={installJob}
      onPreview={onPreview}
      onUpdate={onUpdate}
      onOpen={onOpenRuntime ? (opener) => onOpenRuntime(agent.name, opener) : undefined}
    />
  );
}

function AuthDialogs({
  agent,
  loginOpen,
  setLoginOpen,
  shellOpen,
  setShellOpen,
  loginAvailable,
  runtimeVariant,
  loginCommand,
  antigravityLoginOpen,
  setAntigravityLoginOpen,
  onAuthComplete,
}: {
  agent: AgentDiscovery;
  loginOpen: boolean;
  setLoginOpen: (open: boolean) => void;
  shellOpen: boolean;
  setShellOpen: (open: boolean) => void;
  loginAvailable: boolean;
  runtimeVariant?: AntigravityRuntimeVariant;
  loginCommand?: AgentDiscovery["login_command"];
  antigravityLoginOpen: boolean;
  setAntigravityLoginOpen: (open: boolean) => void;
  onAuthComplete?: () => void;
}) {
  if (agent.name === "antigravity-acp") {
    if (runtimeVariant === "standalone") {
      return (
        <AntigravityLoginDialog
          open={antigravityLoginOpen}
          onOpenChange={setAntigravityLoginOpen}
          onComplete={onAuthComplete}
        />
      );
    }
  }
  if (loginAvailable) {
    return (
      <AgentLoginDialog
        open={loginOpen}
        onOpenChange={setLoginOpen}
        agentName={agent.name}
        description={loginCommand?.description}
        command={loginCommand?.cmd}
        variants={loginCommand?.variants}
        runtimeVariant={runtimeVariant}
        onLoginSuccess={onAuthComplete}
        refreshModelsOnDone={agent.name === "minimax-acp" || runtimeVariant === "cli"}
      />
    );
  }
  return <HostShellDialog open={shellOpen} onOpenChange={setShellOpen} onClose={onAuthComplete} />;
}
