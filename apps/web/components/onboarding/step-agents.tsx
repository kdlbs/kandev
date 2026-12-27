"use client";

import { useCallback, useState } from "react";
import {
  IconAlertTriangle,
  IconCheck,
  IconClipboard,
  IconChevronDown,
  IconLoader2,
  IconDownload,
  IconExternalLink,
  IconLock,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Collapsible, CollapsibleTrigger, CollapsibleContent } from "@kandev/ui/collapsible";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import Link from "@/components/routing/app-link";
import { InstallAgentCard, installCandidates } from "@/components/settings/install-agent-card";
import { AgentHostSetupActions } from "@/components/settings/agent-host-setup-actions";
import { isHostSetupAgent } from "@/lib/host-setup-agent";
import type { InstallJob } from "@/lib/api";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import {
  isWaitingForPostInstallReadiness,
  useAgentSetup,
  type AgentSetupCheck,
} from "@/hooks/domains/settings/use-agent-setup";
import { AGENTS_BROWSE_SETTINGS_HREF } from "@/lib/settings-discovery/catalog/agents";
import { AgentLogo } from "@/components/agent-logo";
import { AgentLifecycleBadge } from "@/components/settings/agent-lifecycle-badge";
import { AgentSetupFields } from "@/components/onboarding/agent-setup-fields";
import type { AgentSetting, OnboardingAgentDraft } from "@/components/onboarding/agent-settings";
import type { AvailableAgent, CapabilityStatus, ToolStatus } from "@/lib/types/http";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import { Trans, useTranslation } from "react-i18next";

export type { AgentSetting, OnboardingAgentDraft };

function CopyButton({ text }: { text: string }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  const handleCopy = useCallback(async () => {
    if (await copyToClipboard(text)) {
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    }
  }, [text]);

  return (
    <button
      type="button"
      onClick={handleCopy}
      className="p-0.5 cursor-pointer hover:text-foreground text-muted-foreground transition-colors shrink-0 [@media(pointer:coarse)]:min-h-11 [@media(pointer:coarse)]:min-w-11 [@media(max-width:767px)]:min-h-11 [@media(max-width:767px)]:min-w-11"
      aria-label={copied ? t("agents:copied") : t("agents:copyInstallCommand")}
    >
      {copied ? (
        <IconCheck className="h-3 w-3 text-green-500" />
      ) : (
        <IconClipboard className="h-3 w-3" />
      )}
    </button>
  );
}

function StatusPill({ status }: { status: string }) {
  const { t } = useTranslation();
  switch (status) {
    case "auth_required":
      return (
        <span className="flex items-center gap-1 text-xs text-amber-600 dark:text-amber-400">
          <IconLock aria-hidden="true" className="h-3.5 w-3.5" />
          {t("common:noAuth")}
        </span>
      );
    case "not_installed":
      return (
        <span className="flex items-center gap-1 text-xs text-muted-foreground">
          {t("common:notInstalled")}
        </span>
      );
    case "unsupported":
    case "failed":
      return (
        <span className="flex items-center gap-1 text-xs text-red-600 dark:text-red-400">
          <IconAlertTriangle className="h-3.5 w-3.5" />
          {t("common:error")}
        </span>
      );
    case "probing":
      return (
        <span className="flex items-center gap-1 text-xs text-muted-foreground">
          <IconLoader2 className="h-3.5 w-3.5 animate-spin" />
          {t("common:probing")}
        </span>
      );
    case "not_configured":
      return (
        <span className="flex items-center gap-1 text-xs text-muted-foreground">
          {t("common:pending")}
        </span>
      );
    default:
      return (
        <span className="flex items-center gap-1 text-xs text-green-600 dark:text-green-400">
          <IconCheck className="h-3.5 w-3.5" />
          {t("common:installed")}
        </span>
      );
  }
}

