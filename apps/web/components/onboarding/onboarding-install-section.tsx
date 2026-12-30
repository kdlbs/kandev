"use client";

import { useCallback, useState } from "react";
import {
  IconCheck,
  IconChevronRight,
  IconClipboard,
  IconDownload,
  IconExternalLink,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@kandev/ui/collapsible";
import Link from "@/components/routing/app-link";
import { InstallAgentCard } from "@/components/settings/install-agent-card";
import { AgentHostSetupActions } from "@/components/settings/agent-host-setup-actions";
import {
  isWaitingForPostInstallReadiness,
  type AgentSetupCheck,
} from "@/hooks/domains/settings/use-agent-setup";
import { AGENTS_BROWSE_SETTINGS_HREF } from "@/lib/settings-discovery/catalog/agents";
import type { InstallJob } from "@/lib/api";
import type { AvailableAgent, ToolStatus } from "@/lib/types/http";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import { cn } from "@/lib/utils";
import { useTranslation } from "react-i18next";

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

function ToolRow({ tool }: { tool: ToolStatus }) {
  return (
    <div className="flex w-full items-center gap-3 rounded-lg border border-dashed p-2">
      <IconDownload className="h-7 w-7 p-1 text-muted-foreground opacity-60 shrink-0" />
      <div className="flex-1 min-w-0">
        <p className="text-sm font-medium text-muted-foreground truncate">{tool.display_name}</p>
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
  );
}

export function OnboardingInstallSection({
  hasInstalledAgents,
  initiatedInstallActive,
  agents,
  tools,
  canManage,
  installJobs,
  initiatedInstallJobIds,
  onInstall,
  setupChecks,
  onCheckSignIn,
}: {
  hasInstalledAgents: boolean;
  initiatedInstallActive: boolean;
  agents: AvailableAgent[];
  tools: ToolStatus[];
  canManage: boolean;
  installJobs: Record<string, InstallJob>;
  initiatedInstallJobIds: Record<string, string>;
  onInstall: (name: string) => void;
  setupChecks: Record<string, AgentSetupCheck>;
  onCheckSignIn: (name: string) => Promise<unknown>;
}) {
  const { t } = useTranslation();
  const [userOpen, setUserOpen] = useState<boolean | null>(null);
  // An active install opens the section by default only; the user's choice wins once made.
  const defaultOpen = !hasInstalledAgents || initiatedInstallActive;
  const open = userOpen ?? defaultOpen;
  return (
    <Collapsible open={open} onOpenChange={setUserOpen}>
      <CollapsibleTrigger asChild>
        <button
          type="button"
          className="flex min-h-9 cursor-pointer items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground max-md:min-h-[44px] [@media(pointer:coarse)]:min-h-[44px]"
          data-testid="onboarding-install-more-trigger"
        >
          <IconChevronRight
            aria-hidden="true"
            className={cn("size-4 shrink-0 motion-safe:transition-transform", open && "rotate-90")}
          />
          {hasInstalledAgents ? t("agents:installMoreAgents") : t("agents:installFirstAgent")}
        </button>
      </CollapsibleTrigger>
      <CollapsibleContent className="mt-3 space-y-3">
        {canManage && agents.length > 0 && (
          <div className="flex justify-end">
            <Button asChild variant="outline">
              <Link href={AGENTS_BROWSE_SETTINGS_HREF}>
                <IconDownload aria-hidden="true" />
                {t("agents:installAgents")}
              </Link>
            </Button>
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
          <ToolRow key={tool.name} tool={tool} />
        ))}
      </CollapsibleContent>
    </Collapsible>
  );
}
