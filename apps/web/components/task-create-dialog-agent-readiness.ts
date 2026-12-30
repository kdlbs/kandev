"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { ApiError } from "@/lib/api/client";
import {
  evaluateEnvironmentSetupReadiness,
  getEnvironmentSetup,
  startEnvironmentSetupCheck,
  type EnvironmentSetupAgentReadiness,
  type EnvironmentSetupReadinessResponse,
} from "@/lib/api/domains/environment-setup-api";

export type TaskCreateAgentReadinessState = {
  status: "idle" | "loading" | "success" | "error";
  key: string;
  response: EnvironmentSetupReadinessResponse | null;
  refreshing: boolean;
};

export type TaskCreateAgentReadinessArgs = {
  enabled: boolean;
  executorProfileId: string;
  workspaceId: string | null;
  workflowId: string | null;
  agentProfileId: string;
  overrides: Record<string, string>;
};

export function taskCreateReadinessKey(args: TaskCreateAgentReadinessArgs): string {
  if (
    !args.enabled ||
    !args.executorProfileId ||
    !args.workspaceId ||
    (!args.workflowId && !args.agentProfileId)
  ) {
    return "";
  }
  const overrides = Object.entries(args.overrides ?? {})
    .filter(([, value]) => value.trim() !== "")
    .sort(([a], [b]) => a.localeCompare(b));
  return JSON.stringify([
    args.executorProfileId,
    args.workspaceId,
    args.workflowId,
    args.agentProfileId,
    overrides,
  ]);
}

export function readinessBlockedReason(
  response: EnvironmentSetupReadinessResponse | null | undefined,
  profileName: string | null | undefined,
  translate: (key: string, options?: Record<string, unknown>) => string,
): string | null {
  if (!response?.blocked) return null;
  const blocked = response.agents.find((agent) => agent.blocked);
  if (!blocked) return translate("task:environmentSetupBlockedGeneric");
  const steps = (blocked.step_names ?? []).filter(Boolean);
  if (steps.length > 0) {
    return translate("task:environmentSetupBlockedWithSteps", {
      agent: blocked.agent_name || blocked.agent_profile_id,
      steps: steps.join(", "),
      profile: profileName || translate("task:thisExecutor"),
    });
  }
  return translate("task:environmentSetupBlockedStart", {
    agent: blocked.agent_name || blocked.agent_profile_id,
    profile: profileName || translate("task:thisExecutor"),
  });
}

type UseTaskCreateAgentReadinessArgs = TaskCreateAgentReadinessArgs & {
  profileName?: string | null;
};

export function useTaskCreateAgentReadiness(args: UseTaskCreateAgentReadinessArgs) {
  const key = taskCreateReadinessKey(args);
  const [state, setState] = useState<TaskCreateAgentReadinessState>({
    status: "idle",
    key: "",
    response: null,
    refreshing: false,
  });
  const requestSeq = useRef(0);
  const latestKeyRef = useRef(key);
  latestKeyRef.current = key;
  const argsRef = useRef(args);
  argsRef.current = args;

  const fetchReadiness = useCallback(async (targetKey: string, refreshing: boolean) => {
    if (!targetKey) {
      setState((previous) =>
        previous.key === "" &&
        previous.status === "idle" &&
        previous.response === null &&
        !previous.refreshing
          ? previous
          : { status: "idle", key: "", response: null, refreshing: false },
      );
      return;
    }
    const requestId = ++requestSeq.current;
    setState((previous) => ({
      status: previous.key === targetKey ? previous.status : "loading",
      key: targetKey,
      response: previous.key === targetKey ? previous.response : null,
      refreshing,
    }));
    const requestArgs = argsRef.current;
    try {
      const response = await evaluateEnvironmentSetupReadiness(requestArgs.executorProfileId, {
        workspace_id: requestArgs.workspaceId ?? "",
        workflow_id: requestArgs.workflowId ?? "",
        agent_profile_id: requestArgs.agentProfileId,
        workflow_agent_overrides: requestArgs.overrides,
        executor_profile_id: requestArgs.executorProfileId,
      });
      if (requestId !== requestSeq.current || latestKeyRef.current !== targetKey) return;
      setState({ status: "success", key: targetKey, response, refreshing: false });
    } catch (error) {
      if (requestId !== requestSeq.current || latestKeyRef.current !== targetKey) return;
      if (error instanceof ApiError && (error.status === 404 || error.status === 400)) {
        setState({ status: "idle", key: targetKey, response: null, refreshing: false });
        return;
      }
      setState({ status: "error", key: targetKey, response: null, refreshing: false });
    }
  }, []);

  useEffect(() => {
    // Clear a stale selection's rows immediately when any selection changes.
    setState((previous) =>
      previous.key === key
        ? previous
        : { status: key ? "loading" : "idle", key, response: null, refreshing: false },
    );
    void fetchReadiness(key, false);
  }, [fetchReadiness, key]);

  const retry = useCallback(() => void fetchReadiness(key, true), [fetchReadiness, key]);

  const testAgent = useCallback(
    async (agentProfileId: string) => {
      const { executorProfileId } = argsRef.current;
      if (!executorProfileId) return;
      const check = await startEnvironmentSetupCheck(executorProfileId, {
        kind: "agents",
        agent_profile_ids: [agentProfileId],
      });
      const checkId = check?.id ?? "";
      const deadline = Date.now() + 10 * 60 * 1000;
      while (Date.now() < deadline && latestKeyRef.current === key) {
        await new Promise((resolve) => setTimeout(resolve, 1500));
        if (latestKeyRef.current !== key) return;
        try {
          const snapshot = await getEnvironmentSetup(executorProfileId, { cache: "no-store" });
          const latest = snapshot.latest_check;
          if (latest && (!checkId || latest.id === checkId) && latest.status !== "running") {
            break;
          }
        } catch {
          // A transient read failure keeps polling until the check settles.
        }
      }
      if (latestKeyRef.current === key) await fetchReadiness(key, true);
    },
    [fetchReadiness, key],
  );

  return {
    ...state,
    key,
    current: state.key === key ? state.response : null,
    loading: state.key === key && (state.status === "loading" || state.refreshing),
    retry,
    testAgent,
  };
}

export function readinessWarnCount(
  response: EnvironmentSetupReadinessResponse | null | undefined,
): number {
  return (response?.agents ?? []).filter((agent) => agent.warn && !agent.blocked).length;
}

export function readinessAgentName(agent: EnvironmentSetupAgentReadiness): string {
  return agent.agent_name || agent.agent_profile_id;
}
