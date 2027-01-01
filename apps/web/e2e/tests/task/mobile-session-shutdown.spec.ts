import { openPhoneTaskContext } from "../../helpers/phone-task-navigation";
import { expect, type Locator, type Page } from "@playwright/test";
import { test } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { SessionPage } from "../../pages/session-page";
import { dwell } from "../../helpers/causal-waits";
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

async function openPicker(page: Page): Promise<Locator> {
  await openPhoneTaskContext(page);
  const picker = page.getByTestId("mobile-task-context-drawer");
  await expect(picker).toBeVisible();
  return picker;
}

async function openRowActions(page: Page, sessionId: string, item: string): Promise<void> {
  const row = page.getByTestId(`mobile-session-row-${sessionId}`);
  await row.getByRole("button", { name: "Session actions", exact: true }).tap();
  await page.getByRole("menuitem", { name: item, exact: true }).tap();
}

async function deleteFromPicker(page: Page, sessionId: string): Promise<void> {
  await openRowActions(page, sessionId, "Delete");
  const confirmation = page.getByTestId("mobile-session-delete-confirm");
  await expect(confirmation).toBeVisible();
  await confirmation.tap();
}

test("completes slow mobile stop and delete with pending feedback and reload readback", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  await apiClient.setPrimarySession(fixture.liveSessionId);
  const wire = await routeSessionShutdownWire(testPage);
  const session = await openTaskSession(testPage, fixture.task.id, fixture.liveSessionId);
  const picker = await openPicker(testPage);

  wire.holdNext("session.stop");
  const stopHeld = wire.waitForHeld();
  await openRowActions(testPage, fixture.liveSessionId, "Stop");
  await stopHeld;
  const stopFeedback = testPage.getByTestId(
    `mobile-session-feedback-wrap-${fixture.liveSessionId}`,
  );
  await expect(stopFeedback).toBeVisible();
  const stopStatus = stopFeedback.getByTestId(`session-shutdown-feedback-${fixture.liveSessionId}`);
  await expect(stopStatus).toHaveAttribute("data-phase", "pending");
  await expect(stopStatus).toContainText("Stopping session...");
  await expect(stopStatus).toHaveAttribute("aria-busy", "true");
  await expect(picker).toBeVisible();
  expect(wire.requestCount("session.stop")).toBe(1);
  await testPage.screenshot({ path: test.info().outputPath("phone-slow-stop-pending.png") });

  await picker.getByTestId(`mobile-session-row-${fixture.survivorId}`).tap();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", fixture.survivorId);
  await openPicker(testPage);
  await expect(stopFeedback).toBeVisible();
  await expect(stopStatus).toContainText("Stopping session...");

  wire.releaseHeld();
  await expect(stopFeedback).toHaveCount(0);
  await expectState(apiClient, fixture.liveSessionId, "CANCELLED");
  expect(wire.requestCount("session.stop")).toBe(1);
  expect(wire.requestedSessionIds("session.stop")).toEqual([fixture.liveSessionId]);
  await expectHistory(apiClient, fixture.liveSessionId, "Live history retained");
  await testPage.screenshot({ path: test.info().outputPath("phone-slow-stop-success.png") });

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
  const deletePicker = await openPicker(testPage);
  wire.holdNext("session.delete");
  const deleteHeld = wire.waitForHeld();
  await openRowActions(testPage, fixture.deletableId, "Delete");
  const confirmation = testPage.getByTestId("mobile-session-delete-confirm");
  await expect(confirmation).toBeVisible();
  await confirmation.tap();
  await deleteHeld;
  const deleteFeedback = testPage.getByTestId(
    `mobile-session-feedback-wrap-${fixture.deletableId}`,
  );
  await expect(deleteFeedback).toBeVisible();
  await expect(
    deleteFeedback.getByTestId(`session-shutdown-feedback-${fixture.deletableId}`),
  ).toContainText("Deleting session...");
  expect(wire.requestCount("session.delete")).toBe(1);
  await testPage.screenshot({
    path: test.info().outputPath("phone-slow-delete-pending.png"),
  });

  wire.releaseHeld();
  await expect(testPage.getByTestId(`mobile-session-row-${fixture.deletableId}`)).toHaveCount(0);
  await expectMembership(
    apiClient,
    fixture.task.id,
    (sessions) =>
      !sessions.some((row) => row.id === fixture.deletableId) &&
      sessions.some((row) => row.id === fixture.survivorId),
  );
  const promoted = (await apiClient.listTaskSessions(fixture.task.id)).sessions.find(
    (row) => row.is_primary,
  );
  expect(promoted).toBeTruthy();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", promoted!.id);
  expect(wire.requestCount("session.delete")).toBe(1);
  expect(wire.requestedSessionIds("session.delete")).toEqual([fixture.deletableId]);
  await testPage.screenshot({
    path: test.info().outputPath("phone-slow-delete-success.png"),
  });

  await expect(deletePicker.getByTestId(`mobile-session-row-${fixture.deletableId}`)).toHaveCount(
    0,
  );
  await deletePicker.getByTestId(`mobile-session-row-${fixture.survivorId}`).tap();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", fixture.survivorId);
  await expect(
    session.activeChat().getByText("Surviving conversation", { exact: true }),
  ).toBeVisible();
  await testPage.goto(`/t/${fixture.task.id}`);
  await session.waitForLoad();
  await openPicker(testPage);
  await expect(testPage.getByTestId(`mobile-session-row-${fixture.deletableId}`)).toHaveCount(0);
  await expect(testPage.getByTestId(`mobile-session-row-${fixture.survivorId}`)).toBeVisible();
  expect(wire.requestCount("session.delete")).toBe(1);
});

