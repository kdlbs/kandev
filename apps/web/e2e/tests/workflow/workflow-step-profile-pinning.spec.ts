import { expect, test } from "../../fixtures/test-base";
import { waitForWorkflowProfileSession } from "./workflow-agent-switch-helpers";
import { waitForWorkflowMoveLifecycle } from "../task/task-workflow-agent-overrides-helpers";
import {
  moveTaskWithStepAgent,
  seedStepProfilePinningFixture,
  waitForTaskStep,
} from "./workflow-step-profile-pinning-helpers";

test.describe("Workflow step profile pinning", () => {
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
    await prPopover.getByTestId("workflow-step-move-here").click();
    await waitForTaskStep(apiClient, fixture.taskId, fixture.prStepId);
    const { sessions } = await apiClient.listTaskSessions(fixture.taskId);
    expect(
      sessions.some(
        (session) =>
          session.id === chosenSessionId && session.agent_profile_id === fixture.profileBId,
      ),
    ).toBe(true);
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
});
