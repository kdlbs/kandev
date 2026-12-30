import { expect, type Locator, type Page } from "@playwright/test";
import { test } from "../../fixtures/test-base";
import {
  expectSessionDeleted,
  resumeByFocusing,
  startLongTurn,
} from "../../helpers/session-delete-any-state";
import { routeSessionShutdownWire, seedSessionShutdownTask } from "../../helpers/session-removal";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { SessionPage } from "../../pages/session-page";

test.use({ trace: "retain-on-failure" });

const STOP_SENTENCE = "The agent is still working. It will be stopped first.";

async function openSession(page: Page, taskId: string, sessionId: string): Promise<SessionPage> {
  const session = new SessionPage(page);
  await page.goto(`/t/${taskId}?sessionId=${sessionId}`);
  await session.waitForLoad();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", sessionId);
  return session;
}

async function expectBesideAnchor(page: Page, popover: Locator, anchor: Locator): Promise<void> {
  await waitForFiniteAnimations(popover);
  const [box, target] = await Promise.all([popover.boundingBox(), anchor.boundingBox()]);
  const viewport = page.viewportSize();
  if (!box || !target || !viewport) throw new Error("Missing popover geometry");
  expect(box.y - (target.y + target.height)).toBeGreaterThanOrEqual(0);
  expect(box.y - (target.y + target.height)).toBeLessThanOrEqual(24);
  expect(box.x).toBeGreaterThanOrEqual(0);
  expect(box.x + box.width).toBeLessThanOrEqual(viewport.width);
  expect(box.y + box.height).toBeLessThanOrEqual(viewport.height);
  expect(box.x).toBeLessThanOrEqual(target.x + target.width);
  expect(box.x + box.width).toBeGreaterThanOrEqual(target.x);
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.7
// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.8
test("deletes a session right after focusing resumed it, without a reload", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(180_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  const wire = await routeSessionShutdownWire(testPage);
  const session = await openSession(testPage, fixture.task.id, fixture.liveSessionId);
  await session.sessionTabBySessionId(fixture.survivorId).click();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", fixture.survivorId);

  await resumeByFocusing(backend, apiClient, fixture.liveSessionId, () =>
    session.sessionTabBySessionId(fixture.liveSessionId).click(),
  );

  await session.sessionTabCloseButton(fixture.liveSessionId).click();
  await testPage.getByTestId("session-delete-confirm").click();
  await expect(session.sessionTabBySessionId(fixture.liveSessionId)).toHaveCount(0, {
    timeout: 30_000,
  });
  await expect(testPage.getByTestId("toast-message")).toHaveCount(0);
  expect(wire.requestCount("session.delete")).toBe(1);
  await expectSessionDeleted(apiClient, fixture);
  await testPage.goto(`/t/${fixture.task.id}`);
  await session.waitForLoad();
  await expect(session.sessionTabBySessionId(fixture.survivorId)).toBeVisible();
  await expect(session.sessionTabBySessionId(fixture.liveSessionId)).toHaveCount(0);
});

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.7
// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.9
test("confirms beside the tab and deletes a working session once", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  const wire = await routeSessionShutdownWire(testPage);
  const session = await openSession(testPage, fixture.task.id, fixture.liveSessionId);
  await startLongTurn(session, apiClient, fixture.liveSessionId);

  const close = session.sessionTabCloseButton(fixture.liveSessionId);
  const popover = testPage.getByTestId("session-delete-confirm-popover");
  await close.click();
  await expect(popover).toContainText(STOP_SENTENCE);
  await expect(popover.getByRole("button", { name: "Cancel", exact: true })).toBeFocused();
  await expect(session.alertDialog()).toHaveCount(0);
  await expect(testPage.locator('[data-slot="alert-dialog-overlay"]')).toHaveCount(0);
  await expectBesideAnchor(testPage, popover, close);
  await testPage.screenshot({ path: test.info().outputPath("desktop-anchored-confirm.png") });

  await testPage.keyboard.press("Escape");
  await expect(popover).toHaveCount(0);
  await close.click();
  await expect(popover).toBeVisible();
  const chat = await session.activeChat().boundingBox();
  if (!chat) throw new Error("Missing chat geometry");
  await testPage.mouse.click(chat.x + chat.width / 2, chat.y + chat.height / 2);
  await expect(popover).toHaveCount(0);
  expect(wire.requestCount("session.delete")).toBe(0);

  await close.click();
  wire.holdNext("session.delete");
  const held = wire.waitForHeld();
  await popover.getByTestId("session-delete-confirm").click();
  await held;
  await expect(close).toBeDisabled();
  await expect(close.getByRole("status")).toBeVisible();
  await testPage.screenshot({ path: test.info().outputPath("desktop-running-pending.png") });
  wire.releaseHeld();

  await expect(session.sessionTabBySessionId(fixture.liveSessionId)).toHaveCount(0, {
    timeout: 30_000,
  });
  await expect(testPage.getByTestId("toast-message")).toHaveCount(0);
  expect(wire.requestCount("session.delete")).toBe(1);
  expect(wire.requestCount("session.stop")).toBe(0);
  await expectSessionDeleted(apiClient, fixture);
  await testPage.goto(`/t/${fixture.task.id}`);
  await session.waitForLoad();
  await expect(session.sessionTabBySessionId(fixture.survivorId)).toBeVisible();
  await expect(session.sessionTabBySessionId(fixture.liveSessionId)).toHaveCount(0);
});

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.9
test("keeps the tab confirmation inside a narrow desktop viewport", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  await testPage.setViewportSize({ width: 1024, height: 700 });
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  const session = await openSession(testPage, fixture.task.id, fixture.liveSessionId);
  const popover = testPage.getByTestId("session-delete-confirm-popover");
  for (const id of [fixture.deletableId, fixture.survivorId, fixture.liveSessionId]) {
    const close = session.sessionTabCloseButton(id);
    await session.sessionTabBySessionId(id).click();
    await close.click();
    await expect(popover).not.toContainText(STOP_SENTENCE);
    await expectBesideAnchor(testPage, popover, close);
    await testPage.keyboard.press("Escape");
    await expect(popover).toHaveCount(0);
  }
});
