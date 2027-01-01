import { expect, test } from "../../fixtures/test-base";
import type { Locator, Page, Request } from "@playwright/test";
import { useRegularMode } from "../../helpers/regular-mode";
import { dwell, waitForHttp } from "../../helpers/causal-waits";
import { openPhoneList } from "./mobile-list-helpers";
import {
  COMPOSITION_CASES,
  settleTaskCreateDialog,
  verifyTaskCreateComposition,
} from "./task-create-composition-helpers";

useRegularMode();

function createTaskRequestObserver(requests: Request[]) {
  return (request: Request) => {
    if (request.method() === "POST" && new URL(request.url()).pathname === "/api/v1/tasks") {
      requests.push(request);
    }
  };
}

async function openMobileTaskOptions(dialog: Locator) {
  await dialog.getByRole("button", { name: "Options", exact: true }).tap();
  const options = dialog.page().getByTestId("task-create-mobile-options");
  await expect(options).toBeVisible();
  await expect(options.getByTestId("task-create-priority-select")).toBeVisible();
  return options;
}

async function closeMobileTaskOptions(options: Locator) {
  await options.getByRole("button", { name: "Done", exact: true }).tap();
  await expect(options).toHaveCount(0);
}

type TaskCreateGeometry = {
  viewport: { width: number; height: number };
  visualViewport: { top: number; bottom: number; height: number };
  dialog: { x: number; y: number; right: number; bottom: number; width: number; height: number };
  dialogStyle: { top: string; height: string; translate: string; transform: string };
  body: { y: number; bottom: number; height: number; scrollHeight: number; scrollTop: number };
  bodyStyles: { overflowY: string; minHeight: string };
  editor: { x: number; y: number; right: number; bottom: number; width: number; height: number };
  footer: { x: number; y: number; right: number; bottom: number; height: number };
  cancel: { x: number; y: number; right: number; bottom: number; width: number; height: number };
  create: {
    x: number;
    y: number;
    right: number;
    bottom: number;
    width: number;
    height: number;
  } | null;
  createHitTarget: string | null;
  pageWidth: number;
};

function readTaskCreateGeometryInPage(root: HTMLElement): TaskCreateGeometry | null {
  const rect = (element: HTMLElement | null) => {
    if (!element) return null;
    const { x, y, width, height, bottom, right } = element.getBoundingClientRect();
    return { x, y, width, height, bottom, right };
  };
  const readHitTarget = (createBox: ReturnType<typeof rect>) => {
    if (!createBox) return null;
    const target = document.elementFromPoint(
      createBox.right - 8,
      createBox.y + createBox.height / 2,
    );
    return target?.getAttribute("data-testid") ?? target?.tagName ?? null;
  };
  const body = root.querySelector<HTMLElement>('[data-testid="task-create-form-body"]');
  const editor = root.querySelector<HTMLElement>('[data-testid="task-description-input"]');
  const footer = root.querySelector<HTMLElement>('[data-testid="task-create-dialog-footer"]');
  const cancel = root.querySelector<HTMLElement>('[data-testid="submit-cancel"]');
  const create = root.querySelector<HTMLElement>('form button[type="submit"]');
  const dialogBox = rect(root);
  const bodyBox = rect(body);
  const editorBox = rect(editor);
  const footerBox = rect(footer);
  const cancelBox = rect(cancel);
  const createBox = rect(create);
  if (!body || !dialogBox || !bodyBox || !editorBox || !footerBox || !cancelBox) return null;
  const viewport = window.visualViewport;
  const visualTop = viewport ? viewport.offsetTop : 0;
  const visualHeight = viewport ? viewport.height : window.innerHeight;
  return {
    viewport: { width: window.innerWidth, height: window.innerHeight },
    visualViewport: {
      top: visualTop,
      height: visualHeight,
      bottom: visualTop + visualHeight,
    },
    dialog: dialogBox,
    dialogStyle: {
      top: root.style.top,
      height: root.style.height,
      translate: getComputedStyle(root).translate,
      transform: getComputedStyle(root).transform,
    },
    body: { ...bodyBox, scrollHeight: body.scrollHeight, scrollTop: body.scrollTop },
    bodyStyles: {
      overflowY: getComputedStyle(body).overflowY,
      minHeight: getComputedStyle(body).minHeight,
    },
    editor: editorBox,
    footer: footerBox,
    cancel: cancelBox,
    create: createBox,
    createHitTarget: readHitTarget(createBox),
    pageWidth: document.documentElement.scrollWidth,
  };
}

async function readTaskCreateGeometry(dialog: Locator): Promise<TaskCreateGeometry | null> {
  return dialog.evaluate(readTaskCreateGeometryInPage);
}

