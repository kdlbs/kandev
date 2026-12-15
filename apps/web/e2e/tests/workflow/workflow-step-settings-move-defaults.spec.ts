import { expect, test } from "../../fixtures/test-base";
import {
  seedMoveOverrideFixture,
  waitForMoveRequest,
} from "./workflow-step-move-overrides-helpers";
import {
  chooseMoveModel,
  expandStepSettings,
  MOVE_MODEL_ID,
  sessionOriginalModel,
  sessionRuntimeModel,
} from "./workflow-step-settings-move-helpers";

/**
 * @covers AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.7, AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.8,
 * AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.2
 */
test("opens on predicted defaults and makes the chosen model the original", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const fixture = await seedMoveOverrideFixture(
    testPage,
    apiClient,
    seedData,
    "Desktop Step Defaults",
  );

  await testPage.getByTestId("proceed-next-step").hover();
  await expect(testPage.getByTestId("proceed-next-step-options")).toBeVisible();
  await expandStepSettings(testPage);

  const profile = testPage.getByTestId("workflow-move-agent-profile");
  await expect(profile).not.toContainText("Step default", { timeout: 15_000 });
  await expect(testPage.getByTestId("workflow-move-start-agent-on")).toHaveAttribute(
    "data-state",
    "on",
  );
  await expect(testPage.getByTestId("workflow-move-plan-mode-off")).toHaveAttribute(
    "data-state",
    "on",
  );
  await expect(testPage.getByTestId("workflow-move-step-settings-toggle")).not.toContainText(
    "changed",
  );
  await expect(testPage.getByTestId("workflow-move-set-as-original")).toBeHidden();

  await chooseMoveModel(testPage, /Mock Smart/);
  const setAsOriginal = testPage.getByRole("checkbox", { name: "Make this the original model" });
  await expect(setAsOriginal).toBeVisible({ timeout: 15_000 });
  await setAsOriginal.check();
  await expect(testPage.getByTestId("workflow-move-step-settings-toggle")).toContainText(
    "1 changed",
  );

  const moveRequest = waitForMoveRequest(testPage, fixture.taskId);
  await testPage.getByTestId("workflow-move-submit").click();
  const payload = (await moveRequest).postDataJSON() as {
    entry_options?: Record<string, unknown>;
  };
  expect(payload.entry_options).toEqual({ model: MOVE_MODEL_ID, set_as_original: true });

  await expect
    .poll(() => sessionRuntimeModel(apiClient, fixture.primarySessionId), { timeout: 30_000 })
    .toBe(MOVE_MODEL_ID);
  await expect
    .poll(() => sessionOriginalModel(apiClient, fixture.primarySessionId), { timeout: 30_000 })
    .toBe(MOVE_MODEL_ID);
});
