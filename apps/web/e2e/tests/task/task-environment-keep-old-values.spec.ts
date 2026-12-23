import { expect, test } from "../../fixtures/test-base";
import { openTaskSession } from "../../helpers/session";
import {
  bindReloadSecrets,
  captureReloadSurface,
  changeReloadInputs,
  cleanupReloadFixture,
  newReloadFixture,
  startReloadTask,
} from "./task-environment-reload-helpers";

const WHY = "Environment settings changed after this agent started. It still uses the old values.";

test.describe("Keep old environment values", () => {
  test("explains the warning, keeps old values across a page reload, and brings it back", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(240_000);
    const fixture = newReloadFixture();
    try {
      await bindReloadSecrets(apiClient, seedData, "Keep old values", fixture);
      const task = await startReloadTask(apiClient, seedData, "Keep old values", fixture);
      await changeReloadInputs(apiClient, seedData, fixture);

      await openTaskSession(testPage, task.taskId);
      const warning = testPage.getByTestId("env-chat-warning");
      await expect(testPage.getByTestId("env-chat-warning-why")).toHaveText(WHY, {
        timeout: 30_000,
      });
      await expect(warning).toContainText("Reload restarts the agent and keeps the conversation.");
      await captureReloadSurface(testPage, "desktop/warning-reason", "Reason line leads.");

      await warning.getByTestId("env-chat-warning-keep").click();
      const chip = testPage.getByRole("button", {
        name: "The agent uses old environment values. Show the warning.",
      });
      await expect(chip).toBeVisible();
      await expect(warning).toHaveCount(0);

      await testPage.reload();
      await expect(chip).toBeVisible({ timeout: 30_000 });
      await expect(testPage.getByTestId("env-chat-warning")).toHaveCount(0);
      await captureReloadSurface(testPage, "desktop/kept-icon", "Toolbar icon replaces warning.");

      await chip.click();
      await expect(testPage.getByTestId("env-chat-warning-why")).toBeVisible({ timeout: 30_000 });
      await expect(chip).toHaveCount(0);
    } finally {
      await cleanupReloadFixture(apiClient, seedData, fixture);
    }
  });
});