function useAgentProfileStatus(profileId?: string) {
  const [profileStatus, setProfileStatus] = useState<{
    profileId?: string;
    status?: CapabilityStatus;
    error: string | null;
  } | null>(null);
  const onStatusChange = useCallback(
    (status: CapabilityStatus | undefined, error: string | null) => {
      setProfileStatus({ profileId, status, error });
    },
    [profileId],
  );
  return {
    profileStatus: profileStatus?.profileId === profileId ? profileStatus : null,
    onStatusChange,
  };
}

function AgentRowTrigger({
  agent,
  status,
  model,
  error,
  authMessage,
}: {
  agent: AvailableAgent;
  status: string;
  model?: string;
  error?: string | null;
  authMessage?: string;
}) {
  const currentModel = model || agent.model_config.default_model;
  const modelName =
    agent.model_config.available_models.find((entry) => entry.id === currentModel)?.name ??
    currentModel;
  const message =
    authMessage ?? (status === "unsupported" || status === "failed" ? error : undefined);
  const showModelPill = status === "ok" && Boolean(modelName);
  return (
    <Tooltip>
      <CollapsibleTrigger asChild>
        <TooltipTrigger asChild>
          <button
            type="button"
            className="flex w-full items-center gap-3 rounded-lg border p-2 text-left cursor-pointer hover:bg-muted/50 transition-colors group"
          >
            <AgentLogo agentName={agent.name} size={28} className="shrink-0" />
            <div className="flex-1 min-w-0">
              <p className="flex min-w-0 flex-wrap items-center gap-2 text-sm font-medium">
                <span className="truncate">{agent.display_name}</span>
                <AgentLifecycleBadge agentName={agent.name} />
              </p>
            </div>
            {showModelPill && (
              <span className="text-[10px] px-1.5 py-0.5 rounded bg-muted text-muted-foreground font-medium truncate max-w-[120px]">
                {modelName}
              </span>
            )}
            <StatusPill status={status} />
            <IconChevronDown
              data-testid="onboarding-agent-chevron"
              className="h-4 w-4 text-muted-foreground motion-safe:transition-transform group-data-[state=open]:rotate-180"
            />
          </button>
        </TooltipTrigger>
      </CollapsibleTrigger>
      {message && <TooltipContent className="max-w-sm">{message}</TooltipContent>}
    </Tooltip>
  );
}

function InstalledAgentRow({
  agent,
  settings,
  isOpen,
  onToggle,
  onUpdateSetting,
  onModelResolutionChange,
  canManage,
  setupCheck,
  onCheckSignIn,
}: {
  agent: AvailableAgent;
  settings: AgentSetting | undefined;
  isOpen: boolean;
  onToggle: (open: boolean) => void;
  onUpdateSetting: (agentName: string, patch: Partial<OnboardingAgentDraft>) => void;
  onModelResolutionChange?: (profileId: string, pending: boolean) => void;
  canManage: boolean;
  setupCheck?: AgentSetupCheck;
  onCheckSignIn: () => Promise<unknown>;
}) {
  const { t } = useTranslation();
  const [hasOpened, setHasOpened] = useState(isOpen);
  const { profileStatus, onStatusChange } = useAgentProfileStatus(settings?.profileId);
  const status = profileStatus?.status ?? agent.model_config.status ?? "ok";
  const error = profileStatus ? profileStatus.error : agent.model_config.error;
  const authMessage =
    status === "auth_required" ? error?.trim() || t("agents:authenticationRequired") : undefined;

  return (
    <Collapsible
      open={isOpen}
      onOpenChange={(open) => {
        if (open) setHasOpened(true);
        onToggle(open);
      }}
    >
      <div className="space-y-2">
        <AgentRowTrigger
          agent={agent}
          status={status}
          model={settings?.draft.model}
          error={error}
          authMessage={authMessage}
        />
        <AgentHostSetupActions
          agentName={agent.name}
          displayName={agent.display_name}
          available={agent.available}
          hostSetup={agent.host_setup}
          loginCommand={agent.login_command}
          canManage={canManage}
          check={setupCheck}
          onCheckSignIn={onCheckSignIn}
          className="sm:shrink-0"
        />
      </div>
      {hasOpened && (
        <CollapsibleContent forceMount hidden={!isOpen}>
          <div className="border border-t-0 rounded-b-lg px-3 pb-3 pt-2">
            {settings ? (
              <AgentSetupFields
                agent={agent}
                setting={settings}
                onChange={(patch) => onUpdateSetting(agent.name, patch)}
                onStatusChange={onStatusChange}
                onModelResolutionChange={onModelResolutionChange}
              />
            ) : (
              authMessage && <p className="text-xs text-muted-foreground">{authMessage}</p>
            )}
          </div>
        </CollapsibleContent>
      )}
    </Collapsible>
  );
}

