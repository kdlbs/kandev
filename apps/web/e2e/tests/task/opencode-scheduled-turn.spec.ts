/**
 * E2E coverage for OpenCode scheduled-run visibility in the existing chat
 * (REQ-AGENTS-OPENCODE-PLUGIN-005 and REQ-AGENTS-BACKGROUND-WORK-008).
 *
 * The test-only fixture below stands in for the native OpenCode event
 * producer at the backend stream boundary: it emits the same attributed
 * turn_started, tool, assistant text, and scheduled completion observations
 * the agentctl plugin ingress projects. The suite observes the real task
 * state, transcript, composer draft, message queue, and reload behavior.
 */
import { expect, test } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { firstSessionId } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

const DRAFT = "Keep this unsent draft";
const QUEUED_PROMPT = "Queued follow-up after the scheduled run";
const SUCCESS_TEXT = "Scheduled run complete.";
const FAILURE_TEXT = "Scheduled provider failed";

async function fixtureScheduledStart(
  apiClient: ApiClient,
  sessionId: string,
  toolCallId = "scheduled-tool-1",
  toolTitle = "Check review threads",
) {
  const response = await apiClient.rawRequest(
    "POST",
    "/api/v1/_test/opencode-scheduled-turn/start",
    {
      session_id: sessionId,
      tool_call_id: toolCallId,
      tool_title: toolTitle,
    },
  );
  expect(response.ok).toBe(true);
}

async function fixtureScheduledFinish(
  apiClient: ApiClient,
  sessionId: string,
  opts: { toolCallId?: string; text?: string; error?: string } = {},
) {
  const response = await apiClient.rawRequest(
    "POST",
    "/api/v1/_test/opencode-scheduled-turn/finish",
    {
      session_id: sessionId,
      tool_call_id: opts.toolCallId ?? "scheduled-tool-1",
      text: opts.text,
      error: opts.error,
    },
  );
  expect(response.ok).toBe(true);
}

async function waitForSessionState(
  apiClient: ApiClient,
  sessionId: string,
  state: string,
  timeout = 30_000,
) {
  await expect
    .poll(async () => (await apiClient.getTaskSession(sessionId)).session.state, {
      message: `session ${sessionId} should reach ${state}`,
      timeout,
    })
    .toBe(state);
}

test.describe("OpenCode scheduled turns in chat", () => {
  test("shows one active automatic turn, keeps the draft, queues one user send and preserves history after reload", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "OpenCode scheduled turn",
      seedData.agentProfileId,
      {
        description: "Wait for the scheduled fixture.",
        repository_ids: [seedData.repositoryId],
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );
    const sessionId = task.session_id || (await firstSessionId(apiClient, task.id));
    await waitForSessionState(apiClient, sessionId, "WAITING_FOR_INPUT");
    const initialTaskResponse = await apiClient.rawRequest("GET", `/api/v1/tasks/${task.id}`);
    const initialTask = (await initialTaskResponse.json()) as { workflow_step_id?: string };

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForDirectInput(30_000);
    const editor = await session.fillMessage(DRAFT);
    await expect(editor).toHaveText(DRAFT);

    await fixtureScheduledStart(apiClient, sessionId);
    await waitForSessionState(apiClient, sessionId, "RUNNING");
    await expect(session.activeChat()).toContainText("Check review threads");
    await expect(session.activeChat()).toContainText("Checking CI…");
    await expect(editor).toHaveText(DRAFT, { timeout: 10_000 });

    const queueIdentity = await apiClient.getQueueSessionIdentity(task.id, sessionId);
    await apiClient.queueMessage(queueIdentity, QUEUED_PROMPT);
    await expect.poll(async () => (await apiClient.getQueueStatus(queueIdentity)).count).toBe(1);
    await prCapture.screenshot("scheduled-active", {
      caption: "Active scheduled turn with preserved draft and one queued follow-up",
    });

    await fixtureScheduledFinish(apiClient, sessionId, { text: "all green" });
    await expect(session.activeChat()).toContainText(SUCCESS_TEXT, { timeout: 30_000 });
    await waitForSessionState(apiClient, sessionId, "WAITING_FOR_INPUT");
    await expect
      .poll(
        async () => {
          const { messages } = await apiClient.listSessionMessages(sessionId);
          return {
            queued: messages.filter(
              (message) => message.author_type === "user" && message.content === QUEUED_PROMPT,
            ).length,
            scheduled: messages.filter((message) => message.content.includes(SUCCESS_TEXT)).length,
          };
        },
        {
          message: "queued follow-up should send exactly once and preserve the scheduled output",
          timeout: 30_000,
        },
      )
      .toEqual({ queued: 1, scheduled: 1 });
    await expect.poll(async () => (await apiClient.getQueueStatus(queueIdentity)).count).toBe(0);
    await expect(editor).toHaveText(DRAFT, { timeout: 10_000 });
    const afterSuccessTask = await apiClient.rawRequest("GET", `/api/v1/tasks/${task.id}`);
    const afterSuccess = (await afterSuccessTask.json()) as { workflow_step_id?: string };
    expect(afterSuccess.workflow_step_id).toBe(initialTask.workflow_step_id);
    await prCapture.screenshot("scheduled-completed", {
      caption: "Completed scheduled turn with retained output and restored composer",
    });

    await testPage.reload();
    await session.waitForLoad();
    const { messages } = await apiClient.listSessionMessages(sessionId);
    const scheduled = messages.find(
      (message) => message.metadata?.tool_call_id === "scheduled-tool-1",
    );
    if (!scheduled) throw new Error("Missing scheduled tool after reload");
    await session
      .activeChat()
      .locator(`[data-activity-members~="${scheduled.id}"]`)
      .getByTestId("activity-toggle")
      .click();
    await expect(session.activeChat()).toContainText("Check review threads", { timeout: 30_000 });
    await expect(session.activeChat()).toContainText(SUCCESS_TEXT);
    await expect
      .poll(async () => {
        const { messages } = await apiClient.listSessionMessages(sessionId);
        return messages.filter(
          (message) => message.author_type === "user" && message.content === QUEUED_PROMPT,
        ).length;
      })
      .toBe(1);

    // A failed scheduled run settles only its own turn, shows the failure, and
    // never advances workflow placement.
    await fixtureScheduledStart(
      apiClient,
      sessionId,
      "scheduled-tool-fail",
      "Check failing review",
    );
    await waitForSessionState(apiClient, sessionId, "RUNNING");
    await expect(session.activeChat()).toContainText("Check failing review", { timeout: 30_000 });
    await fixtureScheduledFinish(apiClient, sessionId, {
      toolCallId: "scheduled-tool-fail",
      error: FAILURE_TEXT,
    });
    await waitForSessionState(apiClient, sessionId, "WAITING_FOR_INPUT");
    await expect(session.activeChat()).toContainText(FAILURE_TEXT, { timeout: 30_000 });
    const afterTask = await apiClient.rawRequest("GET", `/api/v1/tasks/${task.id}`);
    const after = (await afterTask.json()) as { workflow_step_id?: string };
    expect(after.workflow_step_id).toBe(initialTask.workflow_step_id);
  });
});
