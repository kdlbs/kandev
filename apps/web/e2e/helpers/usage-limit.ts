import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import { waitForSessionDone } from "./session";

export const PROVIDER_MESSAGE = "You've hit your 5-hour limit · resets 3:50am (UTC)";
export const LONG_PROVIDER_DIAGNOSTIC = "診断記録".repeat(40);
export const LONG_PROFILE_NAME = "Claude-with-a-very-long-unbroken-profile-name-for-review-work";

const ERROR = `Agent encountered an error: ${PROVIDER_MESSAGE}`;

function failureMetadata(stamp: string) {
  return {
    recovery_actions: true,
    variant: "error",
    scope: "session",
    error_stamp: stamp,
    failure_kind: "provider_quota_limited",
    provider_name: "Claude",
    error_output: PROVIDER_MESSAGE,
  };
}

function handoffMessage(stamp: string, handoff: Record<string, string>) {
  return {
    type: "status",
    content: ERROR,
    metadata: { ...failureMetadata(stamp), automatic_handoff: handoff },
  };
}

/** Add two handoffs, from a long-named profile to Codex and then a retry of Codex. */
export async function seedHandoffMessages(apiClient: ApiClient, sessionId: string) {
  await apiClient.seedSessionMessage(
    sessionId,
    handoffMessage("first", {
      outcome: "switched",
      failure_code: "quota_limited",
      from_name: LONG_PROFILE_NAME,
      to_name: "Codex",
    }),
  );
  await apiClient.seedSessionMessage(sessionId, {
    type: "message",
    content: "This is the new agent's reply.",
  });
  await apiClient.seedSessionMessage(
    sessionId,
    handoffMessage("second", {
      outcome: "retried",
      failure_code: "rate_limited",
      from_name: "Codex",
      to_name: "Codex",
    }),
  );
}

/** A waiting session whose latest error was retired by an automatic handoff. */
export async function seedHandedOffSession(apiClient: ApiClient, seedData: SeedData) {
  const task = await apiClient.createTask(seedData.workspaceId, "Automatic handoff", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    agent_profile_id: seedData.agentProfileId,
    repository_ids: [seedData.repositoryId],
  });
  const now = new Date().toISOString();
  const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
    state: "WAITING_FOR_INPUT",
    agentProfileId: seedData.agentProfileId,
    metadata: {
      last_agent_error: {
        message: ERROR,
        stamp: "second",
        occurred_at: now,
        dismissed_at: now,
      },
    },
  });
  await seedHandoffMessages(apiClient, sessionId);
  return { task, sessionId };
}

/** A waiting session that stopped at a usage limit which resets in `resetInMinutes`. */
export async function seedUsageLimitSession(
  apiClient: ApiClient,
  seedData: SeedData,
  resetInMinutes: number,
) {
  const task = await apiClient.createTask(seedData.workspaceId, "Claude usage limit", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    agent_profile_id: seedData.agentProfileId,
    repository_ids: [seedData.repositoryId],
  });
  const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
    state: "WAITING_FOR_INPUT",
    agentProfileId: seedData.agentProfileId,
    errorMessage: ERROR,
    metadata: { last_agent_error: { message: ERROR, stamp: "limit" } },
  });
  const action = (label: string, kind: string) => ({
    type: "ws_request",
    label,
    params: {
      method: "session.recover",
      payload: { action: kind, session_id: sessionId, task_id: task.id },
    },
  });
  await apiClient.seedSessionMessage(sessionId, {
    type: "status",
    content: ERROR,
    metadata: {
      ...failureMetadata("limit"),
      reset_at: new Date(Date.now() + resetInMinutes * 60_000).toISOString(),
      actions: [action("Resume session", "resume"), action("Start fresh session", "fresh_start")],
    },
  });
  return { task, sessionId };
}

/** A live mock-agent session whose retired usage limit is the final resumed row. */
export async function seedResumedUsageLimitSession(apiClient: ApiClient, seedData: SeedData) {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Usage-limit history continuation",
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("usage-limit fixture session missing");
  const sessionId = task.session_id;
  await waitForSessionDone(apiClient, task.id, sessionId, "waiting for the mock-agent session");

  const stamp = `usage-limit-${task.id}`;
  const occurredAt = new Date().toISOString();
  const resumedAt = new Date(Date.now() + 250).toISOString();
  const message = `Agent encountered an error: ${PROVIDER_MESSAGE}`;
  await apiClient.seedSessionMessage(sessionId, {
    type: "status",
    content: "ACP v2 agent reported a foreground error",
    createdAt: occurredAt,
    metadata: {
      recovery_actions: true,
      variant: "error",
      scope: "session",
      error_stamp: stamp,
      failure_kind: "provider_quota_limited",
      provider_name: "Claude",
      model_id: "sonnet",
      reset_at: new Date(Date.now() + 130 * 60_000).toISOString(),
      attempt_id: "resume-1",
      execution_id: "00000000-0000-4000-8000-000000000001",
      error_output: `${PROVIDER_MESSAGE}\n${LONG_PROVIDER_DIAGNOSTIC}`,
      actions: [
        {
          type: "ws_request",
          label: "Resume session",
          params: {
            method: "session.recover",
            payload: { action: "resume", session_id: sessionId, task_id: task.id },
          },
        },
      ],
    },
  });
  await apiClient.seedTaskSession(task.id, {
    state: "WAITING_FOR_INPUT",
    sessionId,
    agentProfileId: seedData.agentProfileId,
    errorMessage: "",
    metadata: {
      last_agent_error: {
        message,
        stamp,
        scope: "session",
        occurred_at: occurredAt,
        dismissed_at: resumedAt,
      },
      recovery_resolutions: [
        { error_stamp: stamp, resolved_at: resumedAt, attempt_id: "resume-1" },
      ],
    },
  });
  await apiClient.seedSessionMessage(sessionId, {
    type: "script_execution",
    content: "",
    createdAt: resumedAt,
    metadata: {
      agent_name: "mock-agent",
      command: "mock-agent acp",
      exit_code: 0,
      is_resuming: true,
      script_type: "agent_boot",
      status: "exited",
    },
  });
  return { task, sessionId };
}

/** Create a selectable profile other than the session's own. */
export async function createOtherProfile(apiClient: ApiClient) {
  const { agents } = await apiClient.listAgents();
  return apiClient.createAgentProfile(agents[0].id, "Another Agent", { model: "mock-slow" });
}
