"use client";

import { useCallback, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  IconCheck,
  IconClipboard,
  IconDownload,
  IconExternalLink,
  IconSearch,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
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
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import type { AvailableAgent, ToolStatus } from "@/lib/types/http";
import { AgentHostSetupActions } from "@/components/settings/agent-host-setup-actions";
import { SettingsGroup, SettingsRow } from "@/components/settings/settings-group";
import { SettingsDisclosureRow } from "@/components/settings/settings-disclosure-row";
import { settingsControlClassName } from "@/components/settings/settings-control";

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
      type="button"
      variant="ghost"
      size="icon"
      className="shrink-0 cursor-pointer"
      aria-label={isCopied ? t("agents:copied") : t("agents:copyInstallCommand")}
      onClick={() => onCopy(text)}
    >
      {isCopied ? (
        <IconCheck className="size-3.5 text-green-500" />
      ) : (
        <IconClipboard className="size-3.5 text-muted-foreground" />
      )}
    </Button>
  );
}

function InstallScript({
  script,
  copiedValue,
  onCopy,
}: {
  script: string;
  copiedValue: string | null;
  onCopy: (text: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingsDisclosureRow label={t("agents:showInstallScript")} testId="install-script-disclosure">
      <div className="flex min-w-0 items-start gap-1 rounded-md bg-muted px-2 py-1.5">
        <code className="min-w-0 flex-1 whitespace-pre-wrap break-all font-mono text-xs">
          {script}
        </code>
        <CopyButton text={script} copiedValue={copiedValue} onCopy={onCopy} />
      </div>
    </SettingsDisclosureRow>
  );
}

function LocalInstallHint({ agent }: { agent: AvailableAgent }) {
  const { t } = useTranslation();
  if (!agent.supports_local_install) return null;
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
          <IconExternalLink className="size-3" />
          {t("agents:antigravityCLISetupGuide")}
        </a>
      )}
    </div>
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
  if (agent.install_script) {
    return (
      <InstallScript script={agent.install_script} copiedValue={copiedValue} onCopy={onCopy} />
    );
  }
  return <LocalInstallHint agent={agent} />;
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
        showHostSetup ? (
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
        ) : (
          <InstallGuidance agent={agent} copiedValue={copiedValue} onCopy={onCopy} />
        )
      }
    />
  );
}

function ToolControl({ tool }: { tool: ToolStatus }) {
  const { t } = useTranslation();
  if (tool.available) {
    return (
      <span className="flex items-center gap-1 text-xs text-green-600 dark:text-green-400">
        <IconCheck className="size-3.5" aria-hidden="true" />
        {t("agents:installed")}
      </span>
    );
  }
  if (!tool.info_url) return null;
  return (
    <a
      href={tool.info_url}
      target="_blank"
      rel="noopener noreferrer"
      className="inline-flex items-center gap-1 text-xs text-muted-foreground hover:text-foreground cursor-pointer"
    >
      <IconExternalLink className="size-3" aria-hidden="true" />
      {tool.info_url}
    </a>
  );
}

function ToolInstallRow({
  tool,
  copiedValue,
  onCopy,
}: {
  tool: ToolStatus;
  copiedValue: string | null;
  onCopy: (text: string) => void;
}) {
  return (
    <div data-testid={`install-tool-${tool.name}`}>
      <SettingsRow
        label={
          <span className="flex min-w-0 items-center gap-2">
            <IconDownload className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
            <span className="text-sm font-medium">{tool.display_name}</span>
          </span>
        }
        description={
          <div className="min-w-0 space-y-2">
            {tool.description && (
              <p className="text-xs text-muted-foreground">{tool.description}</p>
            )}
            {!tool.available && tool.install_script && (
              <InstallScript
                script={tool.install_script}
                copiedValue={copiedValue}
                onCopy={onCopy}
              />
            )}
          </div>
        }
        control={<ToolControl tool={tool} />}
      />
    </div>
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
  const [search, setSearch] = useState("");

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
  const query = search.trim().toLowerCase();
  const matches = (name: string, displayName: string, description?: string) =>
    !query ||
    [name, displayName, description ?? ""].some((value) => value.toLowerCase().includes(query));
  const visibleAgents = orderedInstallRows.filter((agent) =>
    matches(agent.name, agent.display_name, agent.description),
  );
  const visibleTools = notInstalledTools.filter((tool) =>
    matches(tool.name, tool.display_name, tool.description),
  );
  const nothingToInstall = orderedInstallRows.length === 0 && notInstalledTools.length === 0;
  let emptyMessage: string | null = null;
  if (nothingToInstall) emptyMessage = t("agents:everythingInstalled");
  else if (visibleAgents.length === 0 && visibleTools.length === 0) {
    emptyMessage = t("agents:noMatchingAgents");
  }

  return (
    <div className="space-y-4">
      <div className="relative w-full sm:w-80">
        <IconSearch
          className="pointer-events-none absolute left-2 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground"
          aria-hidden="true"
        />
        <Input
          type="search"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          placeholder={t("agents:searchAgents")}
          aria-label={t("agents:searchAgents")}
          className={settingsControlClassName("w-full pl-7")}
          data-testid="install-agent-search"
        />
      </div>
      <SettingsGroup title={t("agents:availableToInstall")}>
        {emptyMessage ? (
          <p className="py-6 text-center text-sm text-muted-foreground">{emptyMessage}</p>
        ) : (
          <>
            {visibleAgents.map((agent) => (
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
            {visibleTools.map((tool) => (
              <ToolInstallRow key={tool.name} tool={tool} copiedValue={copiedValue} onCopy={copy} />
            ))}
          </>
        )}
      </SettingsGroup>
    </div>
  );
}