async function assertFocusedPromptVisibleInBody(dialog: Locator, state: string) {
  const geometry = await dialog.evaluate((root) => {
    const body = root.querySelector<HTMLElement>('[data-testid="task-create-form-body"]');
    const editor = root.querySelector<HTMLElement>('[data-testid="task-description-input"]');
    const selection = window.getSelection();
    if (!body || !editor || !selection?.rangeCount) return null;
    const range = selection.getRangeAt(0).cloneRange();
    let caretRect = range.getBoundingClientRect();
    if (caretRect.height === 0 && selection.anchorNode?.nodeType === Node.TEXT_NODE) {
      const textLength = selection.anchorNode.textContent?.length ?? 0;
      if (textLength > 0) {
        const offset = Math.min(selection.anchorOffset, textLength);
        const start = Math.max(0, offset - 1);
        range.setStart(selection.anchorNode, start);
        range.setEnd(selection.anchorNode, Math.min(textLength, start + 1));
        caretRect = range.getBoundingClientRect();
      }
    }
    const rect = (element: HTMLElement) => {
      const { top, bottom, height } = element.getBoundingClientRect();
      return { top, bottom, height };
    };
    return {
      focused: document.activeElement === editor,
      selectionInsideEditor: Boolean(
        selection.anchorNode &&
        editor.contains(
          selection.anchorNode instanceof Element
            ? selection.anchorNode
            : selection.anchorNode.parentElement,
        ),
      ),
      body: rect(body),
      editor: rect(editor),
      caret: { top: caretRect.top, bottom: caretRect.bottom, height: caretRect.height },
    };
  });
  await test.info().attach(`task-create-${state}-caret-geometry`, {
    body: JSON.stringify(geometry, null, 2),
    contentType: "application/json",
  });
  expect(geometry).not.toBeNull();
  if (!geometry) return;
  expect(geometry.focused).toBe(true);
  expect(geometry.selectionInsideEditor).toBe(true);
  expect(geometry.caret.height).toBeGreaterThan(0);
  expect(geometry.caret.top).toBeGreaterThanOrEqual(geometry.body.top);
  expect(geometry.caret.bottom, JSON.stringify(geometry)).toBeLessThanOrEqual(geometry.body.bottom);
}

async function assertTaskCreateLayout(dialog: Locator, state: string) {
  const geometry = await readTaskCreateGeometry(dialog);
  await test.info().attach(`task-create-${state}-geometry`, {
    body: JSON.stringify(geometry, null, 2),
    contentType: "application/json",
  });
  expect(geometry).not.toBeNull();
  if (!geometry) return;
  expect(geometry.dialog.x).toBeGreaterThanOrEqual(0);
  expect(geometry.dialog.right).toBeLessThanOrEqual(geometry.viewport.width);
  expect(geometry.dialog.y).toBeGreaterThanOrEqual(geometry.visualViewport.top);
  expect(
    geometry.dialog.bottom,
    JSON.stringify({
      dialog: geometry.dialog,
      style: geometry.dialogStyle,
      visualViewport: geometry.visualViewport,
    }),
  ).toBeLessThanOrEqual(geometry.visualViewport.bottom);
  expect(geometry.pageWidth).toBeLessThanOrEqual(geometry.viewport.width + 1);
  expect(geometry.bodyStyles.overflowY).toBe("auto");
  expect(geometry.bodyStyles.minHeight).toBe("0px");
  expect(geometry.footer.bottom).toBeLessThanOrEqual(geometry.visualViewport.bottom);
  expect(geometry.cancel.width).toBeGreaterThanOrEqual(44);
  expect(geometry.cancel.height).toBeGreaterThanOrEqual(44);
  expect(geometry.create).not.toBeNull();
  if (!geometry.create) return;
  expect(geometry.create.width).toBeGreaterThanOrEqual(44);
  expect(geometry.create.height).toBeGreaterThanOrEqual(44);
}

async function setSimulatedVisualViewport(page: Page, visibleHeight: number) {
  await page.evaluate((height) => {
    type TestWindow = Window & {
      __originalVisualViewportDescriptor?: PropertyDescriptor;
      __simulatedVisualViewport?: VisualViewport;
    };
    const testWindow = window as TestWindow;
    testWindow.__originalVisualViewportDescriptor = Object.getOwnPropertyDescriptor(
      window,
      "visualViewport",
    );
    const viewport = new EventTarget() as VisualViewport;
    Object.defineProperties(viewport, {
      height: { configurable: true, value: height },
      offsetTop: { configurable: true, value: 0 },
      scale: { configurable: true, value: 1 },
    });
    Object.defineProperty(window, "visualViewport", {
      configurable: true,
      value: viewport,
    });
    testWindow.__simulatedVisualViewport = viewport;
    viewport.dispatchEvent(new Event("resize"));
    window.dispatchEvent(new Event("resize"));
  }, visibleHeight);
}