function OnboardingInstallCard({
  agent,
  job,
  initiatedJobId,
  canManage,
  onInstall,
  setupCheck,
  onCheckSignIn,
}: {
  agent: AvailableAgent;
  job: InstallJob | undefined;
  initiatedJobId: string | undefined;
  canManage: boolean;
  onInstall: (name: string) => void;
  setupCheck: AgentSetupCheck | undefined;
  onCheckSignIn: (name: string) => Promise<unknown>;
}) {
  const jobMatchesInitiatingRow = initiatedJobId !== undefined && job?.job_id === initiatedJobId;
  const waitingForReadiness = isWaitingForPostInstallReadiness(
    agent.name,
    job,
    initiatedJobId,
    agent.host_setup,
  );
  const showHostSetup = agent.available || waitingForReadiness;
  return (
    <InstallAgentCard
      agent={agent}
      job={agent.available && !jobMatchesInitiatingRow ? undefined : job}
      onInstall={agent.available || waitingForReadiness || !canManage ? undefined : onInstall}
      scriptSlot={
        <>
          {!showHostSetup && agent.install_script && (
            <div className="flex min-w-0 items-center gap-1">
              <code className="min-w-0 truncate font-mono text-[10px] text-muted-foreground">
                {agent.install_script}
              </code>
              <CopyButton text={agent.install_script} />
            </div>
          )}
          {showHostSetup && (
            <div className="border-t pt-2">
              <AgentHostSetupActions
                agentName={agent.name}
                displayName={agent.display_name}
                available={agent.available}
                hostSetup={agent.host_setup}
                loginCommand={agent.login_command}
                canManage={canManage}
                check={waitingForReadiness ? { status: "checking" } : setupCheck}
                onCheckSignIn={() => onCheckSignIn(agent.name)}
              />
            </div>
          )}
        </>
      }
    />
  );
}

