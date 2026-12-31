import { test, expect } from "../../fixtures/test-base";
import {
  configureEarlyStopInSettings,
  createEarlyStopWorkflow,
  expectEarlyStopJourneyAfterReload,
  startEarlyStopTask,
} from "./workflow-early-stop-helpers";

test.describe("workflow early-stop continuation", () => {
  test("configures one continuation and asks the user after the limit", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(150_000);
    const workflow = await createEarlyStopWorkflow(
      apiClient,
      seedData.workspaceId,
      "Early Stop Continuation Desktop",
    );
    const { panel, option } = await configureEarlyStopInSettings(
      testPage,
      apiClient,
      seedData.workspaceId,
      workflow,
    );
    if (prCapture.capturing) {
      await expect(panel).toBeVisible();
      await expect(option).toBeVisible();
      await prCapture.screenshot("desktop-settings", {
        caption: "Desktop workflow step settings with early-stop continuation enabled",
        locator: option,
      });
    }

    const { task } = await startEarlyStopTask(testPage, apiClient, seedData, workflow, {
      title: "Early stop continuation desktop task",
    });
    await expectEarlyStopJourneyAfterReload(testPage, apiClient, task.id, workflow.workingStepId);
    if (prCapture.capturing) {
      const continuation = testPage
        .getByTestId("user-message-bubble")
        .filter({ hasText: /continuation 1 of 1/ });
      await expect(continuation).toHaveCount(1);
      await expect(testPage.getByText(/has reached its limit of 1 continuation/)).toHaveCount(1);
      await prCapture.screenshot("desktop-conversation", {
        caption: "Desktop conversation showing one continuation and the limit message",
      });
    }
  });
});
