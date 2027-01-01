import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { expect, test } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { getMockAgentId } from "../../helpers/mock-agent";
import { SessionPage } from "../../pages/session-page";
import { waitForWorkflowProfileSession } from "./workflow-agent-switch-helpers";

type AcpTrace = { event: string; session_id: string; process_id: string; prompt?: string };

async function readTrace(path: string) {
  const trace = await readFile(path, "utf8");
  return trace
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line) as AcpTrace);
}

async function waitForTaskStep(apiClient: ApiClient, taskId: string, stepId: string) {
  await expect
    .poll(async () => (await apiClient.getTask(taskId)).workflow_step_id, { timeout: 60_000 })
    .toBe(stepId);
}

async function waitForIdleSessions(apiClient: ApiClient, taskId: string) {
  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(taskId);
        return sessions.some((item) => item.state === "RUNNING" || item.state === "STARTING");
      },
      { timeout: 30_000, message: "agents should be idle before the next move" },
    )
    .toBe(false);
}

async function countAgentReplies(apiClient: ApiClient, sessionId: string, marker: string) {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  return messages.filter(
    (message) => message.author_type === "agent" && message.content.includes(marker),
  ).length;
}

function signalPrompt(marker: string) {
  return [
    `e2e:message(${JSON.stringify(marker)})`,
    'e2e:mcp:kandev:step_complete_kandev({"summary":"Step finished"})',
  ].join("\n");
}

test("a reused review conversation starts again after a context reset", async ({
  apiClient,
  backend,
  seedData,
  testPage,
}, testInfo) => {
  test.setTimeout(180_000);
  const tracePath = join(backend.tmpDir, `reset-review-acp-${testInfo.retry}.jsonl`);
  const { agents } = await apiClient.listAgents();
  const envVars = [
    { key: "E2E_MOCK_AGENT_LOAD_ONLY", value: "true" },
    { key: "E2E_MOCK_AGENT_CONNECT_DURING_LOAD", value: "true" },
    { key: "E2E_MOCK_AGENT_REQUIRE_PROMPTED_LOAD", value: "true" },
    { key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: tracePath },
  ];
  const workProfile = await apiClient.createAgentProfile(getMockAgentId(agents), "Reset worker", {
    model: "mock-fast",
    env_vars: envVars,
  });
  const reviewProfile = await apiClient.createAgentProfile(
    getMockAgentId(agents),
    "Reset reviewer",
    { model: "mock-slow", env_vars: envVars },
  );

  const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Review again");
  const backlog = await apiClient.createWorkflowStep(workflow.id, "Backlog", 0, {
    is_start_step: true,
  });
  const reused = {
    auto_advance_requires_signal: true,
    profile_session_start_policy: "reuse" as const,
    profile_session_end_policy: "park" as const,
  };
  const work = await apiClient.createWorkflowStep(workflow.id, "Work", 1, {
    ...reused,
    agent_profile_id: workProfile.id,
    events: {
      on_enter: [{ type: "auto_start_agent" }],
      on_turn_complete: [{ type: "move_to_next" }],
    },
  });
  const review = await apiClient.createWorkflowStep(workflow.id, "Review", 2, {
    ...reused,
    agent_profile_id: reviewProfile.id,
    events: {
      on_enter: [{ type: "reset_agent_context" }, { type: "auto_start_agent" }],
      on_turn_complete: [{ type: "move_to_next" }],
    },
  });
  const done = await apiClient.createWorkflowStep(workflow.id, "Done", 3);
  const firstReview = "First review finished";
  const secondReview = "Second review finished";
  await apiClient.updateWorkflowStep(work.id, { prompt: signalPrompt("Work finished") });
  await apiClient.updateWorkflowStep(review.id, { prompt: signalPrompt(firstReview) });

  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Review the change twice",
    workProfile.id,
    {
      description: 'e2e:message("Backlog conversation established")',
      workflow_id: workflow.id,
      workflow_step_id: backlog.id,
      repository_ids: [seedData.repositoryId],
    },
  );
  const workSessionId = await waitForWorkflowProfileSession(apiClient, task.id, workProfile.id);
  // Work reuses this conversation. Finish the Backlog turn before moving.
  await expect
    .poll(async () => {
      const { turns } = await apiClient.listSessionTurns(workSessionId);
      return turns.length > 0 && turns.every((turn) => Boolean(turn.completed_at));
    })
    .toBe(true);

  await apiClient.moveTask(task.id, workflow.id, work.id);
  await waitForTaskStep(apiClient, task.id, done.id);
  const reviewSessionId = await waitForWorkflowProfileSession(apiClient, task.id, reviewProfile.id);
  await waitForIdleSessions(apiClient, task.id);

  await apiClient.updateWorkflowStep(review.id, { prompt: signalPrompt(secondReview) });
  await apiClient.moveTask(task.id, workflow.id, work.id);
  await waitForTaskStep(apiClient, task.id, done.id);

  await expect
    .poll(() => countAgentReplies(apiClient, reviewSessionId, secondReview), { timeout: 30_000 })
    .toBe(1);
  const { sessions } = await apiClient.listTaskSessions(task.id);
  expect(sessions.filter((item) => item.agent_profile_id === reviewProfile.id)).toHaveLength(1);

  const trace = await readTrace(tracePath);
  const prompted = trace.find(
    (entry) => entry.event === "prompt" && entry.prompt?.includes(secondReview),
  );
  expect(prompted).toBeDefined();
  expect(trace).toContainEqual(
    expect.objectContaining({
      event: "session_new",
      session_id: prompted!.session_id,
      process_id: prompted!.process_id,
    }),
  );

  const session = new SessionPage(testPage);
  await testPage.goto(`/t/${task.id}`);
  await session.waitForLoad();
  await expect(session.stepperStep("Done")).toBeVisible();
  await testPage.reload();
  await expect(session.stepperStep("Done")).toBeVisible();
});
