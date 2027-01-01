import { phoneTaskCreationAction } from "../../helpers/create-task-dialog";
import { expect, type Locator, type Page, type Request, type TestInfo } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import { dwell, waitForHttp } from "../../helpers/causal-waits";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { expectTaskDescription } from "../../pages/task-description-editor";

export const COMPOSITION_CASES = [
  // Meta and keyCode0 isolate host admission from Linux ProseMirror's Ctrl+Enter
  // hard-break keymap and Enter fallback. Hook tests cover both modifiers/code13.
  { name: "isComposing", isComposing: true, keyCode: 0, ctrlKey: false, metaKey: true },
  { name: "legacy 229", isComposing: false, keyCode: 229, ctrlKey: false, metaKey: true },
] as const;

type FlowArgs = {
  page: Page;
  api: ApiClient;
  workspaceId: string;
  capture: PrAssetCapture;
  mobile?: boolean;
  viewport?: { width: number; height: number };
  signal?: (typeof COMPOSITION_CASES)[number];
};

type ResponsiveFlowArgs = Pick<FlowArgs, "page" | "api" | "workspaceId" | "capture"> & {
  testInfo: TestInfo;
};

async function clearInitialRepository(page: Page, dialog: Locator, mobile: boolean) {
  const sources = mobile ? page.getByTestId("mobile-repository-sheet-content") : dialog;
  if (mobile) await dialog.getByTestId("mobile-repository-manager").tap();
  const removeRepository = sources.getByTestId("remove-repo-chip");
  if (mobile) await removeRepository.tap();
  else await removeRepository.click();
  await expect(removeRepository).toHaveCount(0);
  if (mobile) {
    await page.getByTestId("mobile-repository-done").tap();
    await expect(sources).toBeHidden();
  }
}

async function openTaskCreateDialog(page: Page, mobile: boolean, viewport?: FlowArgs["viewport"]) {
  if (viewport) await page.setViewportSize(viewport);
  await page.goto("/");
  await expect(page.getByTestId("kanban-board")).toBeVisible();
  const opener = page.getByTestId(mobile ? "mobile-fab" : "create-task-button");
  await expect(opener).toHaveCount(1);
  if (mobile) await opener.tap();
  else await opener.click();
  const dialog = page.getByTestId("create-task-dialog");
  await expect(dialog).toHaveCount(1);
  await expect(dialog).toBeVisible();
  await settleTaskCreateDialog(dialog);
  if (viewport) await assertDialogWithinViewport(dialog, page);
  return dialog;
}

export async function settleTaskCreateDialog(dialog: Locator) {
  await dialog.evaluate(async (element) => {
    await Promise.all(
      element
        .getAnimations({ subtree: true })
        .filter((animation) => animation.effect?.getComputedTiming().iterations !== Infinity)
        .map((animation) => animation.finished.catch(() => undefined)),
    );

    const body = element.querySelector<HTMLElement>('[data-testid="task-create-form-body"]');
    const editor = element.querySelector<HTMLElement>('[data-testid="task-description-input"]');
    const footer = element.querySelector<HTMLElement>('[data-testid="task-create-dialog-footer"]');
    if (!body || !editor || !footer) {
      throw new Error("Task Create dialog is missing its scrollable body, editor or footer");
    }

    const measureGeometry = () => {
      const bounds = [element, body, editor, footer].flatMap((target) => {
        const { top, bottom } = target.getBoundingClientRect();
        return [top, bottom];
      });
      const selection = window.getSelection();
      const caret = selection?.rangeCount ? selection.getRangeAt(0).getBoundingClientRect() : null;
      const viewport = window.visualViewport;
      return [
        window.innerWidth,
        window.innerHeight,
        viewport?.height ?? window.innerHeight,
        viewport?.offsetTop ?? 0,
        body.scrollTop,
        ...bounds,
        ...(caret ? [caret.top, caret.bottom, caret.height] : []),
      ];
    };

    let previous: number[] | undefined;
    let last: number[] = [];
    for (let frame = 0; frame < 60; frame += 1) {
      await new Promise<void>((resolve) => requestAnimationFrame(() => resolve()));
      last = measureGeometry();
      if (
        previous &&
        previous.length === last.length &&
        last.every((value, index) => Math.abs(value - previous[index]!) <= 0.25)
      ) {
        return;
      }
      previous = last;
    }
    throw new Error(`Task Create dialog geometry did not settle: ${JSON.stringify(last)}`);
  });
}

