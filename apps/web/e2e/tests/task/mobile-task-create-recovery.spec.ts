import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { useRegularMode } from "../../helpers/regular-mode";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import {
  RECOVERY_CHECK,
  RECOVERY_CLOSE,
  RECOVERY_DISCARD,
  RECOVERY_DISCARD_CANCEL,
  RECOVERY_DISCARD_CONFIRM,
  RECOVERY_OPEN,
  RECOVERY_RETRY,
  RECOVERY_STATUS,
  expectCreateReady,
  expectOneRecoveryTask,
  expectOpeningPrompt,
  fillRecoveryDraft,
  installLookupMisses,
  installLostResponseRoute,
  openMobileCreateDialog,
  seedRecoveryWorkflow,
  selectRecoveryWorkflow,
  type CapturedCreate,
} from "./task-create-recovery-helpers";

useRegularMode();

test("phone keeps one native task through a lost response with reachable recovery actions", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}, testInfo) => {
  test.setTimeout(120_000);
  const title = `Recovery phone ${testInfo.workerIndex}-${testInfo.repeatEachIndex}-${Date.now()}`;
  const prompt = "Recover this phone draft without a second task.";
  const { workflowId } = await seedRecoveryWorkflow(apiClient, seedData, `Recovery phone ${title}`);
  const captured: CapturedCreate[] = [];
  await installLostResponseRoute(testPage, captured);
  await installLookupMisses(testPage);

  const dialog = await openMobileCreateDialog(testPage);
  await selectRecoveryWorkflow(dialog, workflowId);
  await fillRecoveryDraft(dialog, title, prompt);
  await expectCreateReady(dialog, testPage);
  await dialog.getByTestId("submit-start-agent").click();
  await expect(dialog.getByTestId(RECOVERY_STATUS)).toBeVisible();

  const check = dialog.getByTestId(RECOVERY_CHECK);
  const retry = dialog.getByTestId(RECOVERY_RETRY);
  const discard = dialog.getByTestId(RECOVERY_DISCARD);
  const close = dialog.getByTestId(RECOVERY_CLOSE);
  await expect(check).toBeVisible();
  await expect(retry).toBeVisible();
  await expect(discard).toBeVisible();
  await expect(close).toBeVisible();

  for (const action of [check, retry, discard, close]) {
    const box = await action.boundingBox();
    expect(box, "every recovery action needs a measured phone target").not.toBeNull();
    expect(box!.height).toBeGreaterThanOrEqual(44);
    expect(box!.width).toBeLessThanOrEqual((await testPage.viewportSize())!.width);
  }

  const statusBox = await dialog.getByTestId(RECOVERY_STATUS).boundingBox();
  const checkBox = await check.boundingBox();
  const retryBox = await retry.boundingBox();
  const discardBox = await discard.boundingBox();
  const closeBox = await close.boundingBox();
  expect(statusBox!.y + statusBox!.height).toBeLessThanOrEqual(checkBox!.y);
  expect(checkBox!.y).toBeLessThan(retryBox!.y);
  expect(retryBox!.y).toBeLessThan(discardBox!.y);
  expect(discardBox!.y).toBeLessThan(closeBox!.y);

  const overflow = await testPage.evaluate(
    () => document.documentElement.scrollWidth - window.innerWidth,
  );
  expect(overflow).toBeLessThanOrEqual(1);

  await prCapture.screenshot("task-create-recovery-phone", {
    caption: "Phone recovery actions stay above the safe area with 44px targets.",
  });

  let postCount = 1;
  testPage.on("request", (request) => {
    if (request.method() === "POST" && new URL(request.url()).pathname === "/api/v1/tasks") {
      postCount += 1;
    }
  });
  await testPage.reload();
  const mobile = new MobileKanbanPage(testPage);
  await mobile.goto();
  await mobile.mobileFab.tap();
  const reopened = testPage.getByTestId("create-task-dialog");
  await expect(reopened.getByTestId(RECOVERY_STATUS)).toBeVisible();
  expect(postCount, "phone restoration must not create another task").toBe(1);

  const retryResponse = waitForHttp(testPage, "POST", /^\/api\/v1\/tasks$/);
  await reopened.getByTestId(RECOVERY_RETRY).click();
  await retryResponse;
  await expect(reopened.getByTestId(RECOVERY_STATUS)).toContainText("This task was created.");
  await expect(reopened.getByTestId(RECOVERY_OPEN)).toBeVisible();
  expect(postCount).toBe(2);

  await reopened.getByTestId(RECOVERY_OPEN).click();
  await expect(reopened).toBeHidden();
  await expectOneRecoveryTask(apiClient, seedData.workspaceId, title, captured[0]!.id);
  await expectOpeningPrompt(apiClient, captured[0]!.id, prompt);
});

