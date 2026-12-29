import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import {
  expectGroupRing,
  expectStaticRingWithReducedMotion,
  parentRow,
  seedFinishedParent,
} from "./sidebar-group-activity-helpers";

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
  const initialTasks = await openPhoneTaskSwitcher(testPage);

  const initialRow = parentRow(initialTasks, parentId);
  await expect(initialRow.getByTestId("task-state-turn-finished")).toBeVisible({ timeout: 15_000 });
  const restingHeight = (await initialRow.boundingBox())!.height;
  await initialRow.getByTestId("sidebar-subtask-toggle").tap();
  await apiClient.ensureTaskSession(childId);

  await expectGroupRing(initialRow);
  expect((await initialRow.boundingBox())!.height).toBe(restingHeight);
  await testPage.reload();
  await new SessionPage(testPage).waitForLoad();
  const tasks = await openPhoneTaskSwitcher(testPage);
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