export async function verifyTaskCreateComposition({
  page,
  api,
  workspaceId,
  capture,
  mobile = false,
  viewport,
  signal,
}: FlowArgs) {
  const title = `IME ${mobile ? "phone" : "desktop"} ${signal?.name ?? "touch"}`;
  const prompt = "Disposable composition regression draft";
  const requests: Request[] = [];
  const observeCreate = (request: Request) => {
    if (request.method() === "POST" && new URL(request.url()).pathname === "/api/v1/tasks") {
      requests.push(request);
    }
  };
  page.on("request", observeCreate);
  let taskId: string | undefined;
  try {
    const dialog = await openTaskCreateDialog(page, mobile, viewport);
    await clearInitialRepository(page, dialog, mobile);
    await dialog.getByTestId("task-title-input").fill(title);
    const editor = dialog.getByTestId("task-description-input");
    await editor.fill(prompt);
    await expect(dialog.getByTestId("submit-start-agent")).toBeEnabled();
    if (signal) {
      const result = await editor.evaluate((element, init) => {
        let propagated = false;
        const observe = () => {
          propagated = true;
        };
        document.addEventListener("keydown", observe);
        const event = new KeyboardEvent("keydown", {
          key: "Enter",
          code: "Enter",
          bubbles: true,
          cancelable: true,
          ...init,
        });
        try {
          element.dispatchEvent(event);
          return { defaultPrevented: event.defaultPrevented, propagated };
        } finally {
          document.removeEventListener("keydown", observe);
        }
      }, signal);
      await dwell(
        page,
        250,
        "negative-assertion",
        "Observe the armed create counter after synthetic composition confirmation",
      );
      expect(requests).toHaveLength(0);
      expect(result).toEqual({ defaultPrevented: false, propagated: true });
      await expect(dialog).toBeVisible();
      await expectTaskDescription(editor, prompt);
      await expect(dialog.getByTestId("task-title-input")).toHaveValue(title);
      await dialog.evaluate(async (element) => {
        await Promise.all(
          element
            .getAnimations({ subtree: true })
            .filter((animation) => animation.effect?.getComputedTiming().iterations !== Infinity)
            .map((animation) => animation.finished.catch(() => undefined)),
        );
      });
      if (signal.isComposing) {
        await capture.screenshot(`composition-${mobile ? "phone" : "desktop"}`, {
          caption: "Composition confirmation leaves Create Task open with the entered text.",
        });
      }
    }
    const created = waitForHttp(page, "POST", /^\/api\/v1\/tasks$/);
    if (!signal) {
      await (await phoneTaskCreationAction(dialog)).tap();
    } else if (mobile) {
      // Android ProseMirror absorbs keyCode13 before the host hook. A synthetic
      // ordinary chord with no legacy code reaches the same host submit wiring.
      await editor.dispatchEvent("keydown", {
        key: "Enter",
        code: "Enter",
        ctrlKey: signal.ctrlKey,
        metaKey: signal.metaKey,
        bubbles: true,
        cancelable: true,
      });
    } else {
      await editor.press(signal.isComposing ? "Control+Enter" : "Meta+Enter");
    }
    const response = await created;
    expect(response.ok()).toBe(true);
    taskId = (await response.json()).id;
    expect(requests).toHaveLength(1);
    expect(requests[0].postDataJSON()).toMatchObject({ title, description: prompt });
    await expect(dialog).not.toBeVisible();
    await page.reload();
    const { tasks } = await api.listTasks(workspaceId);
    expect(tasks.filter((task) => task.title === title)).toEqual([
      expect.objectContaining({ id: taskId, title }),
    ]);
    await page.goto(`/t/${taskId}`);
    await expect(
      page.getByTestId(mobile ? "mobile-task-picker-trigger" : "task-topbar-title"),
    ).toContainText(title);
  } finally {
    page.removeListener("request", observeCreate);
    // Also clean an unexpected RED creation that completed before its assertion.
    const { tasks } = await api.listTasks(workspaceId);
    for (const task of tasks.filter((item) => item.title === title)) {
      await api.deleteTask(task.id);
    }
  }
}

async function assertDialogWithinViewport(dialog: Locator, page: Page) {
  const [dialogBox, viewport] = await Promise.all([
    dialog.boundingBox(),
    page.evaluate(() => ({ width: window.innerWidth, height: window.innerHeight })),
  ]);
  expect(dialogBox).not.toBeNull();
  if (!dialogBox) return;
  expect(dialogBox.x).toBeGreaterThanOrEqual(0);
  expect(dialogBox.x + dialogBox.width).toBeLessThanOrEqual(viewport.width);
  expect(dialogBox.y).toBeGreaterThanOrEqual(0);
  expect(dialogBox.y + dialogBox.height).toBeLessThanOrEqual(viewport.height);
}

