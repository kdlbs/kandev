import { expect, type Page } from "@playwright/test";
import { test } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { SessionPage } from "../../pages/session-page";
import { dwell } from "../../helpers/causal-waits";
import { waitForFiniteAnimations } from "../../helpers/pr-capture";
import {
  overrideSessionExecutionOnMembershipReads,
  routeSessionShutdownWire,
  seedSessionShutdownTask,
} from "../../helpers/session-removal";

test.use({ trace: "retain-on-failure" });

async function expectState(api: ApiClient, sessionId: string, state: string): Promise<void> {
  await expect
    .poll(async () => (await api.getTaskSession(sessionId)).session.state, {
      message: `Waiting for session ${sessionId} to reach ${state}`,
      timeout: 30_000,
    })
    .toBe(state);
}

async function expectMembership(
  api: ApiClient,
  taskId: string,
  expected: (sessions: Array<{ id: string; is_primary: boolean }>) => boolean,
): Promise<void> {
  await expect
    .poll(async () => expected((await api.listTaskSessions(taskId)).sessions), { timeout: 30_000 })
    .toBe(true);
}

async function expectHistory(api: ApiClient, sessionId: string, content: string): Promise<void> {
  const { messages } = await api.listSessionMessages(sessionId);
  expect(messages.some((message) => message.content.includes(content))).toBe(true);
}

async function openTaskSession(
  page: Page,
  taskId: string,
  sessionId: string,
): Promise<SessionPage> {
  const session = new SessionPage(page);
  await page.goto(`/t/${taskId}?sessionId=${sessionId}`);
  await session.waitForLoad();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", sessionId);
  return session;
}

async function openTabMenu(page: Page, sessionId: string, item: string): Promise<void> {
  await page.getByTestId(`session-tab-${sessionId}`).click({ button: "right" });
  await page.getByRole("menuitem", { name: item, exact: true }).click();
}

test("keeps the close button busy while deleting and retrying a tab", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  const wire = await routeSessionShutdownWire(testPage);
  const session = await openTaskSession(testPage, fixture.task.id, fixture.deletableId);
  const close = session.sessionTabCloseButton(fixture.deletableId);
  wire.failNext("session.delete", {
    code: "SESSION_SHUTDOWN_UNCONFIRMED",
    message: "Could not confirm session shutdown",
    details: { kind: "shutdown_unconfirmed", session_id: fixture.deletableId },
  });
  await close.click();
  await testPage.getByTestId("session-delete-confirm").click();
  const toast = testPage.getByTestId("toast-message");
  await expect(toast).toHaveCount(1);
  await expect(close).toBeEnabled();
  await expect(close).toHaveAttribute("aria-busy", "false");
  await expect(testPage.getByTestId("session-delete-confirm-popover")).toHaveCount(0);
  await expect(toast.getByRole("button", { name: "Retry", exact: true })).toBeVisible();
  await waitForFiniteAnimations(toast);
  await testPage.screenshot({ path: test.info().outputPath("desktop-delete-failed.png") });
  wire.holdNext("session.delete");
  const held = wire.waitForHeld();
  await toast.getByRole("button", { name: "Retry", exact: true }).click();
  await held;
  await expect(close).toBeDisabled();
  await expect(close.getByRole("status")).toBeVisible();
  await expect(toast).toHaveCount(0);
  wire.releaseHeld();
  await expect(close).toHaveCount(0);
  await expect(session.sessionTabBySessionId(fixture.deletableId)).toHaveCount(0);
  expect(wire.requestCount("session.delete")).toBe(2);
});