test("retries a failed mobile stop by touch after closing the picker and denies delete", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  await apiClient.setPrimarySession(fixture.liveSessionId);
  const wire = await routeSessionShutdownWire(testPage);
  const session = await openTaskSession(testPage, fixture.task.id, fixture.liveSessionId);
  await openPicker(testPage);

  wire.failNext("session.stop", {
    code: "SESSION_SHUTDOWN_UNCONFIRMED",
    message: "leaked internal failure detail",
    details: { kind: "shutdown_unconfirmed" },
  });
  await openRowActions(testPage, fixture.liveSessionId, "Stop");
  const failure = testPage.getByTestId(`session-shutdown-feedback-${fixture.liveSessionId}`);
  await expect(failure).toBeVisible();
  await expect(failure).toHaveAttribute("data-phase", "failed");
  await expect(failure).toHaveAttribute("data-reason", "unconfirmed");
  await expect(failure).toContainText("Could not confirm shutdown.");
  await expect(testPage.getByText("leaked internal failure detail")).toHaveCount(0);
  await expectState(apiClient, fixture.liveSessionId, "WAITING_FOR_INPUT");
  expect(wire.requestCount("session.stop")).toBe(1);
  const retry = testPage.getByTestId(`session-shutdown-retry-${fixture.liveSessionId}`);
  const retryBox = await retry.boundingBox();
  const rowBox = await testPage
    .getByTestId(`mobile-session-row-${fixture.liveSessionId}`)
    .boundingBox();
  expect(retryBox).toBeTruthy();
  expect(rowBox).toBeTruthy();
  expect(retryBox!.height).toBeGreaterThanOrEqual(44);
  expect(retryBox!.width).toBeGreaterThan(rowBox!.width * 0.75);
  await testPage.screenshot({ path: test.info().outputPath("phone-retry-stop-failure.png") });

  await testPage.keyboard.press("Escape");
  await expect(testPage.getByTestId("mobile-task-context-drawer")).toBeHidden();
  await openPicker(testPage);
  await expect(failure).toBeVisible();
  await testPage.getByTestId(`session-shutdown-retry-${fixture.liveSessionId}`).tap();
  await expectState(apiClient, fixture.liveSessionId, "CANCELLED");
  await expect(failure).toHaveCount(0);
  expect(wire.requestCount("session.stop")).toBe(2);
  expect(wire.requestedSessionIds("session.stop")).toEqual([
    fixture.liveSessionId,
    fixture.liveSessionId,
  ]);
  await expectHistory(apiClient, fixture.liveSessionId, "Live history retained");
  await expect(testPage.getByTestId("toast-message")).toHaveCount(0);
  await testPage.screenshot({ path: test.info().outputPath("phone-retry-stop-success.png") });

  wire.failNext("session.delete", {
    code: "FORBIDDEN",
    message: "leaked permission detail",
    details: { session_id: fixture.deletableId },
  });
  await deleteFromPicker(testPage, fixture.deletableId);
  const denied = testPage.getByTestId(`session-shutdown-feedback-${fixture.deletableId}`);
  await expect(denied).toBeVisible();
  await expect(denied).toHaveAttribute("data-phase", "failed");
  await expect(denied).toHaveAttribute("data-reason", "denied");
  await expect(denied).toContainText("You do not have permission to change this session.");
  await expect(testPage.getByText("leaked permission detail")).toHaveCount(0);
  await expect(testPage.getByTestId(`session-shutdown-retry-${fixture.deletableId}`)).toHaveCount(
    0,
  );
  expect(wire.requestCount("session.delete")).toBe(1);
  await expectMembership(apiClient, fixture.task.id, (sessions) =>
    sessions.some((row) => row.id === fixture.deletableId),
  );
  await testPage.screenshot({ path: test.info().outputPath("phone-retry-delete-denied.png") });

  await testPage.keyboard.press("Escape");
  await testPage.reload();
  await session.waitForLoad();
  const picker = await openPicker(testPage);
  await expect(picker.getByTestId(`mobile-session-row-${fixture.deletableId}`)).toBeVisible();
  expect(wire.requestCount("session.delete")).toBe(1);
});

