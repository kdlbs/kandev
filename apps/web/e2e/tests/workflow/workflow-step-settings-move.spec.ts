import { expect, test } from "../../fixtures/test-base";
import {
  seedMoveOverrideFixture,
  waitForMoveRequest,
} from "./workflow-step-move-overrides-helpers";
import {
  chooseMoveModel,
  chooseMoveProfile,
  createMoveProfile,
  expandStepSettings,
  MOVE_MODEL_ID,
  MOVE_PROFILE_NAME,
  sessionRuntimeModel,
  waitForProfileSession,
} from "./workflow-step-settings-move-helpers";

/**
 * @covers AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.1, AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.1,
 * AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.1
 */
test("advances on another profile and model without changing the step", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const profile = await createMoveProfile(apiClient, seedData);
  try {
    const fixture = await seedMoveOverrideFixture(
      testPage,
      apiClient,
      seedData,
      "Desktop Step Settings",
    );
    const stepBefore = (await apiClient.listWorkflowSteps(fixture.workflowId)).steps.find(
      (step) => step.id === fixture.targetStepId,
    );

    const nextStepButton = testPage.getByTestId("proceed-next-step");
    await expect(nextStepButton).toBeVisible();
    await nextStepButton.hover();
    await expect(testPage.getByTestId("proceed-next-step-options")).toBeVisible();
    await expandStepSettings(testPage);
    await chooseMoveProfile(testPage, MOVE_PROFILE_NAME);
    await chooseMoveModel(testPage, /Mock Smart/);
    await expect(testPage.getByTestId("workflow-move-step-settings-toggle")).toContainText(
      "2 changed",
    );

    const moveRequest = waitForMoveRequest(testPage, fixture.taskId);
    await testPage.getByTestId("workflow-move-submit").click();
    expect((await moveRequest).postDataJSON()).toMatchObject({
      workflow_step_id: fixture.targetStepId,
      entry_options: { agent_profile_id: profile.id, model: MOVE_MODEL_ID },
    });

    const sessionId = await waitForProfileSession(apiClient, fixture.taskId, profile.id);
    expect(sessionId).not.toBe(fixture.primarySessionId);
    await expect
      .poll(() => sessionRuntimeModel(apiClient, sessionId), { timeout: 30_000 })
      .toBe(MOVE_MODEL_ID);
    const stepAfter = (await apiClient.listWorkflowSteps(fixture.workflowId)).steps.find(
      (step) => step.id === fixture.targetStepId,
    );
    expect(stepAfter).toEqual(stepBefore);
  } finally {
    await apiClient.deleteAgentProfile(profile.id, true).catch(() => undefined);
  }
});
