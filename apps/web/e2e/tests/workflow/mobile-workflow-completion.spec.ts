import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { installWorkflowCompletionFixture } from "../../helpers/workflow-completion-fixture";
import {
  captureWorkflowEditorAndSettingsSurfaces,
  captureWorkflowRecoveryAndTaskSurfaces,
} from "../../helpers/workflow-completion-capture";
import { SessionPage } from "../../pages/session-page";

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
  await expect(status).toContainText("Cannot read checks. Ask a maintainer for access.");
  await expect(status).toContainText("A ready PR with required checks passing.");
  await expect(status).toContainText("PR #42 is a draft.");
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
  expect(recovery.calls[1]).toMatchObject({ action: "retry", body: { version: "completion-v1" } });
  await assertNoDocumentHorizontalOverflow(testPage, "workflow completion recovery after retry");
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
