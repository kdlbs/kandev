import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { expect, test } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { getMockAgentId } from "../../helpers/mock-agent";
import { SessionPage } from "../../pages/session-page";
import { waitForWorkflowProfileSession } from "./workflow-agent-switch-helpers";

type PromptTrace = {
  event: string;
  session_id: string;
  process_id: string;
  prompt?: string;
};

async function readPromptTrace(path: string, marker: string) {
  const trace = await readFile(path, "utf8");
  const entries = trace
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line) as PromptTrace);
  const prompt = entries.find(
    (entry) => entry.event === "prompt" && entry.prompt?.includes(marker),
  );
  if (!prompt) throw new Error(`Mock ACP trace has no prompt for ${marker}`);
  return prompt;
}

async function waitForCompletedReply(apiClient: ApiClient, sessionId: string, marker: string) {
  await expect
    .poll(
      async () => {
        const { messages } = await apiClient.listSessionMessages(sessionId);
        const turnId = messages.find(
          (message) => message.author_type === "agent" && message.content.includes(marker),
        )?.turn_id;
        if (!turnId) return false;
        const { turns } = await apiClient.listSessionTurns(sessionId);
        return turns.some((turn) => turn.id === turnId && Boolean(turn.completed_at));
      },
      { timeout: 30_000, message: "Initial prompt should finish before restarting the backend" },
    )
    .toBe(true);
}

test("a routed step completes from a surviving load-only conversation after backend restart", async ({
  apiClient,
  backend,
  seedData,
  testPage,
}, testInfo) => {
  test.skip(process.platform === "win32", "Agent survival is unavailable on Windows");
  test.setTimeout(180_000);
  const release = await backend.useEnv({ KANDEV_FEATURES_AGENT_SURVIVAL: "true" });
  let sessionId: string | undefined;
  try {
    const tracePath = join(backend.tmpDir, `readopted-acp-${testInfo.retry}.jsonl`);
    const { agents } = await apiClient.listAgents();
    const profile = await apiClient.createAgentProfile(
      getMockAgentId(agents),
      "Restart load-only",
      {
        model: "mock-fast",
        env_vars: [
          { key: "E2E_MOCK_AGENT_LOAD_ONLY", value: "true" },
          { key: "E2E_MOCK_AGENT_CONNECT_DURING_LOAD", value: "true" },
          { key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: tracePath },
        ],
      },
    );
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Surviving owner");
    const backlog = await apiClient.createWorkflowStep(workflow.id, "Backlog", 0, {
      is_start_step: true,
    });
    const completionMarker = "Completion after agent survival";
    const working = await apiClient.createWorkflowStep(workflow.id, "Working", 1, {
      session_target: { kind: "initial" },
      auto_advance_requires_signal: true,
      events: {
        on_enter: [{ type: "auto_start_agent" }],
        on_turn_complete: [{ type: "move_to_next" }],
      },
    });
    await apiClient.updateWorkflowStep(working.id, {
      prompt: [
        `e2e:message(${JSON.stringify(completionMarker)})`,
        'e2e:mcp:kandev:step_complete_kandev({"summary":"Restart workflow completed"})',
      ].join("\n"),
    });
    const done = await apiClient.createWorkflowStep(workflow.id, "Done", 2);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Reuse the surviving conversation",
      profile.id,
      {
        workflow_id: workflow.id,
        workflow_step_id: backlog.id,
        repository_ids: [seedData.repositoryId],
      },
    );
    sessionId = await waitForWorkflowProfileSession(apiClient, task.id, profile.id);
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${task.id}`);
    await session.waitForLoad();
    const initialMarker = "Conversation before backend restart";
    await session.sendMessage(`e2e:message(${JSON.stringify(initialMarker)})`);
    await waitForCompletedReply(apiClient, sessionId, initialMarker);
    const before = await readPromptTrace(tracePath, initialMarker);
    const getExecutionId = async () =>
      (await apiClient.listTaskSessions(task.id)).sessions.find((item) => item.id === sessionId)
        ?.agent_execution_id;
    const executionId = await getExecutionId();
    expect(executionId).toBeTruthy();

    await backend.restart();
    expect(await waitForWorkflowProfileSession(apiClient, task.id, profile.id)).toBe(sessionId);
    expect(await getExecutionId()).toBe(executionId);
    expect(() => process.kill(Number(before.process_id), 0)).not.toThrow();
    await testPage.reload();
    await session.waitForLoad();
    await session.moveToWorkflowStep({ ...working, name: "Working" });

    await expect
      .poll(async () => (await apiClient.getTask(task.id)).workflow_step_id, { timeout: 45_000 })
      .toBe(done.id);
    const { messages } = await apiClient.listSessionMessages(sessionId);
    expect(
      messages.filter((message) => message.metadata?.kind === "model_selection_warning"),
    ).toHaveLength(0);
    const after = await readPromptTrace(tracePath, completionMarker);
    expect(after.process_id).not.toBe(before.process_id);
    expect(after.session_id).toBe(before.session_id);
    const { history } = await apiClient.listWorkflowHistory(sessionId);
    expect(history?.filter((item) => item.to_step_id === done.id)).toHaveLength(1);
    await expect(session.stepperStep("Done")).toBeVisible();
    await testPage.reload();
    await expect(session.stepperStep("Done")).toBeVisible();
  } finally {
    if (sessionId) {
      await apiClient
        .stopSession({ session_id: sessionId, reason: "Restart workflow E2E cleanup", force: true })
        .catch(() => undefined);
    }
    await release();
  }
});
