import { expect, test } from "../../fixtures/test-base";
import type { Locator, Page } from "@playwright/test";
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

type SimulatedViewportWindow = Window & {
  __originalVisualViewportProperties?: {
    height?: PropertyDescriptor;
    offsetTop?: PropertyDescriptor;
  };
};

async function setSimulatedVisualViewport(page: Page, top: number, height: number) {
  await page.evaluate(
    ({ viewportTop, viewportHeight }) => {
      const viewport = window.visualViewport;
      if (!viewport) throw new Error("visualViewport is unavailable");
      const testWindow = window as SimulatedViewportWindow;
      testWindow.__originalVisualViewportProperties ??= {
        height: Object.getOwnPropertyDescriptor(viewport, "height"),
        offsetTop: Object.getOwnPropertyDescriptor(viewport, "offsetTop"),
      };
      Object.defineProperties(viewport, {
        height: { configurable: true, value: viewportHeight },
        offsetTop: { configurable: true, value: viewportTop },
      });
      viewport.dispatchEvent(new Event("resize"));
      viewport.dispatchEvent(new Event("scroll"));
      window.dispatchEvent(new Event("resize"));
    },
    { viewportTop: top, viewportHeight: height },
  );
}

async function restoreSimulatedVisualViewport(page: Page) {
  await page.evaluate(() => {
    const viewport = window.visualViewport;
    if (!viewport) return;
    const testWindow = window as SimulatedViewportWindow;
    const original = testWindow.__originalVisualViewportProperties;
    for (const property of ["height", "offsetTop"] as const) {
      const descriptor = original?.[property];
      if (descriptor) Object.defineProperty(viewport, property, descriptor);
      else Reflect.deleteProperty(viewport, property);
    }
    delete testWindow.__originalVisualViewportProperties;
    viewport.dispatchEvent(new Event("resize"));
    viewport.dispatchEvent(new Event("scroll"));
    window.dispatchEvent(new Event("resize"));
  });
}

async function waitForStableRecoveryLayout(dialog: Locator, actions: Locator[]) {
  const actionTestIds = await Promise.all(
    actions.map((action) => action.getAttribute("data-testid")),
  );
  await dialog.evaluate(
    (element, ids) =>
      new Promise<void>((resolve, reject) => {
        const form = element.querySelector("form");
        const targets = ids.map((id) => element.querySelector(`[data-testid="${id}"]`));
        if (!form || targets.some((target) => !target)) {
          reject(new Error("Recovery layout targets were not mounted"));
          return;
        }
        let previous: number[] | null = null;
        let stableFrames = 0;
        let frame = 0;
        const sample = () => {
          const rectangles = [element, form, ...targets].map((target) => {
            const bounds = target!.getBoundingClientRect();
            return [
              bounds.top,
              bounds.right,
              bounds.bottom,
              bounds.left,
              bounds.width,
              bounds.height,
            ];
          });
          const current = [
            window.visualViewport?.height ?? window.innerHeight,
            window.visualViewport?.offsetTop ?? 0,
            window.scrollY,
            form.scrollTop,
            ...rectangles.flat(),
          ];
          const stable = previous?.every(
            (value, index) => Math.abs(value - current[index]!) <= 0.25,
          );
          stableFrames = stable ? stableFrames + 1 : 0;
          if (stableFrames >= 2) {
            resolve();
            return;
          }
          if (frame++ >= 60) {
            reject(new Error(`Recovery layout did not settle: ${JSON.stringify(current)}`));
            return;
          }
          previous = current;
          requestAnimationFrame(sample);
        };
        sample();
      }),
    actionTestIds,
  );
}

