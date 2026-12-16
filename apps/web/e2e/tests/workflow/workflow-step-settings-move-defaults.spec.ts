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
 * @covers AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.7, AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.1
 */
test("opens on predicted defaults and keeps the original model after a model move", async ({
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

  let originalModel: string | undefined;
  await expect
    .poll(async () => {
      originalModel = await sessionOriginalModel(apiClient, fixture.primarySessionId);
      return originalModel;
    })
    .toBeTruthy();
  expect(originalModel).not.toBe(MOVE_MODEL_ID);

  await chooseMoveModel(testPage, /Mock Smart/);
  await expect(testPage.getByTestId("workflow-move-step-settings-toggle")).toContainText(
    "1 changed",
  );

  const moveRequest = waitForMoveRequest(testPage, fixture.taskId);
  await testPage.getByTestId("workflow-move-submit").click();
  const payload = (await moveRequest).postDataJSON() as {
    entry_options?: Record<string, unknown>;
  };
  expect(payload.entry_options).toEqual({ model: MOVE_MODEL_ID });

  await expect
    .poll(() => sessionRuntimeModel(apiClient, fixture.primarySessionId), { timeout: 30_000 })
    .toBe(MOVE_MODEL_ID);
  expect(await sessionOriginalModel(apiClient, fixture.primarySessionId)).toBe(originalModel);
});
