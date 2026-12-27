"use client";

import { useCallback, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconCheck, IconClipboard, IconDownload, IconExternalLink } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Card, CardContent } from "@kandev/ui/card";
import { useAppStore } from "@/components/state-provider";
import { InstallAgentCard, installCandidates } from "@/components/settings/install-agent-card";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { useAgentDiscovery } from "@/hooks/domains/settings/use-agent-discovery";
import { useAvailableAgents } from "@/hooks/domains/settings/use-available-agents";
import { listAgentDiscovery, listAvailableAgents } from "@/lib/api";
import type { InstallJob } from "@/lib/api";
import {
  isWaitingForPostInstallReadiness,
  useAgentSetup,
  type AgentSetupCheck,
} from "@/hooks/domains/settings/use-agent-setup";
import { isHostSetupAgent } from "@/lib/host-setup-agent";
import { isHostSetupAgent } from "@/lib/host-setup-agent";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import type { AvailableAgent, ToolStatus } from "@/lib/types/http";
import { AgentHostSetupActions } from "@/components/settings/agent-host-setup-actions";

export { enqueueAgentInstall } from "@/hooks/domains/settings/use-agent-setup";

function useCopyCommand() {
  const [copiedValue, setCopiedValue] = useState<string | null>(null);
  const copy = useCallback(async (text: string) => {
    if (await copyToClipboard(text)) {
      setCopiedValue(text);
      setTimeout(() => setCopiedValue(null), 2000);
    }
  }, []);
  return { copiedValue, copy };
}

function CopyButton({
  text,
  copiedValue,
  onCopy,
}: {
  text: string;
  copiedValue: string | null;
  onCopy: (text: string) => void;
}) {
  const { t } = useTranslation();
  const isCopied = copiedValue === text;
  return (
    <Button
      variant="ghost"
      size="sm"
      className="h-7 w-7 p-0 shrink-0 max-md:size-11 [@media(pointer:coarse)]:size-11"
      aria-label={isCopied ? t("agents:copied") : t("agents:copyInstallCommand")}
      onClick={() => onCopy(text)}
    >
      {isCopied ? (
        <IconCheck className="h-3.5 w-3.5 text-green-500" />
      ) : (
        <IconClipboard className="h-3.5 w-3.5 text-muted-foreground" />
      )}
    </Button>
  );
}

function InstallGuidance({
  agent,
  copiedValue,
  onCopy,
}: {
  agent: AvailableAgent;
  copiedValue: string | null;
  onCopy: (text: string) => void;
}) {
  const { t } = useTranslation();
  if (agent.install_script) {
    return (
      <div className="flex items-center gap-1 rounded-md bg-muted px-2 py-1.5 font-mono text-xs">
        <code className="flex-1 truncate">{agent.install_script}</code>
        <CopyButton text={agent.install_script} copiedValue={copiedValue} onCopy={onCopy} />
      </div>
    );
  }
  if (agent.supports_local_install) {
    return (
      <div className="space-y-1">
        <p className="text-xs text-muted-foreground">{t("agents:localInstallHint")}</p>
        {agent.name === "antigravity-acp" && (
          <a
            href="https://antigravity.google/docs/cli"
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex min-h-11 items-center gap-1 text-xs text-primary underline underline-offset-4 cursor-pointer"
            data-testid="antigravity-cli-setup-guide"
          >
            <IconExternalLink className="h-3 w-3" />
            {t("agents:antigravityCLISetupGuide")}
          </a>
        )}
      </div>
    );
  }
  return null;
}

function InstallCard({
  agent,
  copiedValue,
  onCopy,
  job,
  onInstall,
  setupCheck,
  onCheckSignIn,
  canManage,
  initiatedJobId,
}: {
  agent: AvailableAgent;
  copiedValue: string | null;
  onCopy: (text: string) => void;
  job: InstallJob | undefined;
  onInstall?: (name: string) => void;
  setupCheck?: AgentSetupCheck;
  onCheckSignIn: (name: string) => Promise<unknown>;
  canManage: boolean;
  initiatedJobId?: string;
}) {
  const waitingForReadiness = isWaitingForPostInstallReadiness(
    agent.name,
    job,
    initiatedJobId,
    agent.host_setup,
  );
  const showHostSetup = agent.available || waitingForReadiness;
  const hostSetupCheck = waitingForReadiness ? { status: "checking" as const } : setupCheck;
  return (
    <InstallAgentCard
      agent={agent}
      job={job}
      onInstall={agent.available || waitingForReadiness ? undefined : onInstall}
      scriptSlot={
        <>
          {!showHostSetup && (
            <InstallGuidance agent={agent} copiedValue={copiedValue} onCopy={onCopy} />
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
                check={hostSetupCheck}
                onCheckSignIn={() => onCheckSignIn(agent.name)}
              />
            </div>
          )}
        </>
      }
    />
  );
}

