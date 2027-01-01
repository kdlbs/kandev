import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { installWorkflowCompletionFixture } from "../../helpers/workflow-completion-fixture";
import {
  captureWorkflowEditorAndSettingsSurfaces,
  captureWorkflowRecoveryAndTaskSurfaces,
} from "../../helpers/workflow-completion-capture";
import { replayDelayedCompletionAutosave } from "../../helpers/workflow-completion-autosave";
import { expectManualMoveClearsCompletionStatus } from "../../helpers/workflow-completion-manual-move";
import { waitForSessionDone } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";

test.afterEach(async ({ testPage }) => {
  await testPage.unrouteAll({ behavior: "wait" });
});

test("keeps completion recovery readable and touch-sized on phone", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Completion recovery on phone", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await apiClient.seedTaskSession(task.id, { state: "WAITING_FOR_INPUT" });
  const recovery = await installWorkflowCompletionFixture(testPage, task.id);
  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();

  const status = testPage.getByTestId("task-workflow-completion-status");
  await expect(status).toBeVisible();
  await expect(status).toContainText("Kandev couldn't verify all required checks.");
  await expect(status).toContainText("A ready PR with required checks passing.");
  await expect(status).toContainText("Check registration is unconfirmed.");
  await expect(status.getByRole("status")).toHaveCount(1);
  const statusBox = await status.boundingBox();
  const messageBox = await status.getByTestId("task-workflow-completion-live-status").boundingBox();
  expect(statusBox).not.toBeNull();
  expect(messageBox).not.toBeNull();
  expect(messageBox!.width).toBeGreaterThan(statusBox!.width * 0.85);
  const retry = status.getByRole("button", { name: "Check again" });
  await expect(retry).toBeVisible();
  const retryBox = await retry.boundingBox();
  expect(retryBox).not.toBeNull();
  expect(retryBox!.height).toBeGreaterThanOrEqual(44);
  await assertNoDocumentHorizontalOverflow(testPage, "workflow completion recovery");
  await testPage.emulateMedia({ colorScheme: "light" });
  await expect(testPage.locator("html")).not.toHaveClass(/dark/);
  await prCapture.screenshot("workflow-completion-recovery-phone", {
    caption: "Phone task shows completion evidence and reachable actions in the light theme.",
  });
  await testPage.emulateMedia({ colorScheme: "dark" });
  await expect(testPage.locator("html")).toHaveClass(/dark/);
  await prCapture.screenshot("workflow-completion-recovery-phone-dark", {
    caption: "Phone task shows completion evidence and reachable actions in the dark theme.",
  });

  await recovery.showApprovals(async (name) => {
    await prCapture.screenshot(`workflow-phone-${name}`, {
      caption: `phone workflow recovery for ${name}`,
    });
  });
  const chooser = status.getByRole("button", { name: "Choose linked PR" });
  await chooser.tap();
  const drawer = testPage.getByRole("dialog", { name: "Choose a linked pull request" });
  await expect(
    drawer.getByRole("button", { name: "PR #42: Implement workflow completion" }),
  ).toBeVisible();
  await drawer.getByRole("button", { name: "PR #42: Implement workflow completion" }).tap();
  await expect(status.getByTestId("task-workflow-completion-live-status")).toHaveText(
    "Checking workflow completion",
  );
  expect(recovery.calls[0]).toMatchObject({
    action: "selection",
    body: { version: "completion-v1", link_id: "linked-pr-42" },
  });

  await testPage.reload();
  await session.waitForLoad();
  const reloadedRetry = status.getByRole("button", { name: "Check again" });
  await expect(reloadedRetry).toBeVisible();
  await reloadedRetry.tap();
  await expect(status.getByTestId("task-workflow-completion-live-status")).toHaveText(
    "Checking workflow completion",
  );
  await prCapture.screenshot("workflow-phone-retry", {
    caption: "Checking the current PR after retry.",
  });
  expect(recovery.calls[1]).toMatchObject({ action: "retry", body: { version: "completion-v1" } });
  await assertNoDocumentHorizontalOverflow(testPage, "workflow completion recovery after retry");
});

test("replays a workflow settings edit through reload and execution on phone", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(150_000);
  await testPage.setViewportSize({ width: 390, height: 844 });
  const workflow = await apiClient.createWorkflow(
    seedData.workspaceId,
    `Phone Settings Replay ${Date.now()}`,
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
  const panel = await settings.selectStep(card, "Working", true);
  await expect(panel.getByTestId("workflow-step-prompt-section")).toBeVisible({ timeout: 10_000 });
  const condition = panel.getByTestId("workflow-step-completion-condition");
  await condition.evaluate((element) =>
    element.scrollIntoView({ block: "center", inline: "nearest" }),
  );
  await expect(condition).toBeEnabled();
  await expect(condition).toContainText("the agent signals completion");
  await replayDelayedCompletionAutosave({
    page: testPage,
    stepId: working.id,
    condition,
    readSignalRequired: async () =>
      (await apiClient.listWorkflowSteps(workflow.id)).steps.find((step) => step.id === working.id)
        ?.auto_advance_requires_signal,
    reloadCondition: async () => {
      await testPage.reload();
      await settings.goto(seedData.workspaceId);
      const reloadedCard = await settings.findWorkflowCard(workflow.name, { waitForName: true });
      const reloadedPanel = await settings.selectStep(reloadedCard, "Working", true);
      const reloadedCondition = reloadedPanel.getByTestId("workflow-step-completion-condition");
      await reloadedCondition.evaluate((element) =>
        element.scrollIntoView({ block: "center", inline: "nearest" }),
      );
      return reloadedCondition;
    },
    touch: true,
  });
  const steps = (await apiClient.listWorkflowSteps(workflow.id)).steps;
  expect(steps.find((step) => step.id === working.id)?.auto_advance_requires_signal).toBe(false);

  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    `Phone settings replay task ${Date.now()}`,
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
      message: "Saved phone workflow settings did not execute on the next task",
    })
    .toBe(review.id);
});

test("clears completion status after a manual move on phone", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  await testPage.setViewportSize({ width: 390, height: 844 });
  await expectManualMoveClearsCompletionStatus({ page: testPage, apiClient, seedData });
});

test.describe("Workflow completion journey captures on mobile", () => {
  test("captures editor and workflow settings surfaces on phone", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(180_000);
    await testPage.setViewportSize({ width: 390, height: 844 });
    await captureWorkflowEditorAndSettingsSurfaces({
      page: testPage,
      apiClient,
      workspaceId: seedData.workspaceId,
      layout: "phone",
      shot: (name, caption) => prCapture.screenshot(name, { caption }),
    });
  });

  test("captures recovery and journey surfaces on phone", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 390, height: 844 });
    await captureWorkflowRecoveryAndTaskSurfaces({
      page: testPage,
      apiClient,
      workspaceId: seedData.workspaceId,
      layout: "phone",
      shot: (name, caption) => prCapture.screenshot(name, { caption }),
      installFixture: installWorkflowCompletionFixture,
    });
  });
});