async function updateSimulatedVisualViewport(page: Page, top: number, height: number) {
  await page.evaluate(
    ({ viewportTop, viewportHeight }) => {
      type TestWindow = Window & { __simulatedVisualViewport?: VisualViewport };
      const viewport = (window as TestWindow).__simulatedVisualViewport;
      if (!viewport) throw new Error("simulated visualViewport is unavailable");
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

async function restoreVisualViewport(page: Page) {
  await page.evaluate(() => {
    type TestWindow = Window & {
      __originalVisualViewportDescriptor?: PropertyDescriptor;
      __simulatedVisualViewport?: VisualViewport;
    };
    const testWindow = window as TestWindow;
    const descriptor = testWindow.__originalVisualViewportDescriptor;
    if (descriptor) Object.defineProperty(window, "visualViewport", descriptor);
    else Reflect.deleteProperty(window, "visualViewport");
    delete testWindow.__originalVisualViewportDescriptor;
    delete testWindow.__simulatedVisualViewport;
    window.dispatchEvent(new Event("resize"));
  });
}

async function expectTaskCreateActionsReachable(dialog: Locator) {
  const geometry = await readTaskCreateGeometry(dialog);
  expect(geometry).not.toBeNull();
  if (!geometry?.create) return;
  expect(geometry.body.height).toBeGreaterThan(0);
  expect(geometry.body.scrollHeight).toBeGreaterThan(geometry.body.height);
  expect(geometry.cancel.y).toBeGreaterThanOrEqual(geometry.visualViewport.top);
  expect(geometry.cancel.bottom).toBeLessThanOrEqual(geometry.visualViewport.bottom);
  expect(geometry.create.y).toBeGreaterThanOrEqual(geometry.visualViewport.top);
  expect(geometry.create.bottom).toBeLessThanOrEqual(geometry.visualViewport.bottom);
  expect(geometry.createHitTarget).toBe("submit-start-agent");
}

// @covers AC-UI-KEYBOARD-SHORTCUT-COMPOSITION-001.2, .4, .5
for (const signal of COMPOSITION_CASES) {
  test(`phone Create Task ignores synthetic ${signal.name} and accepts an ordinary chord`, async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await verifyTaskCreateComposition({
      page: testPage,
      api: apiClient,
      workspaceId: seedData.workspaceId,
      capture: prCapture,
      mobile: true,
      signal,
    });
  });
}

test("phone Create Task retains visible touch submission", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const title = `Phone create layout ${Date.now()}`;
  const description = "Create task layout recovery draft";
  const requests: Request[] = [];
  const observeCreate = createTaskRequestObserver(requests);
  const previousSettings = await apiClient.getUserSettings();
  const previousWorkspaceId = previousSettings.settings.workspace_id;
  const previousLayout = previousSettings.settings.kanban_view_mode;
  let createdTaskId: string | undefined;
  let visualViewportSimulated = false;
  testPage.on("request", observeCreate);
  try {
    await openPhoneList(testPage);
    await testPage.setViewportSize({ width: 669, height: 951 });
    await testPage.getByTestId("mobile-fab").tap();
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    await settleTaskCreateDialog(dialog);
    await assertTaskCreateLayout(dialog, "empty");
    const submitTooltip = testPage.locator(
      '[data-slot="tooltip-content"]:not([data-state="closed"])',
    );
    await dialog.getByTestId("submit-start-agent-wrapper").hover();
    await expect(submitTooltip).toContainText("Add a task title");
    await expect(submitTooltip.locator('[data-slot="kbd-group"]')).toHaveCount(0);
    await prCapture.screenshot("mobile-create-disabled-reason", {
      caption: "The disabled phone action explains the missing title without a shortcut overlay.",
    });
    await testPage.mouse.move(0, 0);
    await expect(submitTooltip).toBeHidden();
    const createWithoutAgent = dialog.getByTestId("mobile-create-without-agent");
    const primarySubmit = dialog.locator('form button[type="submit"]');
    await expect(primarySubmit).toBeDisabled();
    if (await createWithoutAgent.count()) {
      await expect(createWithoutAgent).toBeVisible();
      await expect(createWithoutAgent).toBeDisabled();
    }
    await prCapture.screenshot("mobile-create-empty", {
      caption: "Phone List Create Task empty state with disabled submit and Cancel visible.",
    });

    const cancelBox = await dialog.getByTestId("submit-cancel").boundingBox();
    expect(cancelBox).not.toBeNull();
    if (!cancelBox) return;
    await dialog.getByTestId("submit-cancel").tap({ position: { x: 1, y: cancelBox.height / 2 } });
    await expect(dialog).not.toBeVisible();
    expect(requests).toHaveLength(0);
    expect((await apiClient.listTasks(seedData.workspaceId)).tasks).not.toContainEqual(
      expect.objectContaining({ title }),
    );

    await testPage.getByTestId("mobile-fab").tap();
    await expect(dialog).toBeVisible();
    await settleTaskCreateDialog(dialog);
    const titleInput = dialog.getByTestId("task-title-input");
    const editor = dialog.getByTestId("task-description-input");
    await titleInput.fill(title);
    await editor.fill(description);
    await expect(primarySubmit).toBeEnabled();
    const options = await openMobileTaskOptions(dialog);
    const priority = options.getByTestId("task-create-priority-select");
    await priority.tap();
    await testPage.getByTestId("task-create-priority-option-high").tap();
    await expect(priority).toContainText("High");
    await assertTaskCreateLayout(dialog, "expanded");
    await prCapture.screenshot("mobile-create-options", {
      caption: "Phone task creation exposes its priority setting in Options.",
    });
    await closeMobileTaskOptions(options);

    await editor.focus();
    await setSimulatedVisualViewport(testPage, 520);
    visualViewportSimulated = true;
    await expect
      .poll(async () => (await readTaskCreateGeometry(dialog))?.visualViewport.height)
      .toBe(520);
    await expect.poll(() => dialog.evaluate((root) => root.style.height)).toBe("520px");
    await settleTaskCreateDialog(dialog);
    await assertTaskCreateLayout(dialog, "keyboard-sized");
    const body = dialog.getByTestId("task-create-form-body");
    const attach = dialog.getByRole("button", { name: "Attach files" });
    const footerBefore = await dialog.getByTestId("task-create-dialog-footer").boundingBox();
    const [bodyScrollTop, attachBox] = await Promise.all([
      body.evaluate((element) => element.scrollTop),
      attach.boundingBox(),
    ]);
    expect(bodyScrollTop).toBe(0);
    expect(attachBox).not.toBeNull();
    if (!attachBox) return;
    expect(attachBox.y + attachBox.height).toBeLessThanOrEqual(520);
    const footerAfter = await dialog.getByTestId("task-create-dialog-footer").boundingBox();
    expect(footerBefore).not.toBeNull();
    expect(footerAfter).not.toBeNull();
    if (!footerBefore || !footerAfter) return;
    expect(footerAfter.y).toBeCloseTo(footerBefore.y, 0);
    await assertTaskCreateLayout(dialog, "keyboard-toolbar-visible");
    await prCapture.screenshot("mobile-create-keyboard", {
      caption: "Phone Create Task with a simulated reduced visual viewport and pinned footer.",
    });

    await restoreVisualViewport(testPage);
    visualViewportSimulated = false;
    await expect
      .poll(async () => (await readTaskCreateGeometry(dialog))?.visualViewport.height)
      .toBe(951);
    await settleTaskCreateDialog(dialog);
    await assertTaskCreateLayout(dialog, "restored");
    const createAction = primarySubmit;
    const createBox = await createAction.boundingBox();
    expect(createBox).not.toBeNull();
    if (!createBox) return;
    const createHitTarget = await testPage.evaluate(
      ({ x, y }) => {
        const target = document.elementFromPoint(x, y);
        return (
          target?.closest('[data-testid="submit-start-agent"]')?.getAttribute("data-testid") ??
          target?.tagName ??
          null
        );
      },
      { x: createBox.x + createBox.width - 8, y: createBox.y + createBox.height / 2 },
    );
    expect(createHitTarget).toBe("submit-start-agent");
    const created = waitForHttp(testPage, "POST", /^\/api\/v1\/tasks$/);
    await createAction.tap({ position: { x: createBox.width - 8, y: createBox.height / 2 } });
    const response = await created;
    expect(response.ok()).toBe(true);
    createdTaskId = (await response.json()).id;
    expect(requests).toHaveLength(1);
    expect(requests[0].postDataJSON()).toMatchObject({ title, description });
    await expect(dialog).not.toBeVisible();

    await testPage.reload();
    const { tasks } = await apiClient.listTasks(seedData.workspaceId);
    expect(tasks.filter((task) => task.title === title)).toEqual([
      expect.objectContaining({ id: createdTaskId, title }),
    ]);
    await expect.poll(async () => (await apiClient.getTask(createdTaskId!)).priority).toBe("high");
    await expect(testPage).toHaveURL(new RegExp(`/t/${createdTaskId}(?:\\?.*)?$`));
    await expect(testPage.getByTestId("mobile-task-picker-trigger")).toContainText(title);
    await prCapture.screenshot("mobile-create-reloaded", {
      caption: "Phone List after reload with the created task present exactly once.",
    });
    await test.info().attach("mobile-create-result", {
      body: JSON.stringify({ taskId: createdTaskId, createRequests: requests.length }, null, 2),
      contentType: "application/json",
    });
  } finally {
    if (visualViewportSimulated) await restoreVisualViewport(testPage);
    testPage.removeListener("request", observeCreate);
    const { tasks } = await apiClient.listTasks(seedData.workspaceId);
    for (const task of tasks.filter((candidate) => candidate.title === title)) {
      await apiClient.deleteTask(task.id);
    }
    await apiClient.saveUserSettings({
      workspace_id: previousWorkspaceId ?? seedData.workspaceId,
      ...(previousLayout === undefined ? {} : { kanban_view_mode: previousLayout }),
    });
  }
});

test("phone writing space keeps the attachment action visible through keyboard resizing", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const secondWorkflow = await apiClient.createWorkflow(
    seedData.workspaceId,
    `Phone writing space ${Date.now()}`,
    "simple",
  );
  const title = `Phone writing space ${Date.now()}`;
  const attachmentName = "writing-space-context.txt";
  let visualViewportSimulated = false;
  try {
    await openPhoneList(testPage);
    await testPage.setViewportSize({ width: 669, height: 951 });
    await testPage.getByTestId("mobile-fab").tap();
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    await settleTaskCreateDialog(dialog);
    const editor = dialog.getByTestId("task-description-input");
    await dialog.getByTestId("task-title-input").fill(title);
    await dialog
      .locator('input[type="file"]')
      .first()
      .setInputFiles({
        name: attachmentName,
        mimeType: "text/plain",
        buffer: Buffer.from("Context attached while the prompt grows and shrinks."),
      });
    await expect(dialog.getByTestId("composer-context-row")).toContainText(attachmentName);
    await editor.fill(
      `${"A long phone task prompt. ".repeat(220)} Keep the final sentence visible.`,
    );

    const repository = dialog.getByTestId("mobile-repository-manager");
    const workflow = dialog.getByTestId("workflow-selector-trigger");
    await expect(repository).toBeVisible();
    await expect(workflow).toBeVisible();
    const [repositoryBox, workflowBox, repositoryStyle, workflowStyle] = await Promise.all([
      repository.boundingBox(),
      workflow.boundingBox(),
      repository.evaluate((element) => {
        const style = getComputedStyle(element);
        return { border: style.borderTopColor, radius: style.borderTopLeftRadius };
      }),
      workflow.evaluate((element) => {
        const style = getComputedStyle(element);
        return { border: style.borderTopColor, radius: style.borderTopLeftRadius };
      }),
    ]);
    expect(repositoryBox?.height).toBe(workflowBox?.height);
    expect(repositoryBox?.width).toBe(workflowBox?.width);
    expect(repositoryStyle).toEqual(workflowStyle);
    // The outline button variant carries its own dark-theme fill.
    const fill = (trigger: typeof workflow) =>
      trigger.evaluate((element) => {
        const dark = document.documentElement.classList.contains("dark");
        document.documentElement.classList.add("dark");
        element.style.transition = "none";
        const color = getComputedStyle(element).backgroundColor;
        document.documentElement.classList.toggle("dark", dark);
        return color;
      });
    expect(await fill(workflow)).toBe(await fill(repository));
    const labelInset = (trigger: typeof workflow) =>
      trigger.evaluate((element) => {
        const label = element.querySelector("span");
        return label!.getBoundingClientRect().left - element.getBoundingClientRect().left;
      });
    expect(Math.abs((await labelInset(workflow)) - (await labelInset(repository)))).toBeLessThan(4);
    await prCapture.screenshot("mobile-create-matched-choice-frames", {
      caption: "Repository and workflow controls share a frame in the phone task composer.",
    });

    await editor.evaluate((element) => element.focus({ preventScroll: true }));
    await setSimulatedVisualViewport(testPage, 385);
    visualViewportSimulated = true;
    await expect
      .poll(async () => (await readTaskCreateGeometry(dialog))?.visualViewport.height)
      .toBe(385);
    await settleTaskCreateDialog(dialog);

    const body = dialog.getByTestId("task-create-form-body");
    const attach = dialog.getByRole("button", { name: "Attach files" });
    const footer = dialog.getByTestId("task-create-dialog-footer");
    const [bodyTop, bodyScrollTop, editorSize, attachBox, footerBox, footerClass] =
      await Promise.all([
        body.evaluate((element) => element.getBoundingClientRect().top),
        body.evaluate((element) => element.scrollTop),
        editor.evaluate((element) => ({
          height: element.getBoundingClientRect().height,
          scrollHeight: element.scrollHeight,
          clientHeight: element.clientHeight,
        })),
        attach.boundingBox(),
        footer.boundingBox(),
        footer.getAttribute("class"),
      ]);
    expect(editorSize.scrollHeight).toBeGreaterThan(editorSize.clientHeight);
    expect(bodyScrollTop).toBe(0);
    expect(attachBox).not.toBeNull();
    expect(footerBox).not.toBeNull();
    if (!attachBox || !footerBox) return;
    expect(attachBox.y).toBeGreaterThanOrEqual(bodyTop);
    expect(attachBox.y + attachBox.height).toBeLessThanOrEqual(385);
    expect(footerBox.y + footerBox.height).toBeLessThanOrEqual(385);
    expect(footerClass).not.toContain("pb-[env(safe-area-inset-bottom,0px)]");
    const bodyBottom = await body.evaluate((element) => element.getBoundingClientRect().bottom);
    expect(bodyBottom - (attachBox.y + attachBox.height)).toBeLessThanOrEqual(12);
    await assertTaskCreateLayout(dialog, "writing-space-keyboard-open");
    await prCapture.screenshot("mobile-create-writing-space-keyboard", {
      caption: "The prompt scrolls inside its editor while the attachment toolbar stays visible.",
    });

    const titleInput = dialog.getByTestId("task-title-input");
    await titleInput.evaluate((element) => element.focus());
    const titleBox = await titleInput.boundingBox();
    expect(titleBox!.y + titleBox!.height).toBeLessThanOrEqual(bodyBottom);
    await editor.evaluate((element) => element.focus({ preventScroll: true }));
    await body.evaluate((element) => element.scrollTo({ top: 0 }));

    // Wrapped attachment chips on a narrow phone must not push the toolbar out.
    await testPage.setViewportSize({ width: 360, height: 740 });
    await dialog
      .locator('input[type="file"]')
      .first()
      .setInputFiles({
        name: `second-${attachmentName}`,
        mimeType: "text/plain",
        buffer: Buffer.from("A second attachment."),
      });
    await expect(dialog.getByTestId("composer-context-row")).toContainText(
      `second-${attachmentName}`,
    );
    await expect
      .poll(() =>
        attach.evaluate((element) => {
          const frame = element.closest(".overflow-hidden")!.getBoundingClientRect();
          return element.getBoundingClientRect().bottom - frame.bottom;
        }),
      )
      .toBeLessThanOrEqual(0);
    await testPage.setViewportSize({ width: 669, height: 951 });

    await restoreVisualViewport(testPage);
    visualViewportSimulated = false;
    await settleTaskCreateDialog(dialog);
    const restoredEditorHeight = await editor.evaluate(
      (element) => element.getBoundingClientRect().height,
    );
    expect(restoredEditorHeight).toBeGreaterThan(editorSize.height);
    expect(await footer.getAttribute("class")).toContain("pb-[env(safe-area-inset-bottom,0px)]");
    await prCapture.screenshot("mobile-create-writing-space-keyboard-closed", {
      caption: "The prompt grows again when the phone keyboard closes.",
    });
  } finally {
    if (visualViewportSimulated) await restoreVisualViewport(testPage);
    await testPage.keyboard.press("Escape").catch(() => undefined);
    await apiClient.deleteWorkflow(secondWorkflow.id).catch(() => undefined);
  }
});

