// AC-UI-INBOX-TRIAGE-001.4: a simple answer uses one quick choice, removes
// the row through the convergence read, and resumes the blocked task.
import { createHash } from "node:crypto";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { waitForAgentMessage, waitForSessionState } from "../../helpers/session";
import { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { expectInboxToOpenQuickChat } from "./inbox-quick-chat-helpers";

test.describe("Inbox answer flow", () => {
  test("quick-answering a row removes it and resumes the task without navigation", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    const prCapture = new PrAssetCapture(
      testPage,
      path.join(__dirname, "needs-you-inbox-answer.spec.ts"),
    );
    const title = "Inbox Quick Answer Flow";
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      title,
      seedData.agentProfileId,
      {
        description: "/e2e:clarification",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("expected an active session for the Inbox answer flow");

    await waitForSessionState(apiClient, {
      taskId: task.id,
      sessionId: task.session_id,
      expectedState: "WAITING_FOR_INPUT",
      message: "clarification session should reach its blocking state before the Inbox is opened",
      timeout: 60_000,
    });

    // Never visits /t/:id: the row is answered entirely from the Inbox route.
    await testPage.addInitScript(() => {
      const originalFetch = window.fetch;
      window.fetch = (input, init) => {
        const url = input instanceof Request ? input.url : String(input);
        if (url.includes("/api/v1/attachments") && init?.body instanceof FormData) {
          window.sessionStorage.setItem(
            "e2e.attachment-upload-workspace-id",
            String(init.body.get("workspace_id") ?? ""),
          );
        }
        return originalFetch(input, init);
      };
    });
    await testPage.goto("/needs-you-inbox");

    const row = testPage.getByTestId("needs-you-inbox-row").filter({ hasText: title });
    await expect(row).toBeVisible({ timeout: 30_000 });
    await prCapture.screenshot("inbox-list", { caption: "Inbox with a quick-answer row" });
    const actions = row.getByTestId("inbox-row-actions");
    await actions.click();
    const actionMenu = testPage.getByRole("menu");
    await expect(actionMenu).toBeVisible();
    await expect(actionMenu.getByRole("menuitem")).toHaveText([/^Open task/, /^Snooze/, "Dismiss"]);
    await prCapture.screenshot("question-row-menu", {
      caption: "Question row menu orders Open task, Snooze, and Dismiss",
    });
    await testPage.keyboard.press("Escape");
    await expect(actions).toBeFocused();

    let responseCount = 0;
    await testPage.route("**/api/v1/clarification/*/respond", async (route) => {
      if (route.request().method() === "POST") responseCount += 1;
      await route.continue();
    });
    await row.getByTestId("inbox-quick-answer").filter({ hasText: "PostgreSQL" }).dblclick();

    // The outcome callback fires a convergence re-read; the row disappears
    // because the answered bundle is no longer answerable, not because the
    // client spliced it out locally.
    await expect(row).toHaveCount(0, { timeout: 15_000 });

    // `WAITING_FOR_INPUT` is the session's normal resting state once a turn
    // ends, so it is reached both while blocked on the clarification AND
    // again once the agent's post-answer turn finishes -- it cannot
    // distinguish "still blocked" from "resumed and settled". The mock
    // agent's own post-answer message is the unambiguous proof the blocked
    // tool call was actually released and the turn ran to completion.
    await waitForAgentMessage(apiClient, task.session_id, "You answered:", 30_000);
    expect(responseCount).toBe(1);
    prCapture.flush();
  });

  test("expands a multi-question bundle into the shared answer panel", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(90_000);
    const title = "Inbox Multi Question Bundle";
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      title,
      seedData.agentProfileId,
      {
        description: "/e2e:clarification-multi",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id)
      throw new Error("expected an active session for the Inbox question bundle");
    await waitForSessionState(apiClient, {
      taskId: task.id,
      sessionId: task.session_id,
      expectedState: "WAITING_FOR_INPUT",
      message: "multi-question clarification should block before opening Inbox",
      timeout: 60_000,
    });

    await testPage.goto("/needs-you-inbox");
    const row = testPage.getByTestId("needs-you-inbox-row").filter({ hasText: title });
    await expect(row).toBeVisible({ timeout: 30_000 });
    await expect(row.getByTestId("inbox-quick-answer")).toHaveCount(0);

    await row.getByTestId("needs-you-inbox-row-toggle").click();
    const overlay = row.getByTestId("clarification-overlay");
    await expect(overlay).toBeVisible({ timeout: 15_000 });
    await expect(overlay).toContainText("Question 1 of 3");
    await expect(overlay).toContainText("Which database should we use?");
    await prCapture.screenshot("desktop-question-expanded", {
      caption: "Desktop Inbox question expanded into the shared answer panel",
    });
  });
});

test.describe("Needs-you Inbox answer attachments", () => {
  test("uploads a file from the inbox row and preserves its source task scope", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    const title = "Inbox Answer Attachment Scope";
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      title,
      seedData.agentProfileId,
      {
        description: "/e2e:clarification-files",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("expected a clarification session");
    await waitForSessionState(apiClient, {
      taskId: task.id,
      sessionId: task.session_id,
      expectedState: "WAITING_FOR_INPUT",
      message: "clarification session should reach its blocking state before the Inbox is opened",
      timeout: 60_000,
    });
    await testPage.addInitScript(() => {
      const originalFetch = window.fetch;
      window.fetch = (input, init) => {
        const url = input instanceof Request ? input.url : String(input);
        if (url.includes("/api/v1/attachments") && init?.body instanceof FormData) {
          window.sessionStorage.setItem(
            "e2e.attachment-upload-workspace-id",
            String(init.body.get("workspace_id") ?? ""),
          );
        }
        return originalFetch(input, init);
      };
    });
    await testPage.goto("/needs-you-inbox");
    const row = testPage.getByTestId("needs-you-inbox-row").filter({ hasText: title });
    await expect(row).toBeVisible({ timeout: 30_000 });
    await row.getByTestId("needs-you-inbox-row-toggle").click();
    const overlay = row.getByTestId("clarification-overlay");
    await expect(overlay).toBeVisible({ timeout: 15_000 });

    await overlay.getByTestId("clarification-option").filter({ hasText: "PostgreSQL" }).click();
    const upload = testPage.waitForResponse(
      (response) =>
        response.request().method() === "POST" && response.url().includes("/api/v1/attachments"),
    );
    const png = Buffer.from(
      "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMB/6X3pZQAAAAASUVORK5CYII=",
      "base64",
    );
    await overlay.getByTestId("clarification-attachment-input").setInputFiles({
      name: "inbox.png",
      mimeType: "image/png",
      buffer: png,
    });
    expect((await upload).ok()).toBe(true);
    await expect(overlay.getByTestId("clarification-attachment-badge")).toHaveText("1");
    await expect
      .poll(() =>
        testPage.evaluate(() =>
          window.sessionStorage.getItem("e2e.attachment-upload-workspace-id"),
        ),
      )
      .toBe(seedData.workspaceId);
    await overlay.getByTestId("clarification-custom-submit").click();

    await expect(row).toHaveCount(0, { timeout: 15_000 });
    const digest = createHash("sha256").update(png).digest("hex");
    await waitForAgentMessage(
      apiClient,
      task.session_id,
      `Attachment proof: inbox.png ${png.length} ${digest}`,
      30_000,
    );
  });
});

// @covers AC-UI-INBOX-OPEN-TASK-001.1
test("opens the target Quick Chat from Inbox", async ({ testPage }) => {
  test.setTimeout(90_000);
  await expectInboxToOpenQuickChat(testPage);
});
