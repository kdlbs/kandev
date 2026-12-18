import { expect, test } from "../../fixtures/test-base";
import {
  seedMoveOverrideFixture,
  waitForMoveRequest,
} from "./workflow-step-move-overrides-helpers";
import {
  chooseMoveModel,
  expandStepSettings,
  MOVE_MODEL_ID,
  sessionRuntimeModel,
} from "./workflow-step-settings-move-helpers";

/** @covers AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.1, AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3 */
test("changes the model from the sidebar task Move menu", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const name = "Context Menu Step Settings";
  const fixture = await seedMoveOverrideFixture(testPage, apiClient, seedData, name);
  await fixture.session.openSidebarTaskContextMenu(`${name} Task`);
  await testPage.getByTestId("task-context-move-to").hover();
  await testPage.getByTestId("task-context-move-step").hover();
  await testPage.getByTestId(`task-context-step-${fixture.targetStepId}`).hover();

  await expect(testPage.getByTestId("workflow-move-preview")).toBeVisible({ timeout: 15_000 });
  await expandStepSettings(testPage);
  await chooseMoveModel(testPage, /Mock Smart/);
  await expect(testPage.getByTestId("workflow-move-step-settings-toggle")).toContainText(
    "1 changed",
  );

  const moveRequest = waitForMoveRequest(testPage, fixture.taskId);
  await testPage.getByTestId("workflow-move-submit").click();
  expect((await moveRequest).postDataJSON()).toMatchObject({
    workflow_step_id: fixture.targetStepId,
    entry_options: { model: MOVE_MODEL_ID },
  });
  await expect
    .poll(() => sessionRuntimeModel(apiClient, fixture.primarySessionId), { timeout: 30_000 })
    .toBe(MOVE_MODEL_ID);
  expect((await apiClient.getTask(fixture.taskId)).primary_session_id).toBe(
    fixture.primarySessionId,
  );
});
