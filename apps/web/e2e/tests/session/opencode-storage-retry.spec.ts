import { test, expect } from "../../fixtures/test-base";
import {
  advanceStorageRetry,
  createOpenCodeStorageFixture,
  driveStorageRetries,
  pausedNotice,
  reconnectingNotice,
  STORAGE_FAILURE_MESSAGE,
  STORAGE_RECOVERY_TEXT,
  storageNotice,
  visibleUserContinueMessages,
  waitForStorageExhausted,
  waitForStorageRecovery,
  waitForStorageRetryNotice,
} from "../../helpers/opencode-storage-retry";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { SessionPage } from "../../pages/session-page";

test.setTimeout(360_000);

test("desktop recovers after one OpenCode storage failure without a visible continue", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}) => {
  const fixture = await createOpenCodeStorageFixture(
    backend,
    apiClient,
    seedData,
    "/prompt-error-opencode-storage:1",
  );
  try {
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    await waitForStorageRetryNotice(apiClient, fixture.sessionId, 1);

    const row = reconnectingNotice(session);
    await expect(row).toBeVisible({ timeout: 30_000 });
    await expect(row).toContainText("Reconnecting…");
    await expect(row).not.toContainText(/attempt|retrying|internal error|provider/i);
    await expect(row.getByRole("button", { name: "Cancel" })).toBeVisible();
    await expect(session.transientRetryCard()).toHaveCount(0);
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot("desktop-reconnecting", {
      caption: "OpenCode storage recovery shows one quiet amber reconnecting row with Cancel.",
    });

    await advanceStorageRetry(backend, apiClient, fixture.sessionId, 1);
    await waitForStorageRecovery(apiClient, fixture.sessionId);
    await expect(
      session.activeChat().getByText(STORAGE_RECOVERY_TEXT, { exact: true }),
    ).toBeVisible({ timeout: 30_000 });
    await expect(storageNotice(session)).toHaveCount(0);
    await expect(session.activeChat().getByRole("button", { name: "Continue" })).toHaveCount(0);
    await expect(session.activeChat().getByText("continue", { exact: true })).toHaveCount(0);
    expect(await visibleUserContinueMessages(apiClient, fixture.sessionId)).toHaveLength(0);
  } finally {
    await fixture.dispose();
  }
});

test("desktop stops after exhausted retries, reveals Details, and sends one visible continue", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}) => {
  const fixture = await createOpenCodeStorageFixture(
    backend,
    apiClient,
    seedData,
    "/prompt-error-opencode-storage:6",
  );
  try {
    await testPage.context().grantPermissions(["clipboard-read", "clipboard-write"]);
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    await waitForStorageRetryNotice(apiClient, fixture.sessionId, 1);
    await expect(reconnectingNotice(session)).toBeVisible({ timeout: 30_000 });

    await driveStorageRetries(backend, apiClient, fixture.sessionId, 1, 5);
    const failure = await waitForStorageExhausted(apiClient, fixture.sessionId);
    expect(failure.metadata).toMatchObject({
      failure_code: "agent_storage_unavailable",
      recovery_disposition: "exhausted",
      attempts_started: 5,
    });

    const row = pausedNotice(session);
    await expect(row).toHaveCount(1, { timeout: 30_000 });
    await expect(row).toContainText("The agent paused unexpectedly.");
    await expect(storageNotice(session)).toHaveCount(1);
    await expect(reconnectingNotice(session)).toHaveCount(0);

    await testPage.reload();
    await session.waitForLoad();
    await expect(storageNotice(session)).toHaveCount(1, { timeout: 30_000 });
    const reloaded = pausedNotice(session);
    await expect(reloaded).toBeVisible();
    await expect(reloaded.getByTestId("store-failure-details")).toHaveCount(0);
    await expect(reloaded.getByRole("button", { name: "Continue" })).toBeVisible({
      timeout: 30_000,
    });

    await reloaded.getByRole("button", { name: "Details" }).click();
    await expect(reloaded.getByTestId("store-failure-diagnostic")).toHaveText(
      STORAGE_FAILURE_MESSAGE,
    );
    await expect(reloaded.getByRole("button", { name: "Copy" })).toBeVisible();
    await expect(reloaded.getByRole("button", { name: "Dismiss" })).toBeVisible();
    await reloaded.getByRole("button", { name: "Copy" }).click();
    await expect
      .poll(() => testPage.evaluate(() => navigator.clipboard.readText()))
      .toBe(STORAGE_FAILURE_MESSAGE);
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot("desktop-paused-details", {
      caption:
        "Stopped OpenCode storage recovery shows one amber row with Details, raw diagnostic, Copy, Dismiss, and Continue.",
    });

    await reloaded.getByRole("button", { name: "Continue" }).click();
    await expect
      .poll(() => visibleUserContinueMessages(apiClient, fixture.sessionId), { timeout: 60_000 })
      .toHaveLength(1);
    await waitForStorageRecovery(apiClient, fixture.sessionId);
    await expect(
      session.activeChat().getByText(STORAGE_RECOVERY_TEXT, { exact: true }),
    ).toBeVisible({ timeout: 30_000 });
    await expect(session.activeChat().getByText("continue", { exact: true }).first()).toBeVisible();
    await expect(reloaded.getByRole("button", { name: "Continue" })).toHaveCount(0);
    expect(await visibleUserContinueMessages(apiClient, fixture.sessionId)).toHaveLength(1);
    await expect(storageNotice(session)).toHaveCount(1);
  } finally {
    await fixture.dispose();
  }
});
