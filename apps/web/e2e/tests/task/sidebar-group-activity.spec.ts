import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import {
  expectGroupRing,
  expectStaticRingWithReducedMotion,
  parentRow,
  seedFinishedParent,
} from "./sidebar-group-activity-helpers";

test("a finished parent shows a slow ring while a subtask works", async ({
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
  const session = new SessionPage(testPage);
  await session.waitForLoad();

  const row = parentRow(session.sidebar, parentId);
  const toggle = row.getByTestId("sidebar-subtask-toggle");
  await expect(row.getByTestId("task-state-turn-finished")).toBeVisible({ timeout: 15_000 });
  const restingHeight = (await row.boundingBox())!.height;

  // The subtask starts while it is hidden, so only the page query can report it.
  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await expect(parentRow(session.sidebar, childId)).toHaveCount(0);
  await apiClient.ensureTaskSession(childId);
  await expectGroupRing(row);
  expect((await row.boundingBox())!.height).toBe(restingHeight);

  await testPage.reload();
  await session.waitForLoad();
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await expectGroupRing(row);
  await row.screenshot({ path: testInfo.outputPath("collapsed.png") });

  await toggle.click();
  await expect(parentRow(session.sidebar, childId).getByTestId("task-state-running")).toBeVisible();
  await expectGroupRing(row);
  await session.sidebar.screenshot({ path: testInfo.outputPath("expanded.png") });
  await testPage.emulateMedia({ colorScheme: "dark" });
  await expect(testPage.locator("html")).toHaveClass(/dark/);
  await session.sidebar.screenshot({ path: testInfo.outputPath("dark.png") });
  await testPage.emulateMedia({ colorScheme: "light" });
  await expectStaticRingWithReducedMotion(testPage, row);

  await finishChild();
  await expect(row.getByTestId("task-state-turn-finished")).toBeVisible({ timeout: 45_000 });
  await expect(row.getByTestId("task-state-group-working")).toHaveCount(0);
});
