"use client";

import { useEffect, useRef, useState } from "react";
import { evaluateEnvironmentSetupReadiness } from "@/lib/api/domains/environment-setup-api";
import type { EnvironmentSetupReadinessState } from "@/lib/api/domains/environment-setup-api";

export type AgentCredentialState = EnvironmentSetupReadinessState | "error" | "loading";

export function isCredentialUsable(state: AgentCredentialState | undefined): boolean {
  return (
    state === "ready" ||
    state === "failed" ||
    state === "changed" ||
    state === "stale" ||
    state === "untested"
  );
}

export function useAgentCredentialStates(
  profileId: string,
  workspaceId: string | null,
  agentIds: string[],
  enabled: boolean,
) {
  const [states, setStates] = useState<Record<string, AgentCredentialState>>({});
  const [retryToken, setRetryToken] = useState(0);
  const requestSeq = useRef(0);
  const key = `${workspaceId ?? ""}:${agentIds.slice().sort().join(",")}`;
  useEffect(() => {
    const requestId = ++requestSeq.current;
    if (!enabled || !workspaceId || agentIds.length === 0) {
      setStates({});
      return;
    }
    let cancelled = false;
    setStates(Object.fromEntries(agentIds.map((agentId) => [agentId, "loading" as const])));
    Promise.all(
      agentIds.map((agentId) =>
        evaluateEnvironmentSetupReadiness(profileId, {
          workspace_id: workspaceId,
          workflow_id: "",
          agent_profile_id: agentId,
          executor_profile_id: profileId,
        })
          .then((response) => {
            const entry = response.agents.find((agent) => agent.agent_profile_id === agentId);
            return [agentId, entry?.state ?? "error"] as const;
          })
          .catch(() => [agentId, "error"] as const),
      ),
    ).then((entries) => {
      if (cancelled || requestId !== requestSeq.current) return;
      setStates(Object.fromEntries(entries));
    });
    return () => {
      cancelled = true;
    };
  }, [agentIds, enabled, key, profileId, retryToken, workspaceId]);
  return { states, retry: () => setRetryToken((value) => value + 1) };
}