async function assertRecoveryActionsReachable(page: Page, actions: Locator[]) {
  const form = page.getByTestId("create-task-dialog").locator("form");
  await expect(form).toHaveCSS("overflow-y", "auto");
  let requiredInternalScroll = false;
  for (const action of actions) {
    const readGeometry = () =>
      action.evaluate((element) => {
        const bounds = element.getBoundingClientRect();
        const viewport = window.visualViewport;
        const visibleTop = viewport?.offsetTop ?? 0;
        const visibleBottom = visibleTop + (viewport?.height ?? window.innerHeight);
        const hit = document.elementFromPoint(
          bounds.left + bounds.width / 2,
          bounds.top + bounds.height / 2,
        );
        return {
          top: bounds.top,
          bottom: bounds.bottom,
          visibleTop,
          visibleBottom,
          pageTop: window.scrollY,
          hitTarget: Boolean(hit && (hit === element || element.contains(hit))),
        };
      });
    let geometry = await readGeometry();
    if (geometry.top < geometry.visibleTop || geometry.bottom > geometry.visibleBottom) {
      requiredInternalScroll = true;
      await action.scrollIntoViewIfNeeded();
      geometry = await readGeometry();
    }
    expect(geometry.top).toBeGreaterThanOrEqual(geometry.visibleTop);
    expect(geometry.bottom).toBeLessThanOrEqual(geometry.visibleBottom);
    expect(geometry.hitTarget).toBe(true);
    expect(geometry.pageTop).toBe(0);
  }
  const scrollState = await form.evaluate((element) => ({
    scrollTop: element.scrollTop,
    scrollHeight: element.scrollHeight,
    clientHeight: element.clientHeight,
  }));
  expect(scrollState.scrollHeight).toBeGreaterThan(scrollState.clientHeight);
  if (requiredInternalScroll) expect(scrollState.scrollTop).toBeGreaterThan(0);
}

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

  await testPage.setViewportSize({ width: 360, height: 740 });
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

  await setSimulatedVisualViewport(testPage, 0, 260);
  try {
    await expect.poll(() => testPage.evaluate(() => window.visualViewport?.height)).toBe(260);
    await assertRecoveryActionsReachable(testPage, [
      dialog.getByTestId(RECOVERY_STATUS),
      check,
      retry,
      discard,
      close,
    ]);
  } finally {
    await restoreSimulatedVisualViewport(testPage);
  }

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
  await expectOneRecoveryTask(apiClient, seedData.workspaceId, title, captured[0]!.id);
  await prCapture.screenshot("task-create-recovery-retried-phone", {
    caption: "Retry resolves the lost response and keeps exactly one created task.",
  });

  await reopened.getByTestId(RECOVERY_OPEN).click();
  await expect(reopened).toBeHidden();
  await expectOpeningPrompt(apiClient, captured[0]!.id, prompt);
});

test("phone shows the disabled creation reason above the footer actions", async ({
  testPage,
  apiClient,
}) => {
  const { settings: baseline } = await apiClient.getUserSettings();
  try {
    await apiClient.saveUserSettings({ agent_generated_task_titles: false });
    const dialog = await openMobileCreateDialog(testPage);
    await dialog.getByTestId("task-description-input").fill("A prompt without a task title.");
    const reason = dialog.getByTestId("task-create-disabled-reason");
    await expect(reason).toBeVisible();
    await expect(reason).toContainText(/title/i);
    await expect(dialog.getByTestId("submit-start-agent")).toBeDisabled();
    const reasonBox = await reason.boundingBox();
    const footerActions = dialog.getByTestId("submit-cancel");
    const cancelBox = await footerActions.boundingBox();
    expect(reasonBox).not.toBeNull();
    expect(cancelBox).not.toBeNull();
    expect(reasonBox!.y + reasonBox!.height).toBeLessThanOrEqual(cancelBox!.y);
    await expect(reason).not.toHaveAttribute("role", "alert");
  } finally {
    await apiClient.saveUserSettings({
      agent_generated_task_titles: baseline.agent_generated_task_titles ?? true,
    });
  }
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

  await setSimulatedVisualViewport(testPage, 0, 260);
  try {
    await expect.poll(() => testPage.evaluate(() => window.visualViewport?.height)).toBe(260);
    const actions = [dialog.getByTestId(RECOVERY_STATUS), confirm, cancel];
    await waitForStableRecoveryLayout(dialog, actions);
    await assertRecoveryActionsReachable(testPage, actions);
  } finally {
    await restoreSimulatedVisualViewport(testPage);
  }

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
