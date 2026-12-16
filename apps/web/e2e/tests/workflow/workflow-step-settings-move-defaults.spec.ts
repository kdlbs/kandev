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

/** @covers AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.9 */
test("marks changed controls and resets one or all of them", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const fixture = await seedMoveOverrideFixture(testPage, apiClient, seedData, "Desktop Resets");
  await testPage.getByTestId("proceed-next-step").hover();
  await expect(testPage.getByTestId("proceed-next-step-options")).toBeVisible();
  await expandStepSettings(testPage);
  const header = testPage.getByTestId("workflow-move-step-settings-toggle");
  const resetAll = testPage.getByRole("button", { name: "Reset all" });
  const field = (testId: string) =>
    testPage.locator("[data-changed]").filter({ has: testPage.getByTestId(testId) });
  await expect(resetAll).toBeHidden();

  await chooseMoveModel(testPage, /Mock Smart/);
  await testPage.getByTestId("workflow-move-start-agent-off").click();
  await expect(header).toContainText("2 changed");
  await expect(field("workflow-move-model")).toHaveAttribute("data-changed", "true");
  await expect(field("workflow-move-start-agent")).toHaveAttribute("data-changed", "true");
  await expect(field("workflow-move-plan-mode")).toHaveAttribute("data-changed", "false");
  await expect(testPage.getByRole("button", { name: "Use step default" })).toHaveCount(2);

  await testPage.getByTestId("workflow-move-model-reset").click();
  await expect(header).toContainText("1 changed");
  await expect(field("workflow-move-model")).toHaveAttribute("data-changed", "false");

  await resetAll.click();
  await expect(header).not.toContainText("changed");
  await expect(resetAll).toBeHidden();
  await expect(testPage.getByTestId("workflow-move-start-agent-on")).toHaveAttribute(
    "data-state",
    "on",
  );

  const moveRequest = waitForMoveRequest(testPage, fixture.taskId);
  await testPage.getByTestId("workflow-move-submit").click();
  const payload = (await moveRequest).postDataJSON() as { entry_options?: unknown };
  expect(payload.entry_options ?? {}).toEqual({});
});
