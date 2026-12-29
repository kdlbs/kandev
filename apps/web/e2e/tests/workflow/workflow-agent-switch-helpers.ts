import { expect } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { getMockAgentId } from "../../helpers/mock-agent";

export type WorkflowTaskSessions = Awaited<ReturnType<ApiClient["listTaskSessions"]>>["sessions"];

export async function createWorkflowAgentProfiles(
  apiClient: ApiClient,
  seedProfileId?: string,
  options: {
    connectDuringLoad?: boolean;
    sessionLoadEnabled?: boolean;
    providerWorkloadReleaseFile?: string;
  } = {},
) {
  const { agents } = await apiClient.listAgents();
  const candidates = seedProfileId
    ? agents.filter((agent) => agent.profiles.some((profile) => profile.id === seedProfileId))
    : agents;
  const agentId = getMockAgentId(candidates);
  const envVars: Array<{ key: string; value: string }> = [];
  if (options.connectDuringLoad !== undefined) {
    envVars.push({ key: "E2E_MOCK_AGENT_LOAD_ONLY", value: "true" });
    envVars.push({
      key: "E2E_MOCK_AGENT_CONNECT_DURING_LOAD",
      value: String(options.connectDuringLoad),
    });
  }
  if (options.sessionLoadEnabled === false) {
    envVars.push({ key: "E2E_MOCK_AGENT_DISABLE_SESSION_LOAD", value: "true" });
  }
  if (options.providerWorkloadReleaseFile) {
    envVars.push({
      key: "E2E_MOCK_AGENT_PROVIDER_WORKLOAD_RELEASE_FILE",
      value: options.providerWorkloadReleaseFile,
    });
  }
  const profileA = await apiClient.createAgentProfile(agentId, "Profile A (fast)", {
    model: "mock-fast",
    env_vars: envVars.length > 0 ? envVars : undefined,
  });
  const profileB = await apiClient.createAgentProfile(agentId, "Profile B (slow)", {
    model: "mock-slow",
    env_vars: envVars.length > 0 ? envVars : undefined,
  });
  return { agentId, profileA, profileB };
}

export async function pollWorkflowTaskSessions(
  apiClient: ApiClient,
  taskId: string,
  expectedCount: number,
  timeoutMs = 30_000,
) {
  let latest: WorkflowTaskSessions = [];
  await expect
    .poll(
      async () => {
        latest = (await apiClient.listTaskSessions(taskId)).sessions;
        return latest.length;
      },
      { timeout: timeoutMs, message: `task ${taskId} never reached ${expectedCount} session(s)` },
    )
    .toBeGreaterThanOrEqual(expectedCount);
  return latest;
}

export async function waitForWorkflowProfileSession(
  apiClient: ApiClient,
  taskId: string,
  profileId: string,
  timeoutMs = 60_000,
) {
  let sessionId = "";
  let details = "";
  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(taskId);
        details = sessions
          .map(
            (session) =>
              `${session.id}:${session.agent_profile_id}:${session.state}:${session.is_primary}`,
          )
          .join(", ");
        const session = sessions.find((item) => item.agent_profile_id === profileId);
        sessionId = session?.id ?? "";
        return session?.state === "WAITING_FOR_INPUT";
      },
      {
        timeout: timeoutMs,
        intervals: [250, 500, 1_000],
        message: `profile ${profileId} never became answerable`,
      },
    )
    .toBe(true)
    .catch((error: Error) => {
      throw new Error(`${error.message}; last observed sessions: ${details}`);
    });
  return sessionId;
}