function ToolInstallCard({
  tool,
  copiedValue,
  onCopy,
}: {
  tool: ToolStatus;
  copiedValue: string | null;
  onCopy: (text: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <Card className="border-dashed">
      <CardContent className="py-4 flex flex-col gap-2">
        <div className="flex items-center gap-2">
          <IconDownload className="h-5 w-5 text-muted-foreground shrink-0" />
          <h4 className="font-medium">{tool.display_name}</h4>
          {tool.available && (
            <span className="flex items-center gap-1 text-xs text-green-600 dark:text-green-400">
              <IconCheck className="h-3.5 w-3.5" />
              {t("agents:installed")}
            </span>
          )}
        </div>
        {tool.description && <p className="text-xs text-muted-foreground">{tool.description}</p>}
        {!tool.available && tool.install_script && (
          <div className="flex items-center gap-1 rounded-md bg-muted px-2 py-1.5 font-mono text-xs">
            <code className="flex-1 truncate">{tool.install_script}</code>
            <CopyButton text={tool.install_script} copiedValue={copiedValue} onCopy={onCopy} />
          </div>
        )}
        {tool.info_url && (
          <a
            href={tool.info_url}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 text-xs text-muted-foreground hover:text-foreground cursor-pointer"
          >
            <IconExternalLink className="h-3 w-3" />
            {tool.info_url}
          </a>
        )}
      </CardContent>
    </Card>
  );
}

/**
 * Install state is held in the store (driven by WS events
 * agent.install.{started,output,finished}). This hook:
 *   - Rehydrates jobs on mount so a page reload picks up in-flight installs.
 *   - Calls onSuccess() when an install finishes so the catalogue refreshes.
 *   - Exposes handleInstall(name) which POSTs to enqueue (idempotent on the
 *     server: clicking again while running returns the same job_id).
 */
function useInstallAgent(onSuccess: () => Promise<void>) {
  return useAgentSetup(onSuccess);
}

/** The install catalogue: every not-yet-installed agent and companion tool. */
export function AgentInstallCatalog({ agentHint }: { agentHint?: string }) {
  const { t } = useTranslation();
  const { copiedValue, copy } = useCopyCommand();
  const { items: availableAgents, tools } = useAvailableAgents();
  useAgentDiscovery();
  const setAgentDiscovery = useAppStore((state) => state.setAgentDiscovery);
  const setAvailableAgents = useAppStore((state) => state.setAvailableAgents);

  const refresh = useCallback(async () => {
    const [discoveryResp, availableResp] = await Promise.all([
      listAgentDiscovery({ cache: "no-store" }),
      listAvailableAgents({ cache: "no-store" }),
    ]);
    setAgentDiscovery(discoveryResp.agents);
    setAvailableAgents(availableResp.agents, availableResp.tools ?? []);
  }, [setAgentDiscovery, setAvailableAgents]);

  const setup = useInstallAgent(refresh);
  const { installJobs, initiatedInstallJobIds } = setup;
  // Installing an agent is POST /agent-install/:name, an org.config.manage
  // write. The catalog stays readable; the install buttons do not render.
  const canManage = useIsAdmin();

  const orderedInstallRows = useMemo(() => {
    const candidates = installCandidates(availableAgents);
    const initiatedHostSetupAgents = availableAgents.filter((agent) => {
      if (!agent.available || !isHostSetupAgent(agent.name)) return false;
      const initiatedJobId = initiatedInstallJobIds[agent.name];
      return initiatedJobId !== undefined && installJobs[agent.name]?.job_id === initiatedJobId;
    });
    const rows = [...candidates, ...initiatedHostSetupAgents];
    if (!agentHint) return rows;
    const preferredAgent = rows.find((agent) => agent.name === agentHint);
    return preferredAgent
      ? [preferredAgent, ...rows.filter((agent) => agent.name !== agentHint)]
      : rows;
  }, [agentHint, availableAgents, initiatedInstallJobIds, installJobs]);
  const notInstalledTools = tools.filter((tool: ToolStatus) => !tool.available);

  if (orderedInstallRows.length === 0 && notInstalledTools.length === 0) {
    return (
      <Card>
        <CardContent className="py-8 text-center">
          <p className="text-sm text-muted-foreground">{t("agents:everythingInstalled")}</p>
        </CardContent>
      </Card>
    );
  }

  return (
    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-5">
      {orderedInstallRows.map((agent) => (
        <InstallCard
          key={agent.name}
          agent={agent}
          copiedValue={copiedValue}
          onCopy={copy}
          job={installJobs[agent.name]}
          onInstall={canManage ? setup.install : undefined}
          setupCheck={setup.checks[agent.name]}
          onCheckSignIn={setup.checkSignIn}
          canManage={canManage}
          initiatedJobId={initiatedInstallJobIds[agent.name]}
        />
      ))}
      {notInstalledTools.map((tool) => (
        <ToolInstallCard key={tool.name} tool={tool} copiedValue={copiedValue} onCopy={copy} />
      ))}
    </div>
  );
}
