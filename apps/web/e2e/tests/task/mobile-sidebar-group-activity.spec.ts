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
}, testInfo) => {
  test.setTimeout(120_000);
  const { parentId, childId } = await seedFinishedParent(apiClient, seedData);
  await testPage.goto(`/t/${parentId}`);
  await new SessionPage(testPage).waitForLoad();
  await testPage.getByTestId("mobile-task-picker-trigger").click();

  const sheet = testPage.getByRole("dialog");
  const row = parentRow(sheet, parentId);
  await expect(row.getByTestId("task-state-turn-finished")).toBeVisible({ timeout: 15_000 });
  const restingHeight = (await row.boundingBox())!.height;
  await row.getByTestId("sidebar-subtask-toggle").click();
  await apiClient.ensureTaskSession(childId);

  await expectGroupRing(row);
  expect((await row.boundingBox())!.height).toBe(restingHeight);
  await sheet.screenshot({ path: testInfo.outputPath("phone.png") });
  await expectStaticRingWithReducedMotion(testPage, row);

  await expect(row.getByTestId("task-state-turn-finished")).toBeVisible({ timeout: 45_000 });
  await expect(row.getByTestId("task-state-group-working")).toHaveCount(0);
});