test("completes a slow stop then delete once with reload readback", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  await apiClient.setPrimarySession(fixture.liveSessionId);
  const wire = await routeSessionShutdownWire(testPage);
  const session = await openTaskSession(testPage, fixture.task.id, fixture.liveSessionId);

  wire.holdNext("session.stop");
  const stopHeld = wire.waitForHeld();
  await openTabMenu(testPage, fixture.liveSessionId, "Stop");
  await stopHeld;
  await expect(testPage.getByRole("menu")).toHaveCount(0);
  const stopToast = testPage
    .getByTestId("toast-message")
    .filter({ hasText: "Stopping session..." });
  await expect(stopToast).toBeVisible();
  await expect(
    testPage.getByTestId(`session-shutdown-feedback-${fixture.liveSessionId}`),
  ).toHaveCount(0);
  expect(wire.requestCount("session.stop")).toBe(1);
  await testPage.screenshot({ path: test.info().outputPath("desktop-slow-stop-pending.png") });

  wire.releaseHeld();
  await expect(stopToast).toHaveCount(0);
  await expect(testPage.getByTestId("toast-message")).toHaveCount(0);
  await expectState(apiClient, fixture.liveSessionId, "CANCELLED");
  expect(wire.requestCount("session.stop")).toBe(1);
  expect(wire.requestedSessionIds("session.stop")).toEqual([fixture.liveSessionId]);
  await expectHistory(apiClient, fixture.liveSessionId, "Live history retained");
  await testPage.screenshot({ path: test.info().outputPath("desktop-slow-stop-success.png") });

  await testPage.reload();
  await session.waitForLoad();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", fixture.liveSessionId);
  await expect(
    session.activeChat().getByText("Live history retained", { exact: true }),
  ).toBeVisible();

  await apiClient.setPrimarySession(fixture.deletableId);
  await testPage.goto(`/t/${fixture.task.id}?sessionId=${fixture.deletableId}`);
  await session.waitForLoad();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", fixture.deletableId);

  const close = session.sessionTabCloseButton(fixture.deletableId);
  const target = session.sessionTabBySessionId(fixture.deletableId);
  await expect(close).toHaveAccessibleName("Delete session");
  const width = await target.evaluate((el) => el.clientWidth);
  wire.holdNext("session.delete");
  const deleteHeld = wire.waitForHeld();
  await openTabMenu(testPage, fixture.deletableId, "Delete");
  const confirmation = testPage.getByTestId("session-delete-confirm-popover");
  await expect(confirmation).toBeVisible();
  await confirmation.getByTestId("session-delete-confirm").click();
  await deleteHeld;
  const deleteToast = testPage
    .getByTestId("toast-message")
    .filter({ hasText: "Deleting session..." });
  await expect(close).toBeDisabled();
  await expect(close).toHaveAttribute("aria-busy", "true");
  await expect(close.getByRole("status")).toBeVisible();
  expect(await target.evaluate((el) => el.clientWidth)).toBe(width);
  await expect(deleteToast).toHaveCount(0);
  await expect(
    testPage.getByTestId(`session-shutdown-feedback-${fixture.deletableId}`),
  ).toHaveCount(0);
  expect(wire.requestCount("session.delete")).toBe(1);
  await testPage.screenshot({
    path: test.info().outputPath("desktop-slow-delete-pending.png"),
  });

  await session.sessionTabBySessionId(fixture.survivorId).click();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", fixture.survivorId);
  await expect(close).toHaveCSS("opacity", "1");
  await expect(close.getByRole("status")).toBeVisible();
  await testPage.screenshot({ path: test.info().outputPath("desktop-background-delete.png") });
  await target.click();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", fixture.deletableId);
  wire.releaseHeld();
  await expect(deleteToast).toHaveCount(0);
  await expect(testPage.getByTestId("toast-message")).toHaveCount(0);
  await expectMembership(
    apiClient,
    fixture.task.id,
    (sessions) =>
      !sessions.some((row) => row.id === fixture.deletableId) &&
      sessions.some((row) => row.id === fixture.survivorId) &&
      sessions.some((row) => row.id === fixture.liveSessionId),
  );
  const promoted = (await apiClient.listTaskSessions(fixture.task.id)).sessions.find(
    (row) => row.is_primary,
  );
  expect(promoted).toBeTruthy();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", promoted!.id);
  expect(wire.requestCount("session.delete")).toBe(1);
  expect(wire.requestedSessionIds("session.delete")).toEqual([fixture.deletableId]);
  await testPage.screenshot({ path: test.info().outputPath("desktop-slow-delete-success.png") });

  await testPage.goto(`/t/${fixture.task.id}`);
  await session.waitForLoad();
  await expect(session.sessionTabBySessionId(fixture.deletableId)).toHaveCount(0);
  await expect(session.activeChat()).toHaveAttribute("data-session-id", promoted!.id);
  await session.sessionTabBySessionId(fixture.survivorId).click();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", fixture.survivorId);
  await expect(
    session.activeChat().getByText("Surviving conversation", { exact: true }),
  ).toBeVisible();
  expect(wire.requestCount("session.delete")).toBe(1);
});