test("keeps focused task composition reachable in short and panned keyboard viewports", async ({
  testPage,
  prCapture,
}) => {
  const title = `Phone keyboard layout ${Date.now()}`;
  const description = "Focused prompt remains available across keyboard viewport changes.";
  let visualViewportSimulated = false;
  let webkitPositioningSimulated = false;
  let previousRenderingEngine: string | undefined;
  try {
    await openPhoneList(testPage);
    await testPage.setViewportSize({ width: 360, height: 740 });
    await testPage.getByTestId("mobile-fab").tap();
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    await settleTaskCreateDialog(dialog);
    const titleInput = dialog.getByTestId("task-title-input");
    const editor = dialog.getByTestId("task-description-input");
    await titleInput.fill(title);
    await editor.fill(description);
    await closeMobileTaskOptions(await openMobileTaskOptions(dialog));
    await editor.tap();
    await expect(editor).toBeFocused();

    // Exercise the WebKit safe-motion rules during keyboard viewport updates.
    previousRenderingEngine = await testPage.evaluate(
      () => document.documentElement.dataset.renderingEngine,
    );
    await testPage.evaluate(() => {
      document.documentElement.dataset.renderingEngine = "webkit";
    });
    webkitPositioningSimulated = true;
    await titleInput.tap();
    await expect(titleInput).toBeFocused();
    await setSimulatedVisualViewport(testPage, 330);
    visualViewportSimulated = true;
    await expect
      .poll(async () => (await readTaskCreateGeometry(dialog))?.visualViewport.height)
      .toBe(330);
    await settleTaskCreateDialog(dialog);
    const formBody = dialog.getByTestId("task-create-form-body");
    await formBody.evaluate((body) => {
      body.scrollTop = body.scrollHeight;
    });
    await editor.evaluate((element) => element.focus({ preventScroll: true }));
    await expect(editor).toBeFocused();
    await settleTaskCreateDialog(dialog);
    await assertFocusedPromptVisibleInBody(dialog, "focus-after-keyboard-open");
    await formBody.evaluate((body) => {
      body.scrollTop = 0;
    });
    await editor.tap();
    await expect(editor).toBeFocused();
    for (const [top, height] of [
      [0, 330],
      [0, 260],
      [380, 330],
    ] as const) {
      await updateSimulatedVisualViewport(testPage, top, height);
      await expect
        .poll(async () => (await readTaskCreateGeometry(dialog))?.visualViewport.bottom)
        .toBe(top + height);
      await settleTaskCreateDialog(dialog);
      const state = top === 0 ? `keyboard-${height}` : "keyboard-panned";
      await assertTaskCreateLayout(dialog, state, { allowEditorOverflow: true });
      await expectTaskCreateActionsReachable(dialog);
      if (top === 0 && height === 330) {
        const moreOptions = dialog.getByRole("button", { name: "More options" });
        await expect(moreOptions).toBeVisible();
        const optionsBox = await moreOptions.boundingBox();
        expect(optionsBox?.width).toBeGreaterThanOrEqual(44);
        expect(optionsBox?.height).toBeGreaterThanOrEqual(44);
      }
      await expect(editor).toBeFocused();
      await expect(editor).toHaveText(description);
      await assertFocusedPromptVisibleInBody(dialog, state);
      await prCapture.screenshot(`mobile-create-${state}`, {
        caption: `Phone Create Task remains editable with Cancel and Start task visible at ${height}px.`,
      });
    }

    for (const height of [419, 420]) {
      await updateSimulatedVisualViewport(testPage, 0, height);
      await expect
        .poll(async () => (await readTaskCreateGeometry(dialog))?.visualViewport.height)
        .toBe(height);
      await settleTaskCreateDialog(dialog);
      await expect(editor).toBeFocused();
      await expect(editor).toHaveText(description);
      await assertTaskCreateLayout(dialog, `compact-boundary-${height}`);
      await assertFocusedPromptVisibleInBody(dialog, `compact-boundary-${height}`);
      await prCapture.screenshot(`mobile-create-compact-boundary-${height}`, {
        caption: `Focused prompt caret remains inside the scrollable body at ${height}px.`,
      });
    }

    await restoreVisualViewport(testPage);
    visualViewportSimulated = false;
    await testPage.evaluate((engine) => {
      if (engine === undefined) delete document.documentElement.dataset.renderingEngine;
      else document.documentElement.dataset.renderingEngine = engine;
    }, previousRenderingEngine);
    webkitPositioningSimulated = false;
    await expect
      .poll(async () => (await readTaskCreateGeometry(dialog))?.visualViewport.height)
      .toBe(740);
    await settleTaskCreateDialog(dialog);
    await expect(editor).toBeFocused();
    await expect(editor).toHaveText(description);
    await assertTaskCreateLayout(dialog, "keyboard-restored");
    await test.info().attach("task-create-keyboard-recovery", {
      body: JSON.stringify(
        { title, description, focused: await editor.evaluate((e) => e === document.activeElement) },
        null,
        2,
      ),
      contentType: "application/json",
    });
    await prCapture.screenshot("mobile-create-keyboard-restored", {
      caption:
        "Phone Create Task after keyboard viewport restoration with prompt and focus retained.",
    });
  } finally {
    if (visualViewportSimulated) await restoreVisualViewport(testPage);
    if (webkitPositioningSimulated) {
      await testPage
        .evaluate((engine) => {
          if (engine === undefined) delete document.documentElement.dataset.renderingEngine;
          else document.documentElement.dataset.renderingEngine = engine;
        }, previousRenderingEngine)
        .catch(() => undefined);
    }
    await testPage.keyboard.press("Escape").catch(() => undefined);
  }
});

