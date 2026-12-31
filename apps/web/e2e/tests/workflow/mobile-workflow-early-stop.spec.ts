import { test, expect } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { SessionPage } from "../../pages/session-page";
import {
  configureEarlyStopInSettings,
  createEarlyStopWorkflow,
  expectEarlyStopJourneyAfterReload,
  startEarlyStopTask,
} from "./workflow-early-stop-helpers";

test.describe("mobile: workflow early-stop continuation", () => {
  test("saves the policy by touch and continues once before asking the user", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(180_000);
    const workflow = await createEarlyStopWorkflow(
      apiClient,
      seedData.workspaceId,
      "Early Stop Continuation Mobile",
    );
    const { settings, card, option, panel } = await configureEarlyStopInSettings(
      testPage,
      apiClient,
      seedData.workspaceId,
      workflow,
      true,
    );
    const removeButton = option.getByRole("button", {
      name: "Remove Continue after an early stop",
    });
    const countInput = panel.getByTestId(
      `${workflow.workingStepId}-early-stop-max-continues-input`,
    );
    const recipient = panel.getByTestId(`${workflow.workingStepId}-early-stop-recipient-select`);
    for (const control of [removeButton, countInput, recipient]) {
      const box = await control.boundingBox();
      // Playwright's emulated phone scale can report a 44px CSS edge a few
      // ten-thousandths below 44. Keep only that subpixel geometry tolerance.
      expect(box?.height).toBeGreaterThanOrEqual(43.99);
      expect(box?.width).toBeGreaterThanOrEqual(43.99);
    }
    await assertNoDocumentHorizontalOverflow(testPage);
    await expect(
      settings.stepOption(card, workflow.workingStepId, "continue-after-early-stop"),
    ).toBeVisible();
    if (prCapture.capturing) {
      await expect(panel).toBeVisible();
      await expect(option).toBeVisible();
      await prCapture.screenshot("phone-settings", {
        caption: "Phone workflow step settings with early-stop continuation enabled",
        locator: option,
      });
    }

    const { task } = await startEarlyStopTask(testPage, apiClient, seedData, workflow, {
      title: "Early stop continuation mobile task",
      mobile: true,
    });
    await expectEarlyStopJourneyAfterReload(testPage, apiClient, task.id, workflow.workingStepId);
    await assertNoDocumentHorizontalOverflow(testPage);
    if (prCapture.capturing) {
      const session = new SessionPage(testPage);
      await expect(
        session
          .activeChat()
          .getByTestId("user-message-bubble")
          .filter({
            hasText: /continuation 1 of 1/,
          }),
      ).toHaveCount(1);
      await expect(
        session.activeChat().getByText(/has reached its limit of 1 continuation/),
      ).toHaveCount(1);
      await prCapture.screenshot("phone-conversation", {
        caption: "Phone conversation showing one continuation and the limit message",
      });
    }
  });
});
