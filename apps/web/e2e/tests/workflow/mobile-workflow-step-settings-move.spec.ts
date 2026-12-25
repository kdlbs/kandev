import type { Locator, Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { dwell } from "../../helpers/causal-waits";
import {
  longPress,
  seedMoveOverrideFixture,
  TARGET_STEP_MESSAGE,
  waitForMoveRequest,
} from "./workflow-step-move-overrides-helpers";
import {
  createMoveProfile,
  expandStepSettings,
  MOVE_PROFILE_NAME,
} from "./workflow-step-settings-move-helpers";

/**
 * @covers AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.1, AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.5,
 * AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.9
 */
test("advances from the mobile Drawer without starting the agent", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const fixture = await seedMoveOverrideFixture(
    testPage,
    apiClient,
    seedData,
    "Mobile Step Settings",
  );
  const nextStepButton = testPage.getByTestId("proceed-next-step");
  await expect(nextStepButton).toBeVisible({ timeout: 15_000 });
  await longPress(testPage, nextStepButton);
  await expect(testPage.getByTestId("workflow-move-options")).toBeVisible();

  await expandStepSettings(testPage);
  const startAgentOff = testPage.getByTestId("workflow-move-start-agent-off");
  await startAgentOff.scrollIntoViewIfNeeded();
  expect((await startAgentOff.boundingBox())?.height).toBeGreaterThanOrEqual(44);
  await startAgentOff.tap();
  await expect(startAgentOff).toHaveAttribute("data-state", "on");
  for (const control of [
    testPage.getByTestId("workflow-move-start-agent-reset"),
    testPage.getByRole("button", { name: "Reset all" }),
  ]) {
    await expect(control).toBeVisible();
    expect((await control.boundingBox())?.height).toBeGreaterThanOrEqual(44);
  }
  await assertNoDocumentHorizontalOverflow(testPage);

  const moveRequest = waitForMoveRequest(testPage, fixture.taskId);
  await testPage.getByTestId("workflow-move-submit").tap();
  expect((await moveRequest).postDataJSON()).toMatchObject({
    workflow_step_id: fixture.targetStepId,
    entry_options: { auto_start: false },
  });
  await expect
    .poll(async () => (await apiClient.getTask(fixture.taskId)).workflow_step_id, {
      timeout: 15_000,
    })
    .toBe(fixture.targetStepId);

  await dwell(
    testPage,
    3_000,
    "negative-assertion",
    "the target step would auto-start within this window; Start agent Off must keep it idle",
  );
  const { messages } = await apiClient.listSessionMessages(fixture.primarySessionId);
  expect(messages.filter((message) => message.content.includes(TARGET_STEP_MESSAGE))).toHaveLength(
    0,
  );
});

/** @covers AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.2 */
test("shows plan mode a mobile move turned on for a step without its own plan mode", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const fixture = await seedMoveOverrideFixture(testPage, apiClient, seedData, "Mobile Plan Mode");
  // The phone composer keeps the plan-mode toggle in its More actions sheet.
  const moreActions = testPage.getByRole("dialog", { name: "More actions" });
  const planToggle = moreActions.getByTestId("plan-mode-toggle-button");
  await testPage.getByTestId("phone-composer-more").tap();
  await expect(planToggle).toHaveAttribute("data-plan-enabled", "false", { timeout: 15_000 });
  await testPage.keyboard.press("Escape");
  await expect(moreActions).toBeHidden();

  await longPress(testPage, testPage.getByTestId("proceed-next-step"));
  await expect(testPage.getByTestId("workflow-move-options")).toBeVisible();
  await expandStepSettings(testPage);
  const planOn = testPage.getByTestId("workflow-move-plan-mode-on");
  await planOn.scrollIntoViewIfNeeded();
  await planOn.tap();
  const moveRequest = waitForMoveRequest(testPage, fixture.taskId);
  await testPage.getByTestId("workflow-move-submit").tap();
  expect((await moveRequest).postDataJSON().entry_options).toEqual({ plan_mode: true });

  await expect(testPage.getByTestId("workflow-move-options")).toBeHidden();
  await testPage.getByTestId("phone-composer-more").tap();
  await expect(planToggle).toHaveAttribute("data-plan-enabled", "true", { timeout: 30_000 });
});