test("reveals a new phone submit error after the form body has scrolled", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const title = `Phone submit error ${Date.now()}`;
  let submitRequests = 0;
  await testPage.route("**/api/v1/tasks", async (route) => {
    if (route.request().method() !== "POST") return route.continue();
    submitRequests += 1;
    await route.fulfill({
      status: 400,
      contentType: "application/json",
      body: JSON.stringify({
        error: "simulated task creation rejection",
        creation_rejected: true,
      }),
    });
  });

  await openPhoneList(testPage);
  await testPage.setViewportSize({ width: 360, height: 740 });
  await testPage.getByTestId("mobile-fab").tap();
  const dialog = testPage.getByTestId("create-task-dialog");
  await expect(dialog).toBeVisible();
  await settleTaskCreateDialog(dialog);
  await dialog.getByTestId("task-title-input").fill(title);
  await dialog.getByTestId("task-description-input").fill("This submit should fail once.");
  await closeMobileTaskOptions(await openMobileTaskOptions(dialog));
  await setSimulatedVisualViewport(testPage, 420);
  await settleTaskCreateDialog(dialog);
  const body = dialog.getByTestId("task-create-form-body");
  await body.evaluate((element) => {
    element.scrollTop = element.scrollHeight;
  });
  const beforeScrollTop = await body.evaluate((element) => element.scrollTop);
  expect(beforeScrollTop).toBeGreaterThan(0);

  const response = waitForHttp(testPage, "POST", /^\/api\/v1\/tasks$/);
  await dialog.getByTestId("submit-start-agent").tap();
  expect((await response).status()).toBe(400);
  const error = dialog.getByTestId("task-submit-error");
  await expect(error).toBeVisible();
  const [bodyBox, errorBox, afterScrollTop] = await Promise.all([
    body.boundingBox(),
    error.boundingBox(),
    body.evaluate((element) => element.scrollTop),
  ]);
  expect(bodyBox).not.toBeNull();
  expect(errorBox).not.toBeNull();
  if (!bodyBox || !errorBox) return;
  expect(errorBox.y).toBeGreaterThanOrEqual(bodyBox.y);
  expect(errorBox.y + errorBox.height).toBeLessThanOrEqual(bodyBox.y + bodyBox.height);
  expect(afterScrollTop).toBeLessThan(beforeScrollTop);
  expect(submitRequests).toBe(1);
  expect(
    (await apiClient.listTasks(seedData.workspaceId)).tasks.filter((task) => task.title === title),
  ).toHaveLength(0);
});

