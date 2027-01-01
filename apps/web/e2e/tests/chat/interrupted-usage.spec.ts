import { expect, test } from "./native-workflow-usage-fixture";
import { openInterruptedUsageTask, readInterruptedUsageTotals } from "./interrupted-usage-helpers";

test("shows incomplete coverage after a crashed turn and reload", async ({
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
    "Interrupted usage coverage desktop",
  );
  const trigger = testPage.getByTestId("chat-status-bar").getByTestId("conversation-usage-trigger");
  await trigger.click();
  const popover = testPage.getByTestId("conversation-usage-popover");
  await expect(popover.getByTestId("usage-turn-summary")).toContainText("150");
  await expect(popover).not.toContainText("Some usage was not recorded");
  await prCapture.screenshot("covered-desktop");
  await testPage.keyboard.press("Escape");

  await session.sendMessage("/crash");
  await expect(session.recoveryResumeButton()).toBeVisible({ timeout: 30_000 });
  await expect
    .poll(() => readInterruptedUsageTotals(testPage, taskId, sessionId), {
      timeout: 30_000,
      message: "Waiting for the crashed turn to mark session coverage incomplete",
    })
    .toMatchObject({ tokens_total: 150, coverage_complete: false });

  await trigger.click();
  await expect(popover).toContainText("Some usage was not recorded. Actual use may be higher.");
  await expect(popover.getByTestId("usage-turn-summary")).toContainText("150");
  await prCapture.screenshot("coverage-gap-desktop");

  await testPage.reload();
  await session.waitForLoad();
  await trigger.click();
  await expect(popover).toContainText("Some usage was not recorded. Actual use may be higher.");
  await expect(popover.getByTestId("usage-turn-summary")).toContainText("150");
});