/** Opens a select and checks that every option is touch-sized. */
async function expectTouchSizedOptions(page: Page, trigger: Locator) {
  await trigger.scrollIntoViewIfNeeded();
  await trigger.tap();
  const options = page.getByRole("option");
  await expect(options.first()).toBeVisible();
  const count = await options.count();
  expect(count).toBeGreaterThan(1);
  // The menu zooms in from 95%, so measure once the rows settle.
  for (let index = 0; index < count; index++) {
    await expect
      .poll(async () => (await options.nth(index).boundingBox())?.height ?? 0)
      .toBeGreaterThanOrEqual(44);
  }
}

/** @covers AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.5 */
test("offers touch-sized profile and mode rows in a mobile move", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const moveProfile = await createMoveProfile(apiClient, seedData);
  await seedMoveOverrideFixture(testPage, apiClient, seedData, "Mobile Profile Rows");
  await longPress(testPage, testPage.getByTestId("proceed-next-step"));
  await expect(testPage.getByTestId("workflow-move-options")).toBeVisible();
  await expandStepSettings(testPage);

  const mode = testPage.getByTestId("workflow-move-session-mode");
  await expectTouchSizedOptions(testPage, mode);
  await testPage.keyboard.press("Escape");
  await expect(testPage.getByRole("option").first()).toBeHidden();

  const profile = testPage.getByTestId("workflow-move-agent-profile");
  await expectTouchSizedOptions(testPage, profile);
  await testPage.getByRole("option", { name: MOVE_PROFILE_NAME, exact: true }).tap();
  await expect(profile).toContainText(MOVE_PROFILE_NAME);
  await expect(testPage.getByTestId("workflow-move-step-settings-toggle")).toContainText(
    "1 changed",
  );
  await apiClient.deleteAgentProfile(moveProfile.id, true).catch(() => undefined);
});

/** @covers AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.1, AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.5 */
test("turns Start agent off from the mobile task-switcher Move menu", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const name = "Mobile Switcher Step Settings";
  const fixture = await seedMoveOverrideFixture(testPage, apiClient, seedData, name);
  await testPage.getByTestId("mobile-task-picker-trigger").tap();
  const taskSheet = testPage.getByRole("dialog", { name: "Tasks" });
  const taskRow = taskSheet.getByTestId("sidebar-task-item").filter({ hasText: `${name} Task` });
  await taskRow.getByRole("button", { name: "Task actions" }).tap();
  await testPage.getByTestId("task-context-move-to").tap();
  await testPage.getByTestId("task-context-move-step").tap();
  const targetStep = testPage.getByTestId(`task-context-step-${fixture.targetStepId}`);
  await targetStep.locator("..").getByRole("button", { name: "Move with options" }).tap();
  await testPage.getByTestId(`task-context-step-options-${fixture.targetStepId}`).tap();

  await expect(testPage.getByTestId("workflow-move-options")).toBeVisible();
  await expandStepSettings(testPage);
  const startAgentOff = testPage.getByTestId("workflow-move-start-agent-off");
  await startAgentOff.scrollIntoViewIfNeeded();
  expect((await startAgentOff.boundingBox())?.height).toBeGreaterThanOrEqual(44);
  await startAgentOff.tap();
  await assertNoDocumentHorizontalOverflow(testPage);

  const moveRequest = waitForMoveRequest(testPage, fixture.taskId);
  await testPage.getByTestId("workflow-move-submit").tap();
  expect((await moveRequest).postDataJSON()).toMatchObject({
    workflow_step_id: fixture.targetStepId,
    entry_options: { auto_start: false },
  });
});