function NotInstalledItems({
  agents,
  tools,
  hasInstalledAgents,
  installJobs,
  initiatedInstallJobIds,
  onInstall,
  setupChecks,
  onCheckSignIn,
}: {
  agents: AvailableAgent[];
  tools: ToolStatus[];
  hasInstalledAgents: boolean;
  installJobs: Record<string, InstallJob>;
  initiatedInstallJobIds: Record<string, string>;
  onInstall: (name: string) => void;
  setupChecks: Record<string, AgentSetupCheck>;
  onCheckSignIn: (name: string) => Promise<unknown>;
}) {
  const { t } = useTranslation();
  const canManage = useIsAdmin();
  if (agents.length === 0 && tools.length === 0) return null;
  return (
    <>
      {(agents.length > 0 || hasInstalledAgents) && (
        <div className="flex flex-wrap items-center justify-between gap-3">
          {!hasInstalledAgents ? (
            <p className="text-sm">{t("common:onboardingNoInstalledAgents")}</p>
          ) : (
            <p className="text-xs text-muted-foreground mt-1">{t("common:notYetInstalled")}</p>
          )}
          {canManage && agents.length > 0 && (
            <Button asChild>
              <Link href={AGENTS_BROWSE_SETTINGS_HREF}>
                <IconDownload aria-hidden="true" />
                {t("agents:installAgents")}
              </Link>
            </Button>
          )}
        </div>
      )}
      {agents.map((agent) => (
        <OnboardingInstallCard
          key={agent.name}
          agent={agent}
          job={installJobs[agent.name]}
          initiatedJobId={initiatedInstallJobIds[agent.name]}
          canManage={canManage}
          onInstall={onInstall}
          setupCheck={setupChecks[agent.name]}
          onCheckSignIn={onCheckSignIn}
        />
      ))}
      {tools.map((tool) => (
        <div
          key={tool.name}
          className="flex w-full items-center gap-3 rounded-lg border border-dashed p-2"
        >
          <IconDownload className="h-7 w-7 p-1 text-muted-foreground opacity-60 shrink-0" />
          <div className="flex-1 min-w-0">
            <p className="text-sm font-medium text-muted-foreground truncate">
              {tool.display_name}
            </p>
            <p className="text-[10px] text-muted-foreground break-words">{tool.description}</p>
            {tool.install_script && (
              <div className="flex items-center gap-1 mt-0.5 min-w-0">
                <code className="text-[10px] text-muted-foreground font-mono truncate min-w-0">
                  {tool.install_script}
                </code>
                <CopyButton text={tool.install_script} />
              </div>
            )}
          </div>
          {tool.info_url && (
            <a
              href={tool.info_url}
              target="_blank"
              rel="noopener noreferrer"
              className="text-muted-foreground hover:text-foreground shrink-0 cursor-pointer"
            >
              <IconExternalLink className="h-3.5 w-3.5" />
            </a>
          )}
        </div>
      ))}
    </>
  );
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

  if (loading) {
    return (
      <div className="flex flex-col items-center justify-center h-full gap-3 text-sm text-muted-foreground">
        <IconLoader2 className="h-6 w-6 animate-spin" />
        {t("common:discoveringAgents")}
      </div>
    );
  }

  const actuallyInstalledAgents = availableAgents.filter((a) => a.available);
  const initiatedInstallMatches = (agent: AvailableAgent) => {
    if (!isHostSetupAgent(agent.name)) return false;
    const initiatedJobId = setup.initiatedInstallJobIds[agent.name];
    return initiatedJobId !== undefined && setup.installJobs[agent.name]?.job_id === initiatedJobId;
  };
  const installedAgents = actuallyInstalledAgents.filter((agent) => {
    return !initiatedInstallMatches(agent);
  });
  const notInstalledAgents = [
    ...installCandidates(availableAgents),
    ...actuallyInstalledAgents.filter(initiatedInstallMatches),
  ];
  const notInstalledTools = tools.filter((t) => !t.available);

  return (
    <div className="space-y-3">
      <div className="grid grid-cols-1 gap-2">
        {installedAgents.map((agent) => (
          <InstalledAgentRow
            key={agent.name}
            agent={agent}
            settings={agentSettings[agent.name]}
            isOpen={openAgent === agent.name}
            onToggle={(isOpen) => setOpenAgent(isOpen ? agent.name : null)}
            onUpdateSetting={onUpdateSetting}
            onModelResolutionChange={onModelResolutionChange}
            canManage={canManage}
            setupCheck={setup.checks[agent.name]}
            onCheckSignIn={() => setup.checkSignIn(agent.name)}
          />
        ))}
        <NotInstalledItems
          hasInstalledAgents={installedAgents.length > 0}
          agents={notInstalledAgents}
          tools={notInstalledTools}
          installJobs={setup.installJobs}
          initiatedInstallJobIds={setup.initiatedInstallJobIds}
          onInstall={setup.install}
          setupChecks={setup.checks}
          onCheckSignIn={setup.checkSignIn}
        />
      </div>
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