test("retries the original failed stop with the keyboard and refuses denied delete", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  await apiClient.setPrimarySession(fixture.liveSessionId);
  const wire = await routeSessionShutdownWire(testPage);
  const session = await openTaskSession(testPage, fixture.task.id, fixture.liveSessionId);

  wire.failNext("session.stop", {
    code: "SESSION_SHUTDOWN_UNCONFIRMED",
    message: "leaked internal failure detail",
    details: { kind: "shutdown_unconfirmed" },
  });
  await openTabMenu(testPage, fixture.liveSessionId, "Stop");
  await expect(testPage.getByRole("menu")).toHaveCount(0);
  const failureToast = testPage
    .getByTestId("toast-message")
    .filter({ hasText: "Could not confirm shutdown." });
  await expect(failureToast).toBeVisible();
  await expect(
    testPage.getByTestId(`session-shutdown-feedback-${fixture.liveSessionId}`),
  ).toHaveCount(0);
  await expect(testPage.getByText("leaked internal failure detail")).toHaveCount(0);
  await expectState(apiClient, fixture.liveSessionId, "WAITING_FOR_INPUT");
  expect(wire.requestCount("session.stop")).toBe(1);
  await testPage.screenshot({ path: test.info().outputPath("desktop-retry-stop-failure.png") });

  await session.sessionTabBySessionId(fixture.deletableId).click();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", fixture.deletableId);
  const retry = failureToast.getByRole("button", { name: "Retry", exact: true });
  await expect(retry).toBeVisible();
  await retry.focus();
  await expect(retry).toBeFocused();
  await testPage.keyboard.press("Enter");
  await expectState(apiClient, fixture.liveSessionId, "CANCELLED");
  await expect(testPage.getByTestId("toast-message")).toHaveCount(0);
  expect(wire.requestCount("session.stop")).toBe(2);
  expect(wire.requestedSessionIds("session.stop")).toEqual([
    fixture.liveSessionId,
    fixture.liveSessionId,
  ]);
  await expect(session.activeChat()).toHaveAttribute("data-session-id", fixture.deletableId);
  await testPage.screenshot({ path: test.info().outputPath("desktop-retry-stop-success.png") });

  wire.failNext("session.delete", {
    code: "FORBIDDEN",
    message: "leaked permission detail",
    details: { session_id: fixture.deletableId },
  });
  await openTabMenu(testPage, fixture.deletableId, "Delete");
  await testPage
    .getByTestId("session-delete-confirm-popover")
    .getByTestId("session-delete-confirm")
    .click();
  const deniedToast = testPage
    .getByTestId("toast-message")
    .filter({ hasText: "You do not have permission to change this session." });
  await expect(deniedToast).toBeVisible();
  await expect(
    testPage.getByTestId(`session-shutdown-feedback-${fixture.deletableId}`),
  ).toHaveCount(0);
  await expect(testPage.getByText("leaked permission detail")).toHaveCount(0);
  await expect(deniedToast.getByRole("button", { name: "Retry", exact: true })).toHaveCount(0);
  expect(wire.requestCount("session.delete")).toBe(1);
  await expectMembership(apiClient, fixture.task.id, (sessions) =>
    sessions.some((row) => row.id === fixture.deletableId),
  );
  await testPage.screenshot({ path: test.info().outputPath("desktop-retry-delete-denied.png") });

  await testPage.reload();
  await session.waitForLoad();
  await expectMembership(apiClient, fixture.task.id, (sessions) =>
    sessions.some((row) => row.id === fixture.deletableId),
  );
  await expect(session.sessionTabBySessionId(fixture.deletableId)).toBeVisible();
  expect(wire.requestCount("session.delete")).toBe(1);
});

