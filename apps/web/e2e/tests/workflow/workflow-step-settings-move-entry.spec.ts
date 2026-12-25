import { expect, test } from "../../fixtures/test-base";
import {
  seedMoveOverrideFixture,
  TARGET_STEP_MESSAGE,
  waitForMoveRequest,
} from "./workflow-step-move-overrides-helpers";
import {
  chooseMoveProfile,
  createMoveProfile,
  expandStepSettings,
  MOVE_PROFILE_NAME,
  waitForProfileSession,
} from "./workflow-step-settings-move-helpers";

/**
 * @covers AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.2
 */
test("shows plan mode a move turned on for a step without its own plan mode", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const fixture = await seedMoveOverrideFixture(testPage, apiClient, seedData, "Move Plan Mode");
  const planToggle = testPage.getByTestId("plan-mode-toggle-button");
  await expect(planToggle).toHaveAttribute("data-plan-enabled", "false");

  await testPage.getByTestId("proceed-next-step").hover();
  await expect(testPage.getByTestId("proceed-next-step-options")).toBeVisible();
  await expandStepSettings(testPage);
  await testPage.getByTestId("workflow-move-plan-mode-on").click();
  const moveRequest = waitForMoveRequest(testPage, fixture.taskId);
  await testPage.getByTestId("workflow-move-submit").click();
  expect((await moveRequest).postDataJSON().entry_options).toEqual({ plan_mode: true });

  await expect(planToggle).toHaveAttribute("data-plan-enabled", "true", { timeout: 30_000 });
});

/**
 * @covers AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.3, AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4,
 * AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.7, AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.10
 */
test("predicts the agent start a profile switch causes on a step without auto-start", async ({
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
      "Move Switch Start",
    );
    await apiClient.updateWorkflowStep(fixture.targetStepId, { events: { on_enter: [] } });
    await testPage.reload();

    await testPage.getByTestId("proceed-next-step").hover();
    await expect(testPage.getByTestId("proceed-next-step-options")).toBeVisible();
    await expandStepSettings(testPage);
    const startOn = testPage.getByTestId("workflow-move-start-agent-on");
    await expect(startOn).toHaveAttribute("data-state", "off", { timeout: 15_000 });
    const changed = testPage.getByTestId("workflow-move-step-settings-toggle");
    const startReset = testPage.getByTestId("workflow-move-start-agent-reset");
    await startOn.click();
    await expect(startReset).toBeVisible();
    await expect(changed).toContainText("1 changed");

    // The switch makes On the default, so the earlier On choice is no override.
    await chooseMoveProfile(testPage, MOVE_PROFILE_NAME);
    await expect(startOn).toHaveAttribute("data-state", "on", { timeout: 15_000 });
    await expect(startReset).toBeHidden({ timeout: 15_000 });
    await expect(changed).toContainText("1 changed");
    await expect(
      testPage.getByText("On because this move switches to another agent session."),
    ).toBeVisible();

    const moveRequest = waitForMoveRequest(testPage, fixture.taskId);
    await testPage.getByTestId("workflow-move-submit").click();
    expect((await moveRequest).postDataJSON().entry_options).toEqual({
      agent_profile_id: profile.id,
    });

    const sessionId = await waitForProfileSession(apiClient, fixture.taskId, profile.id);
    await expect
      .poll(
        async () => {
          const { messages } = await apiClient.listSessionMessages(sessionId);
          return messages.some(
            (message) =>
              message.author_type === "agent" && message.content.includes(TARGET_STEP_MESSAGE),
          );
        },
        { timeout: 30_000 },
      )
      .toBe(true);
  } finally {
    await apiClient.deleteAgentProfile(profile.id, true).catch(() => undefined);
  }
});
