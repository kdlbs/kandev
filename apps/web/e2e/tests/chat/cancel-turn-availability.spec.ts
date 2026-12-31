import path from "node:path";
import { randomUUID } from "node:crypto";
import { test, expect } from "../../fixtures/test-base";
import { holdCancellationSettlement } from "../../helpers/cancellation-observation";
import {
  activeTaskSessionId,
  waitForActiveSessionCancellationPending,
  waitForActiveSessionForegroundActivity,
  waitForActiveSessionSupportsSteering,
} from "../../helpers/session-store";
import { seedIdleSession } from "../../helpers/session";
import { seedRunningGeneratingSession } from "../../helpers/generating-session";
import { typeWhileBusy } from "../../helpers/type-while-busy";

test.describe.serial("Cancel turn availability", () => {
  test.describe.configure({ retries: 0 });

  test("keeps the direct input cancel control available while a running turn has queued input", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(120_000);
    const cancellation = await holdCancellationSettlement(testPage);
    const releaseMarker = path.join(backend.tmpDir, `cancel-availability-${randomUUID()}`);
    const { session, sessionId } = await seedRunningGeneratingSession(
      testPage,
      apiClient,
      seedData,
      "Direct input cancellation availability",
      {
        predecessorPrompt: `e2e:message("Cancellation ready")\ne2e:await_file(${JSON.stringify(releaseMarker)})`,
      },
    );
    await expect(
      session.activeChat().getByText("Cancellation ready", { exact: true }),
    ).toBeVisible();

    await waitForActiveSessionSupportsSteering(testPage, false);
    const activeSessionChat = testPage
      .locator(`[data-testid="session-chat"][data-session-id="${sessionId}"]:visible`)
      .first();
    const editor = activeSessionChat.locator(".tiptap.ProseMirror:visible");
    await typeWhileBusy(testPage, editor, "queued cancellation follow-up");
    await testPage.getByTestId("submit-message-button").click();
    await expect(testPage.getByTestId("queue-chip")).toBeVisible({ timeout: 10_000 });
    await expect(activeSessionChat.getByTestId("cancel-agent-button")).toBeVisible();
    await expect(activeSessionChat.getByTestId("submit-message-button")).toBeVisible();

    const cancelButton = activeSessionChat.getByTestId("cancel-agent-button");
    cancellation.arm(sessionId);
    try {
      await cancelButton.click();
      await expect
        .poll(cancellation.pendingObserved, {
          message: "the WebSocket barrier should receive the pending cancellation event",
          timeout: 15_000,
        })
        .toBe(true);
      await waitForActiveSessionCancellationPending(testPage, true, sessionId);
      await expect(cancelButton).toBeDisabled();
    } finally {
      cancellation.release();
    }
    await expect(session.idleInput()).toBeVisible({ timeout: 15_000 });
    await waitForActiveSessionCancellationPending(testPage, false, sessionId);
    await waitForActiveSessionForegroundActivity(testPage, null, sessionId);
    await expect(activeSessionChat.getByTestId("cancel-agent-button")).not.toBeVisible({
      timeout: 15_000,
    });
  });

  test("offers no turn cancellation once only detached background work remains", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const session = await seedIdleSession(
      testPage,
      apiClient,
      seedData,
      "Settled background cancellation availability",
    );
    const sessionId = await activeTaskSessionId(testPage);

    await session.sendMessage("/detached-background 60s");
    await expect(testPage.getByTestId("background-work-chip")).toBeVisible({ timeout: 20_000 });
    await expect(session.idleInput()).toBeVisible({ timeout: 20_000 });
    await waitForActiveSessionForegroundActivity(testPage, null, sessionId);
    const activeChat = session.activeChat();
    await expect(activeChat.getByTestId("submit-message-button")).toBeVisible();
    await expect(activeChat.getByTestId("cancel-agent-button")).not.toBeVisible();
    await expect(testPage.getByTestId("background-work-chip")).toBeVisible();
  });
});
