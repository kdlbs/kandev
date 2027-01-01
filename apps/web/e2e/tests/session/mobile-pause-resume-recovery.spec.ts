// Filename starts with "mobile-" so this runs on the mobile-chrome project.
import { test, expect } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { dwell, watchWs } from "../../helpers/causal-waits";
import { seedIdleSession } from "../../helpers/session";
import { typeWhileBusy } from "../../helpers/type-while-busy";
import { SessionPage } from "../../pages/session-page";

test.describe("mobile: pause queue recovery", () => {
  test("Escape from the focused composer cancels a running turn", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    const ws = watchWs(testPage);
    await apiClient.saveUserSettings({ escape_cancels_agent: true });
    await apiClient.updateWorkflowStep(seedData.startStepId, {
      cancel_triggers_turn_complete: false,
    });
    const session = await seedIdleSession(
      testPage,
      apiClient,
      seedData,
      "Mobile Escape cancels focused chat turn",
    );

    await session.sendMessageViaButton("/slow 8s");
    await expect(session.agentStatus()).toBeVisible({ timeout: 15_000 });
    await session.cancelAgentButton().focus();
    await testPage.keyboard.press("Escape");
    await dwell(testPage, 300, "negative-assertion", "Escape outside the composer must not cancel");
    await expect(session.agentStatus()).toBeVisible();

    const editor = session.activeChat().locator(".tiptap.ProseMirror:visible").first();
    await editor.focus();
    const cancelResponse = ws.waitForResponse("agent.cancel");
    await editor.press("Escape");
    await cancelResponse;
    await expect(session.agentStatus()).not.toBeVisible();
    await expect(session.idleInput()).toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage);
  });

  test("Cancel persists Auto-run OFF across reload and the switch resumes", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(90_000);

    // This spec covers pause/resume queue semantics, not workflow completion.
    // Opt out explicitly because the Kanban template enables cancellation
    // completion by default.
    await apiClient.updateWorkflowStep(seedData.startStepId, {
      cancel_triggers_turn_complete: false,
    });

    const session = await seedIdleSession(
      testPage,
      apiClient,
      seedData,
      "Mobile pause parks queue",
    );
    const chat = session.activeChat();

    // Keep the active turn alive while this test creates and parks a queued prompt.
    await session.sendMessageViaButton("/slow 30s");
    await expect(session.agentStatus()).toBeVisible({ timeout: 15_000 });
    await expect(chat.getByText("Running slow response", { exact: false })).toBeVisible({
      timeout: 30_000,
    });

    const editor = chat.locator(".tiptap.ProseMirror");
    await typeWhileBusy(testPage, editor, "/e2e:simple-message");
    await chat.getByTestId("submit-message-button").tap();

    const queueChip = chat.getByTestId("queue-chip");
    await expect(queueChip).toBeVisible({ timeout: 10_000 });

    await session.cancelAgentButton().tap();

    await expect(session.agentStatus()).not.toBeVisible({ timeout: 30_000 });
    await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });
    await expect(queueChip).toBeVisible();
    await expect(chat.getByText("simple mock response", { exact: false }).nth(1)).not.toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage);

    await backend.restart();
    await testPage.reload();
    await session.waitForLoad();
    await expect(chat.getByTestId("queue-chip")).toBeVisible({ timeout: 10_000 });
    await chat.getByTestId("queue-chip").tap();
    const autoRun = chat.getByTestId("queue-auto-run");
    await expect(autoRun).toBeVisible();
    await expect(autoRun).toHaveAttribute("data-state", "unchecked");
    await autoRun.tap();

    await expect(chat.getByTestId("queue-chip")).not.toBeVisible({ timeout: 30_000 });
    await session.expectChatResponseVisible("simple mock response", 1, { timeout: 30_000 });
    await session.waitForChatIdle({ timeout: 30_000 });
    await expect(
      session.activeChat().getByText("simple mock response", { exact: false }),
    ).toHaveCount(2);
  });

  test("a compact stalled notice remains touch-safe without expanding to full width", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const task = await apiClient.createTask(
      seedData.workspaceId,
      "Mobile stalled notice recovery",
      {
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );
    const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
      state: "RUNNING",
    });
    await apiClient.seedSessionMessage(sessionId, {
      type: "status",
      content: "Still waiting on Start dev server.",
      metadata: {
        action_visibility: "running",
        actions: [
          {
            type: "ws_request",
            label: "Cancel turn",
            test_id: "stall-cancel-turn-button",
            params: { method: "agent.cancel", payload: { session_id: sessionId } },
          },
        ],
      },
    });

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const notice = session.activeChat().getByTestId("running-action-notice");
    const cancel = notice.getByTestId("stall-cancel-turn-button");

    await expect(notice).toBeVisible();
    const [noticeBox, cancelBox] = await Promise.all([notice.boundingBox(), cancel.boundingBox()]);
    expect(noticeBox).not.toBeNull();
    expect(cancelBox).not.toBeNull();
    expect(noticeBox!.height).toBeLessThanOrEqual(56);
    expect(cancelBox!.height).toBeGreaterThanOrEqual(44);
    expect(cancelBox!.width).toBeLessThan(noticeBox!.width);
    await assertNoDocumentHorizontalOverflow(testPage);

    await cancel.tap();

    await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });
    await expect(notice).not.toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage);
  });
});
