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
}, testInfo) => {
  test.setTimeout(120_000);
  const { parentId, childId, finishChild } = await seedFinishedParent(
    apiClient,
    seedData,
    backend.tmpDir,
  );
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
  await testPage.reload();
  await new SessionPage(testPage).waitForLoad();
  await testPage.getByTestId("mobile-task-picker-trigger").click();
  await expectGroupRing(row);
  await sheet.screenshot({ path: testInfo.outputPath("phone.png") });
  await expectStaticRingWithReducedMotion(testPage, row);

  await finishChild();
  await expect(row.getByTestId("task-state-turn-finished")).toBeVisible({ timeout: 45_000 });
  await expect(row.getByTestId("task-state-group-working")).toHaveCount(0);
});
