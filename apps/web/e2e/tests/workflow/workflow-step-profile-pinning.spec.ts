import { expect, test } from "../../fixtures/test-base";
import { waitForWorkflowProfileSession } from "./workflow-agent-switch-helpers";
import { waitForWorkflowMoveLifecycle } from "../task/task-workflow-agent-overrides-helpers";
import {
  moveTaskWithStepAgent,
  refuseNextMove,
  seedStepProfilePinningFixture,
  sessionProfiles,
  waitForTaskStep,
} from "./workflow-step-profile-pinning-helpers";

test.describe("Workflow step profile pinning", () => {
  test("continues the original session through later steps after a settings edit", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const fixture = await seedStepProfilePinningFixture(
      testPage,
      apiClient,
      seedData,
      "Desktop Settings Edit",
    );
    const original = await sessionProfiles(apiClient, fixture.taskId);
    expect(original).toHaveLength(1);
    const popover = testPage.getByTestId("workflow-step-popover");

    await testPage.getByTestId("workflow-step-Implement").hover();
    await expect(popover.getByTestId("workflow-move-preview")).toContainText(fixture.profileAName);
    await popover.getByTestId("workflow-step-move-here").click();
    await waitForTaskStep(apiClient, fixture.taskId, fixture.implementStepId);
    await waitForWorkflowMoveLifecycle(apiClient, fixture.taskId);
    await testPage.keyboard.press("Escape");
    await expect(popover).toBeHidden();

    await testPage.getByTestId("workflow-step-Open PR").hover();
    const preview = popover.getByTestId("workflow-move-preview");
    await expect(preview).toContainText("Continues Implement's session");
    await expect(preview).toContainText(fixture.profileAName);
    await popover.getByTestId("workflow-step-move-here").click();
    await waitForTaskStep(apiClient, fixture.taskId, fixture.prStepId);
    await waitForWorkflowMoveLifecycle(apiClient, fixture.taskId);
    expect(await sessionProfiles(apiClient, fixture.taskId)).toEqual(original);
  });

  test("keeps the pinned Implement agent after a settings edit and lets the user choose another agent", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const fixture = await seedStepProfilePinningFixture(
      testPage,
      apiClient,
      seedData,
      "Desktop Pinning",
    );
    await testPage.getByTestId("workflow-step-Implement").hover();
    const popover = testPage.getByTestId("workflow-step-popover");
    await expect(popover).toBeVisible();
    const preview = popover.getByTestId("workflow-move-preview");
    await expect(preview).toContainText("Continues the current session");
    await expect(preview).toContainText(fixture.profileAName);

    await popover.getByTestId("workflow-step-move-options-trigger").click();
    const picker = popover.getByRole("combobox", { name: "Agent" });
    await expect(picker).toContainText(`Workflow default (${fixture.profileAName})`);
    await picker.click();
    await testPage.getByRole("option", { name: fixture.profileBName }).click();
    await expect(popover.getByText("Only for this task")).toBeVisible();

    const moveRequest = testPage.waitForRequest(
      (request) =>
        request.method() === "POST" &&
        new URL(request.url()).pathname === `/api/v1/tasks/${fixture.taskId}/move`,
    );
    await popover.getByTestId("workflow-step-move-here").click();
    expect((await moveRequest).postDataJSON().step_agent_profile_id).toBe(fixture.profileBId);
    await waitForTaskStep(apiClient, fixture.taskId, fixture.implementStepId);
    const chosenSessionId = await waitForWorkflowProfileSession(
      apiClient,
      fixture.taskId,
      fixture.profileBId,
    );
    await waitForWorkflowMoveLifecycle(apiClient, fixture.taskId);
    await testPage.keyboard.press("Escape");
    await expect(testPage.getByTestId("workflow-step-popover")).toBeHidden();

    await testPage.getByTestId("workflow-step-Open PR").hover();
    const prPopover = testPage.getByTestId("workflow-step-popover");
    await expect(prPopover).toBeVisible();
    const prPreview = prPopover.getByTestId("workflow-move-preview");
    await expect(prPreview).toContainText("Continues Implement's session");
    await expect(prPreview).toContainText(fixture.profileBName);
    await expect(prPopover.getByRole("combobox", { name: "Agent" })).toHaveCount(0);
    const beforePr = await sessionProfiles(apiClient, fixture.taskId);
    await prPopover.getByTestId("workflow-step-move-here").click();
    await waitForTaskStep(apiClient, fixture.taskId, fixture.prStepId);
    await waitForWorkflowMoveLifecycle(apiClient, fixture.taskId);
    expect(await sessionProfiles(apiClient, fixture.taskId)).toEqual(beforePr);
    const { sessions } = await apiClient.listTaskSessions(fixture.taskId);
    expect(sessions.find((session) => session.is_primary)?.id).toBe(chosenSessionId);
  });

  test("shows a saved task choice and resets it through Workflow default", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const fixture = await seedStepProfilePinningFixture(
      testPage,
      apiClient,
      seedData,
      "Desktop Saved Choice",
    );
    // Save a task-only Implement choice through the move API.
    await moveTaskWithStepAgent(
      apiClient,
      fixture.taskId,
      fixture.workflowId,
      fixture.implementStepId,
      fixture.profileBId,
    );
    await waitForTaskStep(apiClient, fixture.taskId, fixture.implementStepId);
    // Move back to Analysis so Implement is a future destination again.
    await moveTaskWithStepAgent(
      apiClient,
      fixture.taskId,
      fixture.workflowId,
      fixture.analysisStepId,
    );
    await waitForTaskStep(apiClient, fixture.taskId, fixture.analysisStepId);
    await testPage.reload();
    await fixture.session.waitForLoad();

    await testPage.getByTestId("workflow-step-Implement").hover();
    const popover = testPage.getByTestId("workflow-step-popover");
    await popover.getByTestId("workflow-step-move-options-trigger").click();
    const picker = popover.getByRole("combobox", { name: "Agent" });
    await expect(picker).toContainText(fixture.profileBName);
    await expect(popover.getByText("Only for this task")).toBeVisible();
    await picker.click();
    await testPage.getByRole("option", { name: /Workflow default/ }).click();
    const moveRequest = testPage.waitForRequest(
      (request) =>
        request.method() === "POST" &&
        new URL(request.url()).pathname === `/api/v1/tasks/${fixture.taskId}/move`,
    );
    await popover.getByTestId("workflow-step-move-here").click();
    expect((await moveRequest).postDataJSON().step_agent_profile_id).toBe("");
    await waitForTaskStep(apiClient, fixture.taskId, fixture.implementStepId);
    const cleared = await apiClient.getTask(fixture.taskId);
    expect(
      cleared.workflow_agent_overrides?.steps?.some(
        (binding: { step_id?: string }) => binding.step_id === fixture.implementStepId,
      ) ?? false,
    ).toBe(false);
  });

  test("keeps a saved choice that equals the baseline apart from Workflow default", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const fixture = await seedStepProfilePinningFixture(
      testPage,
      apiClient,
      seedData,
      "Desktop Baseline Choice",
    );
    const { taskId, workflowId } = fixture;
    await moveTaskWithStepAgent(
      apiClient,
      taskId,
      workflowId,
      fixture.implementStepId,
      fixture.profileAId,
    );
    await waitForWorkflowMoveLifecycle(apiClient, taskId);
    await moveTaskWithStepAgent(apiClient, taskId, workflowId, fixture.analysisStepId);
    await waitForWorkflowMoveLifecycle(apiClient, taskId);
    await testPage.reload();
    await fixture.session.waitForLoad();

    await testPage.getByTestId("workflow-step-Implement").hover();
    const popover = testPage.getByTestId("workflow-step-popover");
    await popover.getByTestId("workflow-step-move-options-trigger").click();
    const picker = popover.getByRole("combobox", { name: "Agent" });
    await expect(picker).toHaveText(fixture.profileAName);
    await expect(popover.getByText("Only for this task")).toBeVisible();
    await picker.click();
    await testPage.getByRole("option", { name: /Workflow default/ }).click();
    await expect(picker).toContainText(`Workflow default (${fixture.profileAName})`);
    await expect(popover.getByText("Only for this task")).toHaveCount(0);
  });

  test("explains a refused agent in the open form and lets the user retry", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const fixture = await seedStepProfilePinningFixture(
      testPage,
      apiClient,
      seedData,
      "Desktop Refused Choice",
    );
    await testPage.getByTestId("workflow-step-Implement").hover();
    const popover = testPage.getByTestId("workflow-step-popover");
    await popover.getByTestId("workflow-step-move-options-trigger").click();
    const picker = popover.getByRole("combobox", { name: "Agent" });
    await picker.click();
    await testPage.getByRole("option", { name: fixture.profileBName }).click();

    await refuseNextMove(testPage, fixture.taskId, "workflow_agent_unavailable");
    const moveHere = popover.getByTestId("workflow-step-move-here");
    await moveHere.click();
    await expect(popover.getByRole("alert")).toHaveText(
      `${fixture.profileBName} can't run on this task. Pick another agent.`,
    );
    await expect(picker).toContainText(fixture.profileBName);
    await popover.getByTestId("workflow-move-more-options").click();
    await expect(popover.getByTestId("workflow-move-reset-context")).toBeVisible();
    await expect(popover.getByRole("alert")).toBeVisible();

    await refuseNextMove(testPage, fixture.taskId, "workflow_step_routing_conflict");
    await moveHere.click();
    await expect(popover.getByTestId("workflow-move-error")).toBeVisible();
    await expect(picker).toContainText(fixture.profileBName);
    expect((await apiClient.getTask(fixture.taskId)).workflow_step_id).toBe(fixture.analysisStepId);

    await moveHere.click();
    await waitForTaskStep(apiClient, fixture.taskId, fixture.implementStepId);
    await waitForWorkflowProfileSession(apiClient, fixture.taskId, fixture.profileBId);
  });

  test("chooses the agent from a task's Move to menu", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const name = "Desktop Menu Choice";
    const fixture = await seedStepProfilePinningFixture(testPage, apiClient, seedData, name);
    await fixture.session.openSidebarTaskContextMenu(`${name} Task`);
    await testPage.getByTestId("task-context-move-to").hover();
    await testPage.getByTestId("task-context-move-step").hover();
    await testPage.getByTestId(`task-context-step-${fixture.implementStepId}`).hover();
    const picker = testPage.getByTestId("workflow-step-agent-picker");
    await picker.click();
    await testPage.getByRole("option", { name: fixture.profileBName }).click();
    await expect(picker).toContainText(fixture.profileBName);
    await testPage.getByTestId("workflow-move-submit").click();
    await waitForTaskStep(apiClient, fixture.taskId, fixture.implementStepId);
    await waitForWorkflowProfileSession(apiClient, fixture.taskId, fixture.profileBId);
  });
});
