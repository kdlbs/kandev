import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import { test, expect } from "../../fixtures/test-base";
import type { Page } from "@playwright/test";
import { SessionPage } from "../../pages/session-page";
import {
  expectGroupRing,
  expectStaticRingWithReducedMotion,
  parentRow,
  seedFinishedParent,
} from "./sidebar-group-activity-helpers";

async function openMobileTaskSwitcher(page: Page) {
  await openPhoneTaskSwitcher(page);
  const context = page.getByTestId("mobile-task-context-drawer");
  await expect(context).toBeVisible();
  await context.getByTestId("mobile-context-switch-task").tap();
  const tasks = page.getByRole("dialog", { name: "Tasks", exact: true });
  await expect(tasks).toBeVisible();
  return tasks;
}

test("the phone task list shows the group activity ring", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  test.setTimeout(120_000);
  const { parentId, childId, finishChild } = await seedFinishedParent(
    apiClient,
    seedData,
    backend.tmpDir,
  );
  await testPage.goto(`/t/${parentId}`);
  await new SessionPage(testPage).waitForLoad();
  const initialTasks = await openMobileTaskSwitcher(testPage);

  const initialRow = parentRow(initialTasks, parentId);
  await expect(initialRow.getByTestId("task-state-turn-finished")).toBeVisible({ timeout: 15_000 });
  const restingHeight = (await initialRow.boundingBox())!.height;
  await initialRow.getByTestId("sidebar-subtask-toggle").tap();
  await apiClient.ensureTaskSession(childId);

  await expectGroupRing(initialRow);
  expect((await initialRow.boundingBox())!.height).toBe(restingHeight);
  await testPage.reload();
  await new SessionPage(testPage).waitForLoad();
  const tasks = await openMobileTaskSwitcher(testPage);
  const row = parentRow(tasks, parentId);
  await expectGroupRing(row);
  await prCapture.screenshot("phone-group-activity", {
    caption: "The task list keeps the parent check inside a slow ring while its subtask works.",
  });
  await expectStaticRingWithReducedMotion(testPage, row);

  await finishChild();
  await expect(row.getByTestId("task-state-turn-finished")).toBeVisible({ timeout: 45_000 });
  await expect(row.getByTestId("task-state-group-working")).toHaveCount(0);
});