test("retries a failed mobile delete on its original row after switching targets", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  await apiClient.setPrimarySession(fixture.liveSessionId);
  const wire = await routeSessionShutdownWire(testPage);
  const session = await openTaskSession(testPage, fixture.task.id, fixture.liveSessionId);
  const picker = await openPicker(testPage);

  wire.failNext("session.delete", {
    code: "SESSION_SHUTDOWN_UNCONFIRMED",
    message: "leaked delete detail",
    details: { kind: "shutdown_unconfirmed" },
  });
  await deleteFromPicker(testPage, fixture.deletableId);
  const failure = testPage.getByTestId(`session-shutdown-feedback-${fixture.deletableId}`);
  await expect(failure).toBeVisible();
  await expect(failure).toHaveAttribute("data-reason", "unconfirmed");
  await expect(testPage.getByText("leaked delete detail")).toHaveCount(0);
  expect(wire.requestCount("session.delete")).toBe(1);
  await testPage.screenshot({ path: test.info().outputPath("phone-retry-delete-failure.png") });

  await picker.getByTestId(`mobile-session-row-${fixture.survivorId}`).tap();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", fixture.survivorId);
  await openPicker(testPage);
  await expect(failure).toBeVisible();
  await testPage.getByTestId(`session-shutdown-retry-${fixture.deletableId}`).tap();
  await expectMembership(
    apiClient,
    fixture.task.id,
    (sessions) => !sessions.some((row) => row.id === fixture.deletableId),
  );
  await expect(testPage.getByTestId(`mobile-session-row-${fixture.deletableId}`)).toHaveCount(0);
  expect(wire.requestCount("session.delete")).toBe(2);
  expect(wire.requestedSessionIds("session.delete")).toEqual([
    fixture.deletableId,
    fixture.deletableId,
  ]);
  await testPage.screenshot({ path: test.info().outputPath("phone-retry-delete-success.png") });

  await testPage.reload();
  await session.waitForLoad();
  await openPicker(testPage);
  await expect(testPage.getByTestId(`mobile-session-row-${fixture.deletableId}`)).toHaveCount(0);
  await expect(testPage.getByTestId(`mobile-session-row-${fixture.survivorId}`)).toBeVisible();
  expect(wire.requestCount("session.delete")).toBe(2);
});

test("reconciles a lost mobile stop reply without resubmitting", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  await apiClient.setPrimarySession(fixture.liveSessionId);
  const wire = await routeSessionShutdownWire(testPage);
  const session = await openTaskSession(testPage, fixture.task.id, fixture.liveSessionId);
  await openPicker(testPage);

  wire.dropNextReplyAfterCommit("session.stop");
  await openRowActions(testPage, fixture.liveSessionId, "Stop");
  await expectState(apiClient, fixture.liveSessionId, "CANCELLED");
  await expect
    .poll(() => wire.droppedReplyCount(), { message: "Drop the committed stop reply" })
    .toBe(1);
  const feedback = testPage.getByTestId(`session-shutdown-feedback-${fixture.liveSessionId}`);
  await expect(feedback).toHaveCount(0, { timeout: 30_000 });
  await dwell(
    testPage,
    500,
    "negative-assertion",
    "Reconnect reconciliation must not resubmit the committed stop",
  );
  expect(wire.requestCount("session.stop")).toBe(1);
  await expectHistory(apiClient, fixture.liveSessionId, "Live history retained");
  await testPage.screenshot({ path: test.info().outputPath("phone-lost-stop-reconciled.png") });

  await testPage.keyboard.press("Escape");
  await testPage.reload();
  await session.waitForLoad();
  await expectState(apiClient, fixture.liveSessionId, "CANCELLED");
  await expect(session.activeChat()).toHaveAttribute("data-session-id", fixture.liveSessionId);
  await expect(
    session.activeChat().getByText("Live history retained", { exact: true }),
  ).toBeVisible();
  await openPicker(testPage);
  await expect(testPage.getByTestId(`mobile-session-row-${fixture.liveSessionId}`)).toBeVisible();
  expect(wire.requestCount("session.stop")).toBe(1);
});