test("opens short-screen submit options without submitting until a choice is made", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const title = `Phone short footer ${Date.now()}`;
  let visualViewportSimulated = false;
  const createRequests: Request[] = [];
  const observeCreate = createTaskRequestObserver(createRequests);
  testPage.on("request", observeCreate);
  try {
    await openPhoneList(testPage);
    await testPage.setViewportSize({ width: 360, height: 740 });
    await testPage.getByTestId("mobile-fab").tap();
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    await settleTaskCreateDialog(dialog);
    const titleInput = dialog.getByTestId("task-title-input");
    const editor = dialog.getByTestId("task-description-input");
    await titleInput.fill(title);
    await editor.fill("Alternate submission remains available on a short screen.");
    await closeMobileTaskOptions(await openMobileTaskOptions(dialog));
    await editor.tap();
    await expect(editor).toBeFocused();

    await setSimulatedVisualViewport(testPage, 330);
    visualViewportSimulated = true;
    await expect
      .poll(async () => (await readTaskCreateGeometry(dialog))?.visualViewport.height)
      .toBe(330);
    await settleTaskCreateDialog(dialog);
    await assertTaskCreateLayout(dialog, "short-footer-options");
    await expectTaskCreateActionsReachable(dialog);
    await assertFocusedPromptVisibleInBody(dialog, "short-footer-options");

    const moreOptions = dialog.getByRole("button", { name: "More options" });
    const optionsBox = await moreOptions.boundingBox();
    expect(optionsBox?.width).toBeGreaterThanOrEqual(44);
    expect(optionsBox?.height).toBeGreaterThanOrEqual(44);
    await dwell(
      testPage,
      450,
      "negative-assertion",
      "wait for the focused short-screen editor to settle before the menu tap",
    );
    expect(
      await testPage.evaluate(
        () =>
          document.elementFromPoint(321, 291)?.closest<HTMLElement>("[data-testid]")?.dataset
            .testid ?? null,
      ),
    ).toBe("submit-start-agent-chevron");
    await testPage.touchscreen.tap(321, 291);
    const optionsMenu = dialog.getByRole("menu");
    await expect(optionsMenu).toBeVisible();
    await dwell(
      testPage,
      450,
      "negative-assertion",
      "opening More options must not submit or create a task",
    );
    expect(createRequests).toHaveLength(0);
    expect(
      (await apiClient.listTasks(seedData.workspaceId)).tasks.filter(
        (task) => task.title === title,
      ),
    ).toHaveLength(0);
    const optionsText = await optionsMenu.innerText();
    expect(optionsText).toContain("Start task in plan mode");
    expect(optionsText).toContain("Create without starting agent");
    await prCapture.screenshot("mobile-create-options-open", {
      caption: "Short-screen More options opens without submitting or persisting a task.",
    });

    await titleInput.tap();
    await expect(optionsMenu).not.toBeVisible();
    await expect(dialog).toBeVisible();
    await dwell(
      testPage,
      250,
      "negative-assertion",
      "dismissing the short-screen menu must leave task creation untouched",
    );
    expect(createRequests).toHaveLength(0);
    expect(
      (await apiClient.listTasks(seedData.workspaceId)).tasks.filter(
        (task) => task.title === title,
      ),
    ).toHaveLength(0);

    await moreOptions.tap();
    await expect(optionsMenu).toBeVisible();
    await dwell(
      testPage,
      450,
      "negative-assertion",
      "reopening More options must not submit before a menu choice",
    );
    expect(createRequests).toHaveLength(0);
    const createOnly = optionsMenu.getByTestId("submit-create-without-agent");
    const created = waitForHttp(testPage, "POST", /^\/api\/v1\/tasks$/);
    await createOnly.tap();
    const response = await created;
    expect(response.ok()).toBe(true);
    expect(createRequests).toHaveLength(1);
    expect(createRequests[0].postDataJSON()).toMatchObject({
      title,
      state: "CREATED",
      prepare_session: true,
    });
    const createdTask = await response.json();
    const { tasks } = await apiClient.listTasks(seedData.workspaceId);
    expect(tasks.filter((task) => task.title === title)).toEqual([
      expect.objectContaining({ id: createdTask.id, title, state: "CREATED" }),
    ]);
    await prCapture.screenshot("mobile-create-options-chosen", {
      caption: "An explicit Create without starting agent choice creates exactly one task.",
    });
  } finally {
    if (visualViewportSimulated) await restoreVisualViewport(testPage);
    testPage.removeListener("request", observeCreate);
    const { tasks } = await apiClient.listTasks(seedData.workspaceId);
    for (const task of tasks.filter((candidate) => candidate.title === title)) {
      await apiClient.deleteTask(task.id);
    }
  }
});

