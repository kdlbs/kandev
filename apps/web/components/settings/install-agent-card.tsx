"use client";

import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { IconDownload, IconLoader2 } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Card, CardContent } from "@kandev/ui/card";
import { AgentLogo } from "@/components/agent-logo";
import type { InstallJob } from "@/lib/api";
import type { AvailableAgent } from "@/lib/types/http";

type InstallStatus = InstallJob["status"] | "idle";

/**
 * The install-job `status` values are the wire enum; only the button labels are
 * copy. The rule never inspects this function (`mode: "jsx-only"` skips a
 * non-JSX body), so the labels are resolved through `t` at render.
 */
function installButtonContent(
  t: TFunction,
  status: InstallStatus,
  agentName: string,
): {
  icon: "spinner" | "download";
  label: string;
} {
  switch (status) {
    case "queued":
      return { icon: "spinner", label: t("agents:installQueued") };
    case "running":
      return { icon: "spinner", label: t("agents:installing") };
    case "failed":
      return { icon: "download", label: t("agents:retry") };
    default:
      return {
        icon: "download",
        label:
          agentName === "antigravity-acp" ? t("agents:antigravityInstallCLI") : t("agents:install"),
      };
  }
}

function InstallButton({
  agentName,
  status,
  onInstall,
}: {
  agentName: string;
  status: InstallStatus;
  onInstall: (name: string) => void;
}) {
  const { t } = useTranslation();
  const isInFlight = status === "queued" || status === "running";
  const btn = installButtonContent(t, status, agentName);
  return (
    <Button
      variant="outline"
      onClick={() => onInstall(agentName)}
      disabled={isInFlight}
      className="ml-auto h-auto min-h-7 max-w-full whitespace-normal py-0.5 [@media(max-width:767px)]:min-h-11 [@media(pointer:coarse)]:min-h-11"
      data-testid={`install-button-${agentName}`}
    >
      {btn.icon === "spinner" ? (
        <IconLoader2 className="size-3.5 animate-spin" />
      ) : (
        <IconDownload className="size-3.5" />
      )}
      {btn.label}
    </Button>
  );
}

/** Reports whether an agent has an install script or a local-install action. */
export function canInstallAgent(agent: AvailableAgent): boolean {
  if (agent.name === "gemini" || agent.name === "cursor-acp") return false;
  return Boolean(agent.install_script || agent.supports_local_install);
}

const featuredAgents = [
  "claude-acp",
  "codex-acp",
  "codex-app-server",
  "opencode-acp",
  "copilot-acp",
  "antigravity-acp",
  "grok-acp",
];

export function installCandidates(agents: AvailableAgent[], hint?: string) {
  const rank = (name: string) => {
    if (name === hint) return -1;
    const index = featuredAgents.indexOf(name);
    return index < 0 ? featuredAgents.length : index;
  };
  return agents
    .filter((agent) => !agent.available && canInstallAgent(agent))
    .sort((a, b) => rank(a.name) - rank(b.name));
}

/**
 * Card shown under "Available to Install" on the Agents settings page. While a
 * job is queued/running it shows a live log streamed via the agent.install.*
 * WS events. On failure it surfaces the install script's output + error.
 */
/**
 * The Install button, or nothing.
 *
 * Installing an agent is an org.config.manage write, so a caller without the
 * scope is offered no button; an agent with no install script or local-install
 * action has nothing to run. Its own component so the branches do not count
 * against InstallAgentCard's complexity ceiling.
 */
function InstallAction({
  agent,
  status,
  onInstall,
}: {
  agent: AvailableAgent;
  status: InstallStatus;
  onInstall?: (name: string) => void;
}) {
  if (!canInstallAgent(agent) || !onInstall) return null;
  return <InstallButton agentName={agent.name} status={status} onInstall={onInstall} />;
}

export function InstallAgentCard({
  agent,
  job,
  scriptSlot,
  onInstall,
}: {
  agent: AvailableAgent;
  job: InstallJob | undefined;
  /** The copy-and-script row, rendered below the agent name by the parent. */
  scriptSlot?: React.ReactNode;
  /** Absent for a caller without org.config.manage. Installing an agent is a
   *  write; the card still renders so they can see what is available. */
  onInstall?: (name: string) => void;
}) {
  const { t } = useTranslation();
  const description =
    agent.name === "minimax-acp" ? t("agents:minimaxDescription") : agent.description;
  const status: InstallStatus = job?.status ?? "idle";
  const failed = status === "failed";
  const showLog = Boolean(job?.output) && (status === "queued" || status === "running" || failed);

  return (
    <Card className="min-w-0 border-dashed" data-testid={`install-card-${agent.name}`}>
      <CardContent className="py-4 flex flex-1 flex-col gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <div className="flex min-w-0 items-center gap-2">
            <AgentLogo agentName={agent.name} size={20} className="shrink-0" />
            <h4 className="truncate font-medium">{agent.display_name}</h4>
          </div>
          <InstallAction agent={agent} status={status} onInstall={onInstall} />
        </div>
        {description && <p className="text-xs text-muted-foreground line-clamp-2">{description}</p>}
        {scriptSlot}
        {showLog && (
          <pre
            data-testid={`install-log-${agent.name}`}
            className={
              "max-h-40 overflow-auto whitespace-pre-wrap wrap-anywhere rounded-md px-2 py-1.5 font-mono text-xs " +
              (failed ? "bg-destructive/10 text-destructive" : "bg-muted text-muted-foreground")
            }
          >
            {job?.output}
          </pre>
        )}
        {failed && job?.error && (
          <p
            role="alert"
            className="text-xs text-destructive wrap-anywhere"
            data-testid={`install-error-${agent.name}`}
          >
            {job.error}
          </p>
        )}
      </CardContent>
    </Card>
  );
}