test("reconciles a lost mobile delete reply once and selects the survivor", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  const sessionsBeforeDelete = (await apiClient.listTaskSessionDetails(fixture.task.id)).sessions;
  expect(sessionsBeforeDelete.filter((row) => row.state === "RUNNING")).toHaveLength(0);
  const latestActivitySession = [...sessionsBeforeDelete]
    .filter((row) => row.last_activity_at)
    .sort(
      (left, right) => Date.parse(right.last_activity_at!) - Date.parse(left.last_activity_at!),
    )[0];
  expect(latestActivitySession?.id).toBe(fixture.survivorId);
  await apiClient.setPrimarySession(fixture.deletableId);
  const wire = await routeSessionShutdownWire(testPage);
  const session = await openTaskSession(testPage, fixture.task.id, fixture.deletableId);
  const picker = await openPicker(testPage);

  wire.dropNextReplyAfterCommit("session.delete");
  await deleteFromPicker(testPage, fixture.deletableId);
  await expectMembership(
    apiClient,
    fixture.task.id,
    (sessions) => !sessions.some((row) => row.id === fixture.deletableId),
  );
  await expect
    .poll(() => wire.droppedReplyCount(), { message: "Drop the committed delete reply" })
    .toBe(1);
  const feedback = testPage.getByTestId(`session-shutdown-feedback-${fixture.deletableId}`);
  await expect(feedback).toHaveCount(0, { timeout: 30_000 });
  await expect(picker.getByTestId(`mobile-session-row-${fixture.deletableId}`)).toHaveCount(0);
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
  await testPage.screenshot({ path: test.info().outputPath("phone-lost-delete-reconciled.png") });

  await testPage.goto(`/t/${fixture.task.id}`);
  await session.waitForLoad();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", fixture.survivorId);
  await openPicker(testPage);
  await expect(testPage.getByTestId(`mobile-session-row-${fixture.deletableId}`)).toHaveCount(0);
  await expect(testPage.getByTestId(`mobile-session-row-${fixture.survivorId}`)).toBeVisible();
  expect(wire.requestCount("session.delete")).toBe(1);
});

test("allows a fresh mobile stop after an inline delete refusal", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  await apiClient.setPrimarySession(fixture.liveSessionId);
  const wire = await routeSessionShutdownWire(testPage);
  await openTaskSession(testPage, fixture.task.id, fixture.liveSessionId);
  await openPicker(testPage);

  wire.failNext("session.delete", {
    code: "CONFLICT",
    message: "leaked ineligible detail",
    details: { kind: "ineligible" },
  });
  await deleteFromPicker(testPage, fixture.liveSessionId);
  const refused = testPage.getByTestId(`session-shutdown-feedback-${fixture.liveSessionId}`);
  await expect(refused).toBeVisible();
  await expect(refused).toHaveAttribute("data-phase", "failed");
  await expect(refused).toHaveAttribute("data-reason", "ineligible");
  await expect(refused).toContainText("This action is not available for this session.");
  await expect(testPage.getByText("leaked ineligible detail")).toHaveCount(0);
  await expect(testPage.getByTestId(`session-shutdown-retry-${fixture.liveSessionId}`)).toHaveCount(
    0,
  );
  expect(wire.requestCount("session.delete")).toBe(1);
  await expectState(apiClient, fixture.liveSessionId, "WAITING_FOR_INPUT");
  await testPage.screenshot({ path: test.info().outputPath("phone-inline-refusal.png") });

  await openRowActions(testPage, fixture.liveSessionId, "Stop");
  await expect.poll(() => wire.requestCount("session.stop")).toBe(1);
  await expectState(apiClient, fixture.liveSessionId, "CANCELLED");
  await expect(refused).toHaveCount(0);
  expect(wire.requestCount("session.delete")).toBe(1);
  expect(wire.requestedSessionIds("session.stop")).toEqual([fixture.liveSessionId]);
  await expect(testPage.getByTestId(`mobile-session-row-${fixture.liveSessionId}`)).toBeVisible();
  await testPage.screenshot({
    path: test.info().outputPath("phone-inline-refusal-stop-success.png"),
  });
});

