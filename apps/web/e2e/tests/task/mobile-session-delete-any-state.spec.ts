import { expect, type Locator, type Page } from "@playwright/test";
import { test } from "../../fixtures/test-base";
import { openPhoneTaskContext } from "../../helpers/phone-task-navigation";
import {
  expectSessionDeleted,
  resumeByFocusing,
  startLongTurn,
} from "../../helpers/session-delete-any-state";
import { routeSessionShutdownWire, seedSessionShutdownTask } from "../../helpers/session-removal";
import { SessionPage } from "../../pages/session-page";

test.use({ trace: "retain-on-failure" });

async function openPicker(page: Page): Promise<Locator> {
  await openPhoneTaskContext(page);
  const picker = page.getByTestId("mobile-task-context-drawer");
  await expect(picker).toBeVisible();
  return picker;
}

/** Reloads the task without the deleted session in the URL, then checks the picker. */
async function expectOnlySurvivorAfterReload(
  page: Page,
  fixture: { task: { id: string }; liveSessionId: string; survivorId: string },
): Promise<void> {
  await page.goto(`/t/${fixture.task.id}`);
  await openPicker(page);
  await expect(page.getByTestId(`mobile-session-row-${fixture.survivorId}`)).toBeVisible();
  await expect(page.getByTestId(`mobile-session-row-${fixture.liveSessionId}`)).toHaveCount(0);
}

async function askDelete(page: Page, sessionId: string): Promise<void> {
  const row = page.getByTestId(`mobile-session-row-${sessionId}`);
  await row.getByRole("button", { name: "Session actions", exact: true }).tap();
  const item = page.getByRole("menuitem", { name: "Delete", exact: true });
  await expect(item).toBeVisible();
  await page.screenshot({ path: test.info().outputPath("phone-menu.png") });
  await item.tap();
  await expect(page.getByTestId("mobile-session-delete-confirm")).toBeVisible();
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.7
// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.8
test("deletes a session right after a tap resumed it, without a reload", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(180_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  const wire = await routeSessionShutdownWire(testPage);
  const session = new SessionPage(testPage);
  await testPage.goto(`/t/${fixture.task.id}?sessionId=${fixture.liveSessionId}`);
  await session.waitForLoad();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", fixture.liveSessionId);
  const picker = await openPicker(testPage);
  await picker.getByTestId(`mobile-session-row-${fixture.survivorId}`).tap();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", fixture.survivorId);

  await resumeByFocusing(backend, apiClient, fixture.liveSessionId, async () => {
    await openPicker(testPage);
    await testPage.getByTestId(`mobile-session-row-${fixture.liveSessionId}`).tap();
  });

  await openPicker(testPage);
  await askDelete(testPage, fixture.liveSessionId);
  await testPage.getByTestId("mobile-session-delete-confirm").tap();
  await expect(testPage.getByTestId(`mobile-session-row-${fixture.liveSessionId}`)).toHaveCount(0, {
    timeout: 30_000,
  });
  expect(wire.requestCount("session.delete")).toBe(1);
  await expectSessionDeleted(apiClient, fixture);
  await expectOnlySurvivorAfterReload(testPage, fixture);
});

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.7
test("explains the stop and deletes a working session from the phone menu", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const fixture = await seedSessionShutdownTask(apiClient, seedData);
  const wire = await routeSessionShutdownWire(testPage);
  const session = new SessionPage(testPage);
  await testPage.goto(`/t/${fixture.task.id}?sessionId=${fixture.liveSessionId}`);
  await session.waitForLoad();
  await startLongTurn(session, apiClient, fixture.liveSessionId);

  await openPicker(testPage);
  await askDelete(testPage, fixture.liveSessionId);
  await expect(
    testPage.getByText("The agent is still working. It will be stopped first."),
  ).toBeVisible();
  await testPage.screenshot({ path: test.info().outputPath("phone-confirm.png") });
  await testPage.getByTestId("mobile-session-delete-confirm").tap();
  await expect(testPage.getByTestId(`mobile-session-row-${fixture.liveSessionId}`)).toHaveCount(0, {
    timeout: 30_000,
  });
  expect(wire.requestCount("session.delete")).toBe(1);
  expect(wire.requestCount("session.stop")).toBe(0);
  await expectSessionDeleted(apiClient, fixture);
  await expectOnlySurvivorAfterReload(testPage, fixture);
});
