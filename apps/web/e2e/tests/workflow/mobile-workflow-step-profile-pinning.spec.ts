import type { Locator, Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import { waitForWorkflowMoveLifecycle } from "../task/task-workflow-agent-overrides-helpers";
import { waitForWorkflowProfileSession } from "./workflow-agent-switch-helpers";
import {
  moveTaskWithStepAgent,
  refuseNextMove,
  seedStepProfilePinningFixture,
  sessionProfiles,
  waitForTaskStep,
} from "./workflow-step-profile-pinning-helpers";

async function longPress(page: Page, testId: string) {
  const target = page.getByTestId(testId);
  await target.scrollIntoViewIfNeeded();
  const bounds = await target.boundingBox();
  if (!bounds) throw new Error("next-step button has no bounding box");
  const cdp = await page.context().newCDPSession(page);
  const x = bounds.x + bounds.width / 2;
  const y = bounds.y + bounds.height / 2;
  await cdp.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x, y }] });
  await dwell(page, 600, "library-timer", "workflow move long-press threshold settles");
  await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
}

async function tapOffCenter(page: Page, target: Locator, offsetY: number) {
  const bounds = await target.boundingBox();
  if (!bounds) throw new Error("touch target has no bounding box");
  await page.touchscreen.tap(bounds.x + bounds.width / 2, bounds.y + bounds.height / 2 + offsetY);
}

test("chooses the agent in the phone move drawer and keeps the selection inside the drawer", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const fixture = await seedStepProfilePinningFixture(
    testPage,
    apiClient,
    seedData,
    "Phone Pinning",
  );
  await longPress(testPage, "proceed-next-step");
  const form = testPage.getByTestId("workflow-move-options");
  await expect(form).toBeVisible();
  await expect(testPage.getByRole("heading", { name: "Move to Implement" })).toBeVisible();
  const preview = form.getByTestId("workflow-move-preview");
  await expect(preview).toContainText("Continues the current session");
  await expect(preview).not.toContainText(fixture.profileAName);
  const picker = form.getByRole("combobox", { name: "Agent" });
  await picker.tap();
  await testPage.getByRole("option", { name: fixture.profileBName }).tap();
  await expect(form).toBeVisible();
  await expect(form.getByText("Only for this task")).toBeVisible();
  await expect(form.getByRole("button", { name: "Cancel" })).toHaveCount(0);

  await expect(testPage.getByRole("option")).toHaveCount(0);
  await form.getByTestId("workflow-move-more-options").tap();
  for (const testId of ["workflow-move-reset-context", "workflow-move-skip-step-prompt"]) {
    const checkbox = form.getByTestId(testId);
    await checkbox.scrollIntoViewIfNeeded();
    const label = form.locator(`label[for="${await checkbox.getAttribute("id")}"]`);
    expect((await label.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await tapOffCenter(testPage, checkbox, 20);
    await expect(checkbox).toBeChecked();
    await tapOffCenter(testPage, label, 20);
    await expect(checkbox).not.toBeChecked();
  }

  await refuseNextMove(testPage, fixture.taskId, "workflow_agent_unavailable");
  await form.getByTestId("workflow-move-submit").tap();
  await expect(form.getByRole("alert")).toHaveText(
    `${fixture.profileBName} can't run on this task. Pick another agent.`,
  );
  await expect(picker).toContainText(fixture.profileBName);

  const moveRequest = testPage.waitForRequest(
    (request) =>
      request.method() === "POST" &&
      new URL(request.url()).pathname === `/api/v1/tasks/${fixture.taskId}/move`,
  );
  const submit = form.getByTestId("workflow-move-submit");
  const box = await submit.boundingBox();
  expect(box!.height).toBeGreaterThanOrEqual(44);
  await submit.tap();
  expect((await moveRequest).postDataJSON().step_agent_profile_id).toBe(fixture.profileBId);
  await waitForTaskStep(apiClient, fixture.taskId, fixture.implementStepId);
});

test("continues the original session through the phone drawer after a settings edit", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const fixture = await seedStepProfilePinningFixture(
    testPage,
    apiClient,
    seedData,
    "Phone Settings Edit",
  );
  const original = await sessionProfiles(apiClient, fixture.taskId);
  expect(original).toHaveLength(1);
  const form = testPage.getByTestId("workflow-move-options");
  await longPress(testPage, "proceed-next-step");
  await form.getByTestId("workflow-move-submit").tap();
  await waitForTaskStep(apiClient, fixture.taskId, fixture.implementStepId);
  await waitForWorkflowMoveLifecycle(apiClient, fixture.taskId);
  await expect(form).toBeHidden();
  await expect(testPage.getByTestId("proceed-next-step")).toBeEnabled({ timeout: 25_000 });

  await longPress(testPage, "proceed-next-step");
  const preview = form.getByTestId("workflow-move-preview");
  await expect(preview).toContainText("Continues Implement's session");
  await expect(preview).toContainText(fixture.profileAName);
  await expect(form.getByRole("combobox", { name: "Agent" })).toHaveCount(0);
  await form.getByTestId("workflow-move-submit").tap();
  await waitForTaskStep(apiClient, fixture.taskId, fixture.prStepId);
  await waitForWorkflowMoveLifecycle(apiClient, fixture.taskId);
  expect(await sessionProfiles(apiClient, fixture.taskId)).toEqual(original);
});

test("shows a saved choice in the phone drawer after a reload and resets it", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const fixture = await seedStepProfilePinningFixture(
    testPage,
    apiClient,
    seedData,
    "Phone Saved Choice",
  );
  const { taskId, workflowId } = fixture;
  await moveTaskWithStepAgent(
    apiClient,
    taskId,
    workflowId,
    fixture.implementStepId,
    fixture.profileBId,
  );
  await waitForWorkflowProfileSession(apiClient, taskId, fixture.profileBId);
  await waitForWorkflowMoveLifecycle(apiClient, taskId);
  await moveTaskWithStepAgent(apiClient, taskId, workflowId, fixture.analysisStepId);
  await waitForWorkflowMoveLifecycle(apiClient, taskId);
  await testPage.reload();
  await fixture.session.waitForLoad();
  await expect(testPage.getByTestId("proceed-next-step")).toBeEnabled({ timeout: 25_000 });

  await longPress(testPage, "proceed-next-step");
  const form = testPage.getByTestId("workflow-move-options");
  const picker = form.getByRole("combobox", { name: "Agent" });
  await expect(picker).toContainText(fixture.profileBName);
  await expect(form.getByText("Only for this task")).toBeVisible();
  await picker.tap();
  await testPage.getByRole("option", { name: /Workflow default/ }).tap();
  const moveRequest = testPage.waitForRequest(
    (request) =>
      request.method() === "POST" &&
      new URL(request.url()).pathname === `/api/v1/tasks/${taskId}/move`,
  );
  await form.getByTestId("workflow-move-submit").tap();
  expect((await moveRequest).postDataJSON().step_agent_profile_id).toBe("");
  await waitForTaskStep(apiClient, taskId, fixture.implementStepId);
});