test("reconciles a lost stop reply without resubmitting", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  await apiClient.setPrimarySession(fixture.liveSessionId);
  const wire = await routeSessionShutdownWire(testPage);
  const session = await openTaskSession(testPage, fixture.task.id, fixture.liveSessionId);

  wire.dropNextReplyAfterCommit("session.stop");
  await openTabMenu(testPage, fixture.liveSessionId, "Stop");
  await expectState(apiClient, fixture.liveSessionId, "CANCELLED");
  await expect
    .poll(() => wire.droppedReplyCount(), { message: "Drop the committed stop reply" })
    .toBe(1);
  await expect(testPage.getByTestId("toast-message")).toHaveCount(0, { timeout: 30_000 });
  await dwell(
    testPage,
    500,
    "negative-assertion",
    "Reconnect reconciliation must not resubmit the committed stop",
  );
  expect(wire.requestCount("session.stop")).toBe(1);
  await expectHistory(apiClient, fixture.liveSessionId, "Live history retained");
  await testPage.screenshot({ path: test.info().outputPath("desktop-lost-stop-reconciled.png") });

  await testPage.reload();
  await session.waitForLoad();
  await expectState(apiClient, fixture.liveSessionId, "CANCELLED");
  await expect(session.activeChat()).toHaveAttribute("data-session-id", fixture.liveSessionId);
  await expect(
    session.activeChat().getByText("Live history retained", { exact: true }),
  ).toBeVisible();
  expect(wire.requestCount("session.stop")).toBe(1);
});

test("reconciles a lost delete reply once and selects the surviving session", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  await apiClient.setPrimarySession(fixture.deletableId);
  const wire = await routeSessionShutdownWire(testPage);
  const session = await openTaskSession(testPage, fixture.task.id, fixture.deletableId);

  wire.dropNextReplyAfterCommit("session.delete");
  await openTabMenu(testPage, fixture.deletableId, "Delete");
  const confirmation = testPage.getByTestId("session-delete-confirm-popover");
  await expect(confirmation).toBeVisible();
  await confirmation.getByTestId("session-delete-confirm").click();
  await expectMembership(
    apiClient,
    fixture.task.id,
    (sessions) => !sessions.some((row) => row.id === fixture.deletableId),
  );
  await expect
    .poll(() => wire.droppedReplyCount(), { message: "Drop the committed delete reply" })
    .toBe(1);
  await expect(testPage.getByTestId("toast-message")).toHaveCount(0, { timeout: 30_000 });
  await expect(session.sessionTabBySessionId(fixture.deletableId)).toHaveCount(0);
  const promoted = (await apiClient.listTaskSessions(fixture.task.id)).sessions.find(
    (row) => row.is_primary,
  );
  expect(promoted).toBeTruthy();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", promoted!.id);
  await dwell(
    testPage,
    500,
    "negative-assertion",
    "Reconnect reconciliation must not resubmit the committed delete",
  );
  expect(wire.requestCount("session.delete")).toBe(1);
  await testPage.screenshot({ path: test.info().outputPath("desktop-lost-delete-reconciled.png") });

  await testPage.goto(`/t/${fixture.task.id}?sessionId=${promoted!.id}`);
  await session.waitForLoad();
  await expect(session.sessionTabBySessionId(fixture.deletableId)).toHaveCount(0);
  await expect(session.activeChat()).toHaveAttribute("data-session-id", promoted!.id);
  await expectMembership(apiClient, fixture.task.id, (sessions) =>
    sessions.some((row) => row.id === fixture.survivorId),
  );
  expect(wire.requestCount("session.delete")).toBe(1);
});

