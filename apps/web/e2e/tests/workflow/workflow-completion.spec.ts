import { expect, test } from "../../fixtures/test-base";
import { installWorkflowCompletionFixture } from "../../helpers/workflow-completion-fixture";
import {
  captureWorkflowEditorAndSettingsSurfaces,
  captureWorkflowRecoveryAndTaskSurfaces,
} from "../../helpers/workflow-completion-capture";
import { waitForSessionDone } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";

test("shows completion evidence and recovers a linked PR on desktop", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Completion recovery on desktop", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await apiClient.seedTaskSession(task.id, { state: "WAITING_FOR_INPUT" });
  const recovery = await installWorkflowCompletionFixture(testPage, task.id);
  await testPage.setViewportSize({ width: 1250, height: 910 });
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();

  const status = testPage.getByTestId("task-workflow-completion-status");
  await expect(status).toBeVisible();
  await expect(status).toContainText("Cannot read checks. Ask a maintainer for access.");
  await expect(status).toContainText("A ready PR with required checks passing.");
  await expect(status).toContainText("PR #42 is a draft.");
  await expect(status.getByRole("status")).toHaveCount(1);
  await expect(status.getByRole("link", { name: "View PR" })).toHaveAttribute(
    "href",
    "https://github.com/kdlbs/kandev/pull/42",
  );
  await testPage.emulateMedia({ colorScheme: "light" });
  await expect(testPage.locator("html")).not.toHaveClass(/dark/);
  await prCapture.screenshot("workflow-completion-recovery-desktop", {
    caption: "Desktop task shows expected and observed PR state in the light theme.",
  });
  await testPage.emulateMedia({ colorScheme: "dark" });
  await expect(testPage.locator("html")).toHaveClass(/dark/);
  await prCapture.screenshot("workflow-completion-recovery-desktop-dark", {
    caption: "Desktop task shows expected and observed PR state in the dark theme.",
  });

  const chooser = status.getByRole("combobox", { name: "Choose linked PR" });
  await expect(chooser).toBeVisible();
  await chooser.click();
  await testPage.getByRole("option", { name: "PR #42: Implement workflow completion" }).click();
  await expect(status.getByTestId("task-workflow-completion-live-status")).toHaveText(
    "Checking workflow completion",
  );
  expect(recovery.calls[0]).toMatchObject({
    action: "selection",
    body: { version: "completion-v1", link_id: "linked-pr-42" },
  });

  await testPage.reload();
  await session.waitForLoad();
  await expect(status.getByRole("button", { name: "Check again" })).toBeVisible();
  await status.getByRole("button", { name: "Check again" }).click();
  await expect(status.getByTestId("task-workflow-completion-live-status")).toHaveText(
    "Checking workflow completion",
  );
  expect(recovery.calls[1]).toMatchObject({ action: "retry", body: { version: "completion-v1" } });
});

test.describe("Workflow completion journey captures", () => {
  test("captures editor and workflow settings surfaces on desktop", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(180_000);
    await testPage.setViewportSize({ width: 1250, height: 910 });
    await captureWorkflowEditorAndSettingsSurfaces({
      page: testPage,
      apiClient,
      workspaceId: seedData.workspaceId,
      layout: "desktop",
      shot: (name, caption) => prCapture.screenshot(name, { caption }),
    });
  });

  test("captures recovery and journey surfaces on desktop", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 1250, height: 910 });
    await captureWorkflowRecoveryAndTaskSurfaces({
      page: testPage,
      apiClient,
      workspaceId: seedData.workspaceId,
      layout: "desktop",
      shot: (name, caption) => prCapture.screenshot(name, { caption }),
      installFixture: installWorkflowCompletionFixture,
    });
  });

  test("replays a workflow settings edit through reload and execution", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(150_000);
    const workflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      `Settings Replay ${Date.now()}`,
    );
    const working = await apiClient.createWorkflowStep(workflow.id, "Working", 0, {
      is_start_step: true,
      auto_advance_requires_signal: true,
      events: {
        on_enter: [{ type: "auto_start_agent" }],
        on_turn_complete: [{ type: "move_to_next" }],
      },
    });
    const review = await apiClient.createWorkflowStep(workflow.id, "Review", 1);

    const settings = new WorkflowSettingsPage(testPage);
    await settings.goto(seedData.workspaceId);
    const card = await settings.findWorkflowCard(workflow.name, { waitForName: true });
    const panel = await settings.selectStep(card, "Working");
    await expect(panel.getByTestId("workflow-step-completion-condition")).toContainText(
      "the agent signals completion",
    );
    const condition = panel.getByTestId("workflow-step-completion-condition");
    await condition.click();
    await testPage.getByRole("menuitemradio", { name: "the turn ends", exact: true }).click();
    await expect(condition).toContainText("the turn ends");
    await expect
      .poll(
        async () =>
          (await apiClient.listWorkflowSteps(workflow.id)).steps.find(
            (step) => step.id === working.id,
          )?.auto_advance_requires_signal,
        { timeout: 5_000, message: "valid workflow edit did not autosave" },
      )
      .toBe(false);

    // Reverting to the previous saved value must still persist the new edit.
    await condition.click();
    await testPage
      .getByRole("menuitemradio", { name: "the agent signals completion", exact: true })
      .click();
    await expect(condition).toContainText("the agent signals completion");
    await expect
      .poll(
        async () =>
          (await apiClient.listWorkflowSteps(workflow.id)).steps.find(
            (step) => step.id === working.id,
          )?.auto_advance_requires_signal,
        { timeout: 5_000, message: "reverted workflow edit did not autosave" },
      )
      .toBe(true);
    await condition.click();
    await testPage.getByRole("menuitemradio", { name: "the turn ends", exact: true }).click();
    await expect(condition).toContainText("the turn ends");
    await expect
      .poll(
        async () =>
          (await apiClient.listWorkflowSteps(workflow.id)).steps.find(
            (step) => step.id === working.id,
          )?.auto_advance_requires_signal,
        { timeout: 5_000, message: "final workflow edit did not autosave" },
      )
      .toBe(false);

    await testPage.reload();
    await settings.goto(seedData.workspaceId);
    const reloadedCard = await settings.findWorkflowCard(workflow.name, { waitForName: true });
    const reloadedPanel = await settings.selectStep(reloadedCard, "Working");
    await expect(reloadedPanel.getByTestId("workflow-step-completion-condition")).toContainText(
      "the turn ends",
    );
    const steps = (await apiClient.listWorkflowSteps(workflow.id)).steps;
    expect(steps.find((step) => step.id === working.id)?.auto_advance_requires_signal).toBe(false);

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      `Settings replay task ${Date.now()}`,
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: workflow.id,
        workflow_step_id: working.id,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");
    await waitForSessionDone(apiClient, task.id, task.session_id, "Waiting for start turn");
    await expect
      .poll(async () => (await apiClient.getTask(task.id)).workflow_step_id, {
        timeout: 60_000,
        message: "Saved workflow settings did not execute on the next task",
      })
      .toBe(review.id);
  });
});