export async function verifyResponsiveTaskCreateLayout({
  page,
  api,
  workspaceId,
  capture,
  testInfo,
}: ResponsiveFlowArgs) {
  const title = `Responsive phone draft ${Date.now()}`;
  const prompt = "Draft survives phone and desktop widths";
  const viewportWidths = [360, 639, 640, 767, 768, 1280];
  await page.setViewportSize({ width: 360, height: 900 });
  await page.goto("/");
  await expect(page.getByTestId("kanban-board")).toBeVisible();
  const opener = page.getByTestId("mobile-fab");
  await expect(opener).toBeVisible();
  await opener.click();
  const dialog = page.getByTestId("create-task-dialog");
  await expect(dialog).toBeVisible();
  await dialog.getByTestId("task-title-input").fill(title);
  await dialog.getByTestId("task-description-input").fill(prompt);

  for (const width of viewportWidths) {
    await page.setViewportSize({ width, height: 900 });
    await expect(dialog, `Create Task stays open at ${width}px`).toBeVisible();
    await settleTaskCreateDialog(dialog);
    await expect(dialog.getByTestId("task-title-input")).toHaveValue(title);
    await expect(dialog.getByTestId("task-description-input")).toContainText(prompt);
    await assertDialogWithinViewport(dialog, page);
    const measurements = await dialog.evaluate((root) => {
      const rect = (element: Element | null) => {
        if (!(element instanceof HTMLElement)) return null;
        const { x, y, width, height, bottom, right } = element.getBoundingClientRect();
        return { x, y, width, height, bottom, right };
      };
      return {
        viewport: { width: window.innerWidth, height: window.innerHeight },
        dialog: rect(root),
        footer: rect(root.querySelector('[data-testid="task-create-dialog-footer"]')),
        cancel: rect(root.querySelector('[data-testid="submit-cancel"]')),
        phoneCreate: rect(
          root.querySelector('[data-testid="mobile-create-without-agent"]') ??
            root.querySelector('form button[type="submit"]'),
        ),
        desktopCreate: rect(
          root.querySelector('[data-testid="submit-start-agent"]') ??
            root.querySelector('form button[type="submit"]'),
        ),
        pageWidth: document.documentElement.scrollWidth,
        finePointer: window.matchMedia("(pointer: fine)").matches,
      };
    });
    await testInfo.attach(`task-create-${width}-geometry`, {
      body: JSON.stringify(measurements, null, 2),
      contentType: "application/json",
    });
    await expect(dialog.getByTestId("submit-cancel")).toBeVisible();
    expect(measurements.dialog).not.toBeNull();
    expect(measurements.footer).not.toBeNull();
    expect(measurements.cancel).not.toBeNull();
    expect(measurements.pageWidth).toBeLessThanOrEqual(width + 1);
    if (!measurements.dialog || !measurements.footer || !measurements.cancel) continue;
    expect(measurements.footer.bottom).toBeLessThanOrEqual(measurements.dialog.bottom);

    if (width < 768) {
      expect(measurements.dialog.x).toBe(0);
      expect(measurements.dialog.width).toBe(width);
      expect(measurements.dialog.height).toBe(900);
      expect(measurements.cancel.height).toBeGreaterThanOrEqual(44);
      expect(measurements.cancel.bottom).toBeLessThanOrEqual(measurements.footer.bottom);
      expect(measurements.phoneCreate).not.toBeNull();
      if (measurements.phoneCreate) {
        expect(measurements.phoneCreate.width).toBeGreaterThanOrEqual(44);
        expect(measurements.phoneCreate.height).toBeGreaterThanOrEqual(44);
        expect(measurements.phoneCreate.bottom).toBeLessThanOrEqual(measurements.footer.bottom);
      }
      if (width === 360) expect(measurements.finePointer).toBe(true);
    } else {
      expect(measurements.dialog.x + measurements.dialog.width / 2).toBeCloseTo(width / 2, 0);
      expect(measurements.dialog.width).toBeLessThanOrEqual(Math.min(900, width - 32));
      await expect(dialog.locator('form button[type="submit"]')).toBeVisible();
      await expect(dialog.getByTestId("mobile-create-without-agent")).toBeHidden();
    }

    if ([360, 767, 768, 1280].includes(width)) {
      await capture.screenshot(`task-create-responsive-${width}`, {
        caption: `Create Task draft retained at a ${width}px viewport.`,
      });
    }

    if (width === 1280) {
      const submitWrapper = dialog.getByTestId("submit-start-agent-wrapper");
      await submitWrapper.hover();
      const tooltipId = await submitWrapper.getAttribute("aria-describedby");
      expect(tooltipId).toBeTruthy();
      const submitTooltip = page.locator(`[id="${tooltipId}"]`);
      await expect(submitTooltip.locator('[data-slot="kbd-group"]')).toHaveCount(1);
      await capture.screenshot("task-create-desktop-shortcut", {
        caption: "Desktop Create Task keeps its Ctrl+Enter shortcut tooltip.",
      });
      await page.mouse.move(0, 0);
      await expect(submitTooltip).toBeHidden();
    }
  }

  await page.setViewportSize({ width: 360, height: 900 });
  await expect(dialog.getByTestId("task-title-input")).toHaveValue(title);
  await expect(dialog.getByTestId("task-description-input")).toContainText(prompt);
  await dialog.getByTestId("submit-cancel").click();
  await expect(dialog).not.toBeVisible();
  const { tasks } = await api.listTasks(workspaceId);
  expect(tasks.some((task) => task.title === title)).toBe(false);
}