test("keeps the desktop failure toast readable and keyboard retryable in a longer locale", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(120_000);
  await testPage
    .context()
    .addCookies([{ name: "kandev_locale", value: "fr", url: backend.frontendUrl }]);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  await apiClient.setPrimarySession(fixture.liveSessionId);
  const wire = await routeSessionShutdownWire(testPage);
  await openTaskSession(testPage, fixture.task.id, fixture.liveSessionId);
  await expect(testPage.locator("html")).toHaveAttribute("lang", "fr");

  wire.failNext("session.stop", {
    code: "SESSION_SHUTDOWN_UNCONFIRMED",
    message: "leaked internal failure detail",
    details: { kind: "shutdown_unconfirmed" },
  });
  await openTabMenu(testPage, fixture.liveSessionId, "Arrêter");
  const toast = testPage
    .getByTestId("toast-message")
    .filter({ hasText: "Impossible de confirmer l'arrêt." });
  await expect(toast).toBeVisible();
  await expect(testPage.getByText("leaked internal failure detail")).toHaveCount(0);
  const retry = toast.getByRole("button", { name: "Réessayer", exact: true });
  await expect(retry).toBeVisible();
  await waitForFiniteAnimations(toast);
  const box = await toast.boundingBox();
  const viewport = testPage.viewportSize();
  expect(box).toBeTruthy();
  expect(viewport).toBeTruthy();
  expect(box!.x).toBeGreaterThanOrEqual(0);
  expect(box!.x + box!.width).toBeLessThanOrEqual(viewport!.width + 1);
  expect(await toast.evaluate((el) => el.scrollWidth <= el.clientWidth + 1)).toBe(true);
  await testPage.screenshot({
    path: test.info().outputPath("desktop-retry-stop-failure-fr.png"),
  });

  await retry.focus();
  await expect(retry).toBeFocused();
  await testPage.keyboard.press("Enter");
  await expectState(apiClient, fixture.liveSessionId, "CANCELLED");
  await expect(testPage.getByTestId("toast-message")).toHaveCount(0);
  expect(wire.requestCount("session.stop")).toBe(2);
  await testPage.screenshot({
    path: test.info().outputPath("desktop-retry-stop-success-fr.png"),
  });
});

test("allows fresh desktop stops after dismissing or waiting out a failed toast", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  await apiClient.setPrimarySession(fixture.liveSessionId);
  const wire = await routeSessionShutdownWire(testPage);
  await openTaskSession(testPage, fixture.task.id, fixture.liveSessionId);

  wire.failNext("session.stop", {
    code: "SESSION_SHUTDOWN_UNCONFIRMED",
    message: "leaked internal failure detail",
    details: { kind: "shutdown_unconfirmed" },
  });
  await openTabMenu(testPage, fixture.liveSessionId, "Stop");
  const failureToast = testPage
    .getByTestId("toast-message")
    .filter({ hasText: "Could not confirm shutdown." });
  await expect(failureToast).toBeVisible();
  expect(wire.requestCount("session.stop")).toBe(1);
  await failureToast.getByRole("button", { name: "Dismiss notification" }).click();
  await expect(failureToast).toHaveCount(0);
  await expect(
    testPage.getByTestId(`session-shutdown-feedback-${fixture.liveSessionId}`),
  ).toHaveCount(0);

  await openTabMenu(testPage, fixture.liveSessionId, "Stop");
  await expect.poll(() => wire.requestCount("session.stop")).toBe(2);
  await expectState(apiClient, fixture.liveSessionId, "CANCELLED");
  await expect(testPage.getByTestId("toast-message")).toHaveCount(0);
  expect(wire.requestedSessionIds("session.stop")).toEqual([
    fixture.liveSessionId,
    fixture.liveSessionId,
  ]);
  await testPage.screenshot({
    path: test.info().outputPath("desktop-dismissed-stop-success.png"),
  });

  const second = await seedSessionShutdownTask(apiClient, seedData);
  await openTaskSession(testPage, second.task.id, second.liveSessionId);
  const beforeExpiry = wire.requestCount("session.stop");
  wire.failNext("session.stop", {
    code: "SESSION_SHUTDOWN_UNCONFIRMED",
    message: "leaked expiry failure detail",
    details: { kind: "shutdown_unconfirmed" },
  });
  await openTabMenu(testPage, second.liveSessionId, "Stop");
  await expect(failureToast).toBeVisible();
  expect(wire.requestCount("session.stop")).toBe(beforeExpiry + 1);
  await expect(failureToast).toHaveCount(0, { timeout: 20_000 });
  await expect(
    testPage.getByTestId(`session-shutdown-feedback-${second.liveSessionId}`),
  ).toHaveCount(0);

  await openTabMenu(testPage, second.liveSessionId, "Stop");
  await expect.poll(() => wire.requestCount("session.stop")).toBe(beforeExpiry + 2);
  await expectState(apiClient, second.liveSessionId, "CANCELLED");
  await expect(testPage.getByTestId("toast-message")).toHaveCount(0);
  expect(wire.requestedSessionIds("session.stop").slice(-2)).toEqual([
    second.liveSessionId,
    second.liveSessionId,
  ]);
  await testPage.screenshot({
    path: test.info().outputPath("desktop-expired-stop-success.png"),
  });
});

