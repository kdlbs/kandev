import { randomUUID } from "node:crypto";
import { existsSync, readFileSync, statSync } from "node:fs";
import { writeFile } from "node:fs/promises";
import { join } from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { firstSessionId, waitForAgentMessage } from "../../helpers/session";
import { typeWhileBusy, waitForComposerQueueMode } from "../../helpers/type-while-busy";
import { SessionPage } from "../../pages/session-page";

/**
 * An agent-started turn (here, the follow-up to a provider notification) must
 * reach completion. The recovered seq 1173 frame was a metadata-only
 * tool_call_update for a tool that had already finished; before the fix it
 * entered the idle finalizer's active set, so the turn never completed and the
 * queued message was never delivered.
 */
test.describe("queued message after an agent-started follow-up", () => {
  test("delivers a message queued during the follow-up without user action", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(180_000);
    const releaseMarker = join(backend.tmpDir, `queue-followup-${randomUUID()}.release`);
    try {
      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "Queued message after follow-up",
        seedData.agentProfileId,
        {
          description: `/async-followup ${releaseMarker}`,
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          repository_ids: [seedData.repositoryId],
        },
      );

      await testPage.goto(`/t/${task.id}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      const sessionId = await firstSessionId(apiClient, task.id);

      // The prompt turn completes, then the agent starts its own follow-up.
      await waitForAgentMessage(
        apiClient,
        sessionId,
        "Foreground response before the async follow-up.",
      );
      await expect(
        testPage.getByText("Foreground response before the async follow-up."),
      ).toBeVisible();
      await waitForAgentMessage(apiClient, sessionId, "Background follow-up started.");
      await expect(testPage.getByText("Background follow-up started.")).toBeVisible();

      // Queue while that turn runs. Auto-run is on by default.
      await waitForComposerQueueMode(testPage, 30_000);
      const editor = session.activeChat().locator(".tiptap.ProseMirror:visible");
      await typeWhileBusy(testPage, editor, 'e2e:message("queued follow-up delivered")');
      await testPage.getByTestId("submit-message-button").click();
      const queueIdentity = await apiClient.getQueueSessionIdentity(task.id, sessionId);
      await expect
        .poll(() => apiClient.getQueueStatus(queueIdentity).then((status) => status.count), {
          message: "the submitted follow-up should be present in the durable queue",
          timeout: 15_000,
        })
        .toBeGreaterThan(0);
      await expect(testPage.getByTestId("queue-chip")).toBeVisible();
      await writeFile(releaseMarker, "release");
      await waitForAgentMessage(apiClient, sessionId, "queued follow-up delivered", 90_000);
      await expect(testPage.getByTestId("queue-chip")).not.toBeVisible();
      await session.waitForChatIdle({ timeout: 30_000 });
    } finally {
      await writeFile(releaseMarker, "release");
    }
  });
});

test("Send Now interrupts an agent-started follow-up and delivers the queued message once", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(180_000);
  const releaseMarker = join(backend.tmpDir, `send-now-followup-${randomUUID()}.release`);
  try {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Send Now during follow-up",
      seedData.agentProfileId,
      {
        description: `/async-followup ${releaseMarker}`,
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const sessionId = await firstSessionId(apiClient, task.id);

    await waitForAgentMessage(
      apiClient,
      sessionId,
      "Foreground response before the async follow-up.",
    );
    await waitForAgentMessage(apiClient, sessionId, "Background follow-up started.");
    await expect(testPage.getByText("Background follow-up started.")).toBeVisible();

    await waitForComposerQueueMode(testPage, 30_000);
    const editor = session.activeChat().locator(".tiptap.ProseMirror:visible");
    const marker = "send now follow-up delivered";
    await typeWhileBusy(testPage, editor, `e2e:message("${marker}")`);
    await testPage.getByTestId("submit-message-button").click();
    const queueIdentity = await apiClient.getQueueSessionIdentity(task.id, sessionId);
    await expect
      .poll(() => apiClient.getQueueStatus(queueIdentity).then((status) => status.count), {
        message: "the submitted follow-up should be queued behind the agent-started turn",
        timeout: 15_000,
      })
      .toBe(1);

    const chat = session.activeChat();
    await chat.getByTestId("queue-chip").click();
    const panel = chat.getByTestId("queued-ghost-list");
    const row = panel.getByTestId("queue-entry").filter({ hasText: marker });
    await expect(row).toBeVisible();
    await row.hover();
    const logOffset = existsSync(backend.logPath) ? statSync(backend.logPath).size : 0;
    await row.getByTestId("queue-entry-send-now").click();

    await expect
      .poll(
        () =>
          readFileSync(backend.logPath, "utf8")
            .slice(logOffset)
            .includes("restarting agent process for context reset"),
        { message: "Send Now must restart the retired agent process", timeout: 30_000 },
      )
      .toBe(true);

    await waitForAgentMessage(apiClient, sessionId, marker, 90_000);
    await expect(
      chat.locator("[data-agent-message-body][data-message-id]").filter({ hasText: marker }),
    ).toHaveCount(1, { timeout: 30_000 });
    await expect.poll(async () => (await apiClient.getQueueStatus(queueIdentity)).count).toBe(0);
    await expect(chat.getByTestId("queue-chip")).not.toBeVisible();
    await session.waitForChatIdle({ timeout: 30_000 });
  } finally {
    await writeFile(releaseMarker, "release");
  }
});
