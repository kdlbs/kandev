import { test, expect } from "../../fixtures/test-base";
import {
  advanceStorageRetry,
  createOpenCodeStorageFixture,
  driveStorageRetries,
  expectStorageControlsTouchSized,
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

test("phone recovers after one OpenCode storage failure without a visible continue", async ({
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
    const cancel = row.getByRole("button", { name: "Cancel" });
    await expect(cancel).toBeVisible();
    const cancelBox = await cancel.boundingBox();
    expect(cancelBox?.height ?? 0).toBeGreaterThanOrEqual(44);
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot("phone-reconnecting", {
      caption: "Phone reconnecting row wraps and keeps a 44px Cancel target.",
    });

    await advanceStorageRetry(backend, apiClient, fixture.sessionId, 1);
    await waitForStorageRecovery(apiClient, fixture.sessionId);
    await expect(
      session.activeChat().getByText(STORAGE_RECOVERY_TEXT, { exact: true }),
    ).toBeVisible({ timeout: 30_000 });
    await expect(storageNotice(session)).toHaveCount(0);
    await expect(session.activeChat().getByText("continue", { exact: true })).toHaveCount(0);
    expect(await visibleUserContinueMessages(apiClient, fixture.sessionId)).toHaveLength(0);
  } finally {
    await fixture.dispose();
  }
});

test("phone stops after exhausted retries, reveals Details, and sends one visible continue", async ({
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
    await driveStorageRetries(backend, apiClient, fixture.sessionId, 1, 5);
    const failure = await waitForStorageExhausted(apiClient, fixture.sessionId);
    expect(failure.metadata).toMatchObject({
      failure_code: "agent_storage_unavailable",
      recovery_disposition: "exhausted",
      attempts_started: 5,
    });

    await expect(pausedNotice(session)).toHaveCount(1, { timeout: 30_000 });
    await testPage.reload();
    await session.waitForLoad();
    await expect(storageNotice(session)).toHaveCount(1, { timeout: 30_000 });
    const row = pausedNotice(session);
    await expect(row).toBeVisible();
    await expect(row.getByRole("button", { name: "Continue" })).toBeVisible({
      timeout: 30_000,
    });

    await row.getByTestId("store-failure-details-toggle").tap();
    await expect(row.getByTestId("store-failure-diagnostic")).toHaveText(STORAGE_FAILURE_MESSAGE);
    await expect(row.getByRole("button", { name: "Copy" })).toBeVisible();
    await expect(row.getByRole("button", { name: "Dismiss" })).toBeVisible();
    await expectStorageControlsTouchSized(row);
    await assertNoDocumentHorizontalOverflow(testPage);
    const rowBox = await row.boundingBox();
    expect(rowBox?.width ?? 0).toBeLessThanOrEqual(testPage.viewportSize()?.width ?? 0);
    await row.getByRole("button", { name: "Copy" }).tap();
    await expect
      .poll(() => testPage.evaluate(() => navigator.clipboard.readText()))
      .toBe(STORAGE_FAILURE_MESSAGE);
    await prCapture.screenshot("phone-paused-details", {
      caption:
        "Phone stopped row wraps and shows Details, raw diagnostic, Copy, Dismiss, and Continue with 44px targets.",
    });

    await row.getByTestId("store-failure-continue-button").tap();
    await expect
      .poll(() => visibleUserContinueMessages(apiClient, fixture.sessionId), { timeout: 60_000 })
      .toHaveLength(1);
    await waitForStorageRecovery(apiClient, fixture.sessionId);
    await expect(
      session.activeChat().getByText(STORAGE_RECOVERY_TEXT, { exact: true }),
    ).toBeVisible({ timeout: 30_000 });
    await expect(session.activeChat().getByText("continue", { exact: true }).first()).toBeVisible();
    await expect(row.getByRole("button", { name: "Continue" })).toHaveCount(0);
    await assertNoDocumentHorizontalOverflow(testPage);
    expect(await visibleUserContinueMessages(apiClient, fixture.sessionId)).toHaveLength(1);
    await expect(storageNotice(session)).toHaveCount(1);
  } finally {
    await fixture.dispose();
  }
});