test("phone discards an unresolved submission and keeps the edited draft", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  test.setTimeout(120_000);
  const title = `Recovery discard phone ${testInfo.workerIndex}-${testInfo.repeatEachIndex}-${Date.now()}`;
  const prompt = "The first phone brief must not be sent again.";
  const editedPrompt = "The edited phone brief must create the new task.";
  const { workflowId } = await seedRecoveryWorkflow(
    apiClient,
    seedData,
    `Recovery discard phone ${title}`,
  );
  const captured: CapturedCreate[] = [];
  await installLostResponseRoute(testPage, captured);

  const dialog = await openMobileCreateDialog(testPage);
  await selectRecoveryWorkflow(dialog, workflowId);
  await fillRecoveryDraft(dialog, title, prompt);
  await expectCreateReady(dialog, testPage);
  await dialog.getByTestId("submit-start-agent").click();
  await expect(dialog.getByTestId(RECOVERY_STATUS)).toBeVisible();
  expect(captured).toHaveLength(1);

  let postCount = 0;
  testPage.on("request", (request) => {
    if (request.method() === "POST" && new URL(request.url()).pathname === "/api/v1/tasks") {
      postCount += 1;
    }
  });
  const tasksBeforeDiscard = (await apiClient.listTasks(seedData.workspaceId)).tasks.filter(
    (task) => task.title === title,
  ).length;

  const discard = dialog.getByTestId(RECOVERY_DISCARD);
  await expect(discard).toBeVisible();
  const discardBox = await discard.boundingBox();
  expect(discardBox, "discard needs a measured phone target").not.toBeNull();
  expect(discardBox!.height).toBeGreaterThanOrEqual(44);
  await discard.click();

  const cancel = dialog.getByTestId(RECOVERY_DISCARD_CANCEL);
  const confirm = dialog.getByTestId(RECOVERY_DISCARD_CONFIRM);
  await expect(dialog.getByTestId(RECOVERY_STATUS)).toContainText(
    "Discard the earlier submission?",
  );
  await expect(confirm).toBeVisible();
  await expect(cancel).toBeVisible();
  for (const action of [confirm, cancel]) {
    const box = await action.boundingBox();
    expect(box, "confirmation actions need measured phone targets").not.toBeNull();
    expect(box!.height).toBeGreaterThanOrEqual(44);
    expect(box!.width).toBeLessThanOrEqual((await testPage.viewportSize())!.width);
  }
  const overflow = await testPage.evaluate(
    () => document.documentElement.scrollWidth - window.innerWidth,
  );
  expect(overflow).toBeLessThanOrEqual(1);

  await cancel.click();
  await expect(dialog.getByTestId(RECOVERY_STATUS)).toContainText("Task creation is unconfirmed.");
  await expect(discard).toBeVisible();

  await discard.click();
  await confirm.click();
  await expect(dialog.getByTestId(RECOVERY_STATUS)).toHaveCount(0);
  await expect(dialog.getByTestId("submit-start-agent")).toBeVisible();
  expect(postCount, "discard must not submit a create request").toBe(0);
  const tasksAfterDiscard = (await apiClient.listTasks(seedData.workspaceId)).tasks.filter(
    (task) => task.title === title,
  ).length;
  expect(tasksAfterDiscard, "discard must not add a task").toBe(tasksBeforeDiscard);

  await dialog.getByTestId("task-description-input").fill(editedPrompt);
  const nextResponse = waitForHttp(testPage, "POST", /^\/api\/v1\/tasks$/);
  await dialog.getByTestId("submit-start-agent").click();
  await nextResponse;
  await expect(dialog).toBeHidden();

  expect(postCount).toBe(1);
  expect(captured).toHaveLength(2);
  expect(captured[1]!.description).toBe(editedPrompt);
  expect(captured[1]!.external_id).not.toBe(captured[0]!.external_id);
  await expectOpeningPrompt(apiClient, captured[0]!.id, prompt);
  await expectOpeningPrompt(apiClient, captured[1]!.id, editedPrompt);
});