test("keeps a reachable Refresh toast when a desktop target stays changed", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  await apiClient.setPrimarySession(fixture.liveSessionId);
  const wire = await routeSessionShutdownWire(testPage);
  await openTaskSession(testPage, fixture.task.id, fixture.liveSessionId);

  wire.failNext("session.stop", {
    code: "CONFLICT",
    message: "leaked changed target detail",
    details: { kind: "changed" },
  });
  await openTabMenu(testPage, fixture.liveSessionId, "Stop");
  const changedToast = testPage
    .getByTestId("toast-message")
    .filter({ hasText: "This session changed. Refresh and choose the action again." });
  await expect(changedToast).toBeVisible();
  await expect(testPage.getByText("leaked changed target detail")).toHaveCount(0);
  expect(wire.requestCount("session.stop")).toBe(1);

  const membership = await overrideSessionExecutionOnMembershipReads(
    testPage,
    fixture.task.id,
    fixture.liveSessionId,
    "exec-changed-desktop",
  );
  const refresh = changedToast.getByRole("button", { name: "Refresh", exact: true });
  await expect(refresh).toBeVisible();
  await refresh.click();
  await expect.poll(() => membership.reads()).toBeGreaterThan(0);
  const nextToast = testPage
    .getByTestId("toast-message")
    .filter({ hasText: "This session changed. Refresh and choose the action again." });
  await expect(nextToast).toBeVisible();
  await expect(nextToast.getByRole("button", { name: "Refresh", exact: true })).toBeVisible();
  await expect(testPage.getByTestId("toast-message")).toHaveCount(1);
  expect(wire.requestCount("session.stop")).toBe(1);
  await waitForFiniteAnimations(nextToast);
  await testPage.screenshot({
    path: test.info().outputPath("desktop-refresh-changed-reachable.png"),
  });
  await membership.dispose();
});

test("keeps menu Refresh reachable after dismissing checking status and confirms without replay", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  await apiClient.setPrimarySession(fixture.liveSessionId);
  const wire = await routeSessionShutdownWire(testPage);
  await openTaskSession(testPage, fixture.task.id, fixture.liveSessionId);

  wire.failNext("session.stop", { code: "NOT_FOUND", message: "reconcile" });
  wire.queueStatusResponses(
    { state: "WAITING_FOR_INPUT", shutdown_pending: true },
    { state: "CANCELLED", shutdown_confirmed: true },
  );
  await openTabMenu(testPage, fixture.liveSessionId, "Stop");
  const toast = testPage.getByTestId("toast-message");
  await expect(toast).toContainText("Checking session status...");
  await expect(toast.getByRole("button", { name: "Refresh", exact: true })).toBeVisible();
  expect(wire.requestCount("session.stop")).toBe(1);
  await toast.getByRole("button", { name: "Dismiss notification" }).click();
  await expect(toast).toHaveCount(0);

  await testPage.getByTestId(`session-tab-${fixture.liveSessionId}`).click({ button: "right" });
  const stopItem = testPage.getByRole("menuitem", { name: "Stop", exact: true });
  expect(await stopItem.isEnabled()).toBe(false);
  const refreshItem = testPage.getByRole("menuitem", { name: "Refresh", exact: true });
  await expect(refreshItem).toBeEnabled();
  await testPage.screenshot({
    path: test.info().outputPath("desktop-checking-dismissed-menu-refresh.png"),
  });
  await refreshItem.click();

  await expect(toast).toHaveCount(0);
  await expect(
    testPage.getByTestId(`session-shutdown-feedback-${fixture.liveSessionId}`),
  ).toHaveCount(0);
  expect(wire.requestCount("session.stop")).toBe(1);
  await testPage.getByTestId(`session-tab-${fixture.liveSessionId}`).click({ button: "right" });
  await expect(testPage.getByRole("menuitem", { name: "Resume", exact: true })).toBeVisible();
  await testPage.keyboard.press("Escape");
  await testPage.screenshot({
    path: test.info().outputPath("desktop-checking-refresh-confirmed.png"),
  });
});