test("keeps mobile inline Refresh reachable while the target stays changed", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  await apiClient.setPrimarySession(fixture.liveSessionId);
  const wire = await routeSessionShutdownWire(testPage);
  await openTaskSession(testPage, fixture.task.id, fixture.liveSessionId);
  await openPicker(testPage);

  wire.failNext("session.stop", {
    code: "CONFLICT",
    message: "leaked changed target detail",
    details: { kind: "changed" },
  });
  await openRowActions(testPage, fixture.liveSessionId, "Stop");
  const feedback = testPage.getByTestId(`session-shutdown-feedback-${fixture.liveSessionId}`);
  await expect(feedback).toBeVisible();
  await expect(feedback).toHaveAttribute("data-phase", "failed");
  await expect(feedback).toHaveAttribute("data-reason", "changed");
  await expect(feedback).toContainText(
    "This session changed. Refresh and choose the action again.",
  );
  await expect(testPage.getByText("leaked changed target detail")).toHaveCount(0);
  const refresh = testPage.getByTestId(`session-shutdown-refresh-${fixture.liveSessionId}`);
  await expect(refresh).toBeVisible();
  expect(wire.requestCount("session.stop")).toBe(1);

  const membership = await overrideSessionExecutionOnMembershipReads(
    testPage,
    fixture.task.id,
    fixture.liveSessionId,
    "exec-changed-phone",
  );
  await refresh.tap();
  await expect.poll(() => membership.reads()).toBeGreaterThan(0);
  await expect(feedback).toBeVisible();
  await expect(feedback).toHaveAttribute("data-reason", "changed");
  await expect(refresh).toBeVisible();
  await refresh.tap();
  await expect.poll(() => membership.reads()).toBeGreaterThan(1);
  await expect(feedback).toHaveAttribute("data-reason", "changed");
  await expect(refresh).toBeVisible();
  expect(wire.requestCount("session.stop")).toBe(1);
  await testPage.screenshot({
    path: test.info().outputPath("phone-refresh-changed-reachable.png"),
  });
  await membership.dispose();
});

test("refreshes checking mobile status once without replaying stop", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  await apiClient.setPrimarySession(fixture.liveSessionId);
  const wire = await routeSessionShutdownWire(testPage);
  await openTaskSession(testPage, fixture.task.id, fixture.liveSessionId);
  await openPicker(testPage);

  wire.failNext("session.stop", { code: "NOT_FOUND", message: "reconcile" });
  wire.queueStatusResponses(
    { state: "WAITING_FOR_INPUT", shutdown_pending: true },
    { state: "CANCELLED", shutdown_confirmed: true },
  );
  await openRowActions(testPage, fixture.liveSessionId, "Stop");
  const feedback = testPage.getByTestId(`session-shutdown-feedback-${fixture.liveSessionId}`);
  await expect(feedback).toBeVisible();
  await expect(feedback).toHaveAttribute("data-phase", "checking");
  await expect(feedback).toHaveAttribute("data-reason", "pending");
  await expect(feedback).toContainText("Checking session status...");
  const refresh = testPage.getByTestId(`session-shutdown-refresh-${fixture.liveSessionId}`);
  await expect(refresh).toBeVisible();
  expect(wire.requestCount("session.stop")).toBe(1);
  await testPage.screenshot({ path: test.info().outputPath("phone-checking-refresh.png") });

  await refresh.tap();
  await expect(feedback).toHaveCount(0);
  expect(wire.requestCount("session.stop")).toBe(1);
  await expect(testPage.getByTestId("toast-message")).toHaveCount(0);
  await testPage.screenshot({
    path: test.info().outputPath("phone-checking-refresh-confirmed.png"),
  });
});
