import { expect, test } from "../../fixtures/test-base";
import { openInterruptedUsageTask, readInterruptedUsageTotals } from "./interrupted-usage-helpers";

test("phone: shows incomplete usage coverage after a crashed turn and reload", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(120_000);
  const { taskId, sessionId, session } = await openInterruptedUsageTask(
    testPage,
    apiClient,
    seedData,
    "Interrupted usage coverage phone",
  );
  const navTrigger = testPage.getByTestId("app-nav-trigger");
  await navTrigger.tap();
  const navSheet = testPage.getByTestId("app-nav-sheet");
  const usageTrigger = navSheet.getByTestId("conversation-usage-trigger");
  await usageTrigger.tap();
  const drawer = testPage.getByTestId("conversation-usage-drawer");
  await expect(drawer.getByTestId("usage-turn-summary")).toContainText("150");
  await expect(drawer).not.toContainText("Some usage was not recorded");
  await prCapture.screenshot("covered-phone");
  await drawer.getByRole("button", { name: "Close" }).first().tap();

  await navTrigger.tap();
  await navTrigger.tap();
  await session.sendMessageViaButton("/crash");
  await expect(session.recoveryResumeButton()).toBeVisible({ timeout: 30_000 });
  await expect
    .poll(() => readInterruptedUsageTotals(testPage, taskId, sessionId), {
      timeout: 30_000,
      message: "Waiting for the crashed turn to mark session coverage incomplete",
    })
    .toMatchObject({ tokens_total: 150, coverage_complete: false });

  await navTrigger.tap();
  await navSheet.getByTestId("conversation-usage-trigger").tap();
  await expect(drawer).toContainText("Some usage was not recorded. Actual use may be higher.");
  await expect(drawer.getByTestId("usage-turn-summary")).toContainText("150");
  await prCapture.screenshot("coverage-gap-phone");
  await drawer.getByRole("button", { name: "Close" }).first().tap();

  await testPage.reload();
  await session.waitForLoad();
  await navTrigger.tap();
  await navSheet.getByTestId("conversation-usage-trigger").tap();
  await expect(drawer).toContainText("Some usage was not recorded. Actual use may be higher.");
  await expect(drawer.getByTestId("usage-turn-summary")).toContainText("150");
});
