"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { AgentSignInAction } from "@/components/settings/agent-sign-in-action";
import { TaskCreateDialogSupportingNotice } from "@/components/task-create-dialog-supporting-notice";
import { useAppStore } from "@/components/state-provider";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { useRefreshAvailableAgents } from "@/hooks/domains/settings/use-available-agents";
import {
  useTaskSignInCoverage,
  type TaskSignInContext,
} from "@/hooks/domains/settings/use-task-sign-in-coverage";
import { probeAgentCapabilities } from "@/lib/api";

type Props = TaskSignInContext & {
  agentName: string;
  triggerId: string;
  executorHint?: string | null;
  executorSourceNotice?: string | null;
};

/** Probes the agent again after its sign-in surface closes. */
function useCapabilityRecheck(agentName: string) {
  const refresh = useRefreshAvailableAgents();
  const [status, setStatus] = useState<"idle" | "checking" | "failed">("idle");
  const recheck = async () => {
    setStatus("checking");
    try {
      await probeAgentCapabilities(agentName);
      await refresh();
      setStatus("idle");
    } catch {
      setStatus("failed");
    }
  };
  return { status, recheck };
}

/**
 * Footer sign-in for agents whose capability probe reports a missing login.
 * Claude and Codex use their host check instead.
 */
export function TaskCreateDialogAgentSignIn({
  agentName,
  triggerId,
  executorHint,
  executorSourceNotice,
  ...context
}: Props) {
  const { t } = useTranslation();
  const canManage = useIsAdmin();
  const covered = useTaskSignInCoverage(context);
  const agent = useAppStore((state) =>
    state.availableAgents.items.find((candidate) => candidate.name === agentName),
  );
  const { status, recheck } = useCapabilityRecheck(agentName);
  const signedOut = covered && agent?.model_config.status === "auth_required";
  const visible = signedOut || status !== "idle";
  return (
    <>
      {agent && covered && (
        // Stays mounted while the status changes, so an open sign-in keeps its state.
        <div
          className={
            visible
              ? "flex w-full min-w-0 flex-wrap items-center gap-x-2 gap-y-1 max-md:justify-between"
              : "contents"
          }
          data-testid={visible ? "task-agent-host-setup" : undefined}
        >
          {visible && (
            <span
              className="text-xs text-muted-foreground"
              data-testid="task-agent-host-setup-message"
            >
              {t("agents:taskHostSetupNotSignedIn", { name: agent.display_name })}
            </span>
          )}
          <AgentSignInAction
            agentName={agent.name}
            displayName={agent.display_name}
            canManage={canManage}
            showSignIn={signedOut && status !== "checking"}
            checking={status === "checking"}
            checkFailed={status === "failed"}
            loginCommand={agent.login_command}
            runtimeVariant={agent.model_config.runtime_variant}
            onCheckSignIn={recheck}
            onSignedIn={recheck}
            getFallbackFocus={() => document.getElementById(triggerId)}
          />
        </div>
      )}
      <TaskCreateDialogSupportingNotice
        executorHint={visible ? null : executorHint}
        executorSourceNotice={executorSourceNotice}
      />
    </>
  );
}