// @covers AC-UI-MOBILE-TASK-LAYOUT-001.4
test("keeps the delayed phone plan-mode choice unobstructed and submits it once", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const title = `Phone plan mode ${Date.now()}`;
  const createRequests: Request[] = [];
  const observeCreate = createTaskRequestObserver(createRequests);
  let visualViewportSimulated = false;
  testPage.on("request", observeCreate);
  try {
    await openPhoneList(testPage);
    await testPage.setViewportSize({ width: 360, height: 740 });
    await testPage.getByTestId("mobile-fab").tap();
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    await settleTaskCreateDialog(dialog);
    const titleInput = dialog.getByTestId("task-title-input");
    const editor = dialog.getByTestId("task-description-input");
    await titleInput.fill(title);
    await editor.fill("Keep the plan-mode action available on a short screen.");
    await closeMobileTaskOptions(await openMobileTaskOptions(dialog));
    await editor.tap();
    await expect(editor).toBeFocused();

    await setSimulatedVisualViewport(testPage, 330);
    visualViewportSimulated = true;
    await expect
      .poll(async () => (await readTaskCreateGeometry(dialog))?.visualViewport.height)
      .toBe(330);
    await settleTaskCreateDialog(dialog);
    await assertTaskCreateLayout(dialog, "short-plan-mode-options");
    await expectTaskCreateActionsReachable(dialog);
    await assertFocusedPromptVisibleInBody(dialog, "short-plan-mode-options");
    await dwell(
      testPage,
      450,
      "negative-assertion",
      "allow the focused short-screen editor to settle before the More options touch",
    );
    expect(
      await testPage.evaluate(
        () =>
          document.elementFromPoint(321, 291)?.closest<HTMLElement>("[data-testid]")?.dataset
            .testid ?? null,
      ),
    ).toBe("submit-start-agent-chevron");
    await testPage.touchscreen.tap(321, 291);

    const optionsMenu = dialog.getByRole("menu");
    await expect(optionsMenu).toBeVisible();
    await dwell(
      testPage,
      2500,
      "negative-assertion",
      "allow the keyboard-shortcut tooltip delay to elapse over the open menu",
    );
    await expect(optionsMenu).toBeVisible();
    await expect(
      testPage.locator(
        '[data-slot="tooltip-content"]:not([data-state="closed"]) [data-slot="kbd-group"]',
      ),
    ).toHaveCount(0);

    const planMode = optionsMenu.getByTestId("submit-plan-mode");
    const planModeBox = await planMode.boundingBox();
    expect(planModeBox).not.toBeNull();
    if (!planModeBox) return;
    const planModeHitTarget = await testPage.evaluate(
      ({ x, y }) => {
        const target = document.elementFromPoint(x, y);
        return (
          target?.closest('[data-testid="submit-plan-mode"]')?.getAttribute("data-testid") ??
          target?.getAttribute("data-testid") ??
          target?.tagName ??
          null
        );
      },
      { x: planModeBox.x + planModeBox.width / 2, y: planModeBox.y + planModeBox.height / 2 },
    );
    expect(planModeHitTarget).toBe("submit-plan-mode");
    expect(createRequests).toHaveLength(0);
    await expect(
      (await apiClient.listTasks(seedData.workspaceId)).tasks.filter(
        (task) => task.title === title,
      ),
    ).toHaveLength(0);
    await prCapture.screenshot("mobile-create-options-delayed", {
      caption:
        "After the tooltip delay, the phone Plan mode choice remains readable and hit-testable.",
    });

    const created = waitForHttp(testPage, "POST", /^\/api\/v1\/tasks$/);
    await planMode.tap({
      position: { x: planModeBox.width / 2, y: planModeBox.height / 2 },
    });
    const response = await created;
    expect(response.ok()).toBe(true);
    expect(createRequests).toHaveLength(1);
    expect(createRequests[0].postDataJSON()).toMatchObject({
      title,
      state: "IN_PROGRESS",
      start_agent: true,
      plan_mode: true,
    });
    const createdTask = await response.json();
    const { tasks } = await apiClient.listTasks(seedData.workspaceId);
    expect(tasks.filter((task) => task.title === title)).toEqual([
      expect.objectContaining({ id: createdTask.id, title }),
    ]);
    await prCapture.screenshot("mobile-create-plan-mode-chosen", {
      caption: "An intentional Plan mode choice creates exactly one task.",
    });
  } finally {
    if (visualViewportSimulated) await restoreVisualViewport(testPage);
    testPage.removeListener("request", observeCreate);
    const { tasks } = await apiClient.listTasks(seedData.workspaceId);
    for (const task of tasks.filter((candidate) => candidate.title === title)) {
      await apiClient.deleteTask(task.id);
    }
  }
});
