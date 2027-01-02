"use client";

import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { IconDownload, IconLoader2 } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { AgentLogo } from "@/components/agent-logo";
import { SettingsRow } from "@/components/settings/settings-group";
import { settingsActionClassName } from "@/components/settings/settings-control";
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
      className={settingsActionClassName("cursor-pointer")}
      data-testid={`install-button-${agentName}`}
    >
      {btn.icon === "spinner" ? (
        <IconLoader2 className="size-3.5 animate-spin" aria-hidden="true" />
      ) : (
        <IconDownload className="size-3.5" aria-hidden="true" />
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
 * The Install button, or nothing.
 *
 * Installing an agent is an org.config.manage write, so a caller without the
 * scope is offered no button; an agent with no install script or local-install
 * action has nothing to run.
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

function InstallLog({ agentName, job }: { agentName: string; job: InstallJob | undefined }) {
  const status: InstallStatus = job?.status ?? "idle";
  const failed = status === "failed";
  const showLog = Boolean(job?.output) && (status === "queued" || status === "running" || failed);
  if (!showLog) return null;
  return (
    <pre
      data-testid={`install-log-${agentName}`}
      className={
        "max-h-40 overflow-auto whitespace-pre-wrap wrap-anywhere rounded-md px-2 py-1.5 font-mono text-xs " +
        (failed ? "bg-destructive/10 text-destructive" : "bg-muted text-muted-foreground")
      }
    >
      {job?.output}
    </pre>
  );
}

function agentDescription(agent: AvailableAgent, t: (key: string) => string): string {
  if (agent.name === "minimax-acp") return t("agents:minimaxDescription");
  return agent.description ?? "";
}

/** One agent row in the install catalogue. */
export function InstallAgentCard({
  agent,
  job,
  scriptSlot,
  onInstall,
}: {
  agent: AvailableAgent;
  job: InstallJob | undefined;
  /** The script or host-setup content, rendered below the agent name. */
  scriptSlot?: React.ReactNode;
  /** Absent for a caller without org.config.manage. */
  onInstall?: (name: string) => void;
}) {
  const { t } = useTranslation();
  const status: InstallStatus = job?.status ?? "idle";
  const failed = status === "failed";
  const description = agentDescription(agent, t);
  return (
    <div data-testid={`install-card-${agent.name}`}>
      <SettingsRow
        controlWidth="auto"
        className="py-3"
        label={
          <span className="flex min-w-0 flex-wrap items-center gap-2">
            <AgentLogo agentName={agent.name} size={20} className="shrink-0" />
            <h4 className="min-w-0 break-words font-medium">{agent.display_name}</h4>
            <span
              className="text-[10px] text-muted-foreground"
              data-testid={`install-provider-${agent.name}`}
            >
              {agent.name}
            </span>
          </span>
        }
        description={
          <div className="min-w-0 space-y-2">
            {description && <p className="text-xs text-muted-foreground">{description}</p>}
            {scriptSlot}
            <InstallLog agentName={agent.name} job={job} />
            {failed && job?.error && (
              <p
                role="alert"
                className="text-xs text-destructive wrap-anywhere"
                data-testid={`install-error-${agent.name}`}
              >
                {job.error}
              </p>
            )}
          </div>
        }
        control={<InstallAction agent={agent} status={status} onInstall={onInstall} />}
      />
    </div>
  );
}
