import { test, expect } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import {
  expectCompositorGridMotion,
  expectReducedStatusMotion,
} from "../../helpers/animation-assertions";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { SessionPage } from "../../pages/session-page";
import {
  sendQuickChatMessage,
  startQuickChatFromSetup,
  waitForSessionSettled,
  waitForSessionSettledBaseline,
} from "./quick-chat-helpers";

type SimulatedViewportWindow = Window & {
  __quickChatOriginalViewport?: {
    height?: PropertyDescriptor;
    offsetTop?: PropertyDescriptor;
  };
};

async function setKeyboardViewport(page: import("@playwright/test").Page, height: number) {
  await page.evaluate((viewportHeight) => {
    const viewport = window.visualViewport;
    if (!viewport) throw new Error("visualViewport is unavailable");
    const testWindow = window as SimulatedViewportWindow;
    testWindow.__quickChatOriginalViewport ??= {
      height: Object.getOwnPropertyDescriptor(viewport, "height"),
      offsetTop: Object.getOwnPropertyDescriptor(viewport, "offsetTop"),
    };
    Object.defineProperties(viewport, {
      height: { configurable: true, value: viewportHeight },
      offsetTop: { configurable: true, value: 0 },
    });
    viewport.dispatchEvent(new Event("resize"));
    viewport.dispatchEvent(new Event("scroll"));
    window.dispatchEvent(new Event("resize"));
  }, height);
}

async function restoreKeyboardViewport(page: import("@playwright/test").Page) {
  await page.evaluate(() => {
    const viewport = window.visualViewport;
    if (!viewport) return;
    const testWindow = window as SimulatedViewportWindow;
    const original = testWindow.__quickChatOriginalViewport;
    for (const property of ["height", "offsetTop"] as const) {
      const descriptor = original?.[property];
      if (descriptor) Object.defineProperty(viewport, property, descriptor);
      else Reflect.deleteProperty(viewport, property);
    }
    delete testWindow.__quickChatOriginalViewport;
    viewport.dispatchEvent(new Event("resize"));
    viewport.dispatchEvent(new Event("scroll"));
    window.dispatchEvent(new Event("resize"));
  });
}

test.describe("quick chat activity indicators", () => {
  test("shows the mobile header running and finished states through touch", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const ws = watchWs(testPage);
    await testPage.setViewportSize({ width: 669, height: 727 });
    await testPage.goto("/");
    await testPage.getByTestId("app-nav-trigger").tap();
    const menu = testPage.getByTestId("app-nav-sheet");
    await expect(menu).toBeVisible();
    await waitForFiniteAnimations(menu);
    await testPage.getByTestId("mobile-quick-chat-button").tap();
    const dialog = testPage.getByRole("dialog", { name: "Quick Chat" });
    const created = testPage.waitForResponse(
      (response) =>
        response.url().includes("/quick-chat") && response.request().method() === "POST",
    );
    await startQuickChatFromSetup(dialog, testPage);
    await expect(
      testPage.getByRole("status", { name: /Agent is (starting|running)/ }),
    ).not.toBeVisible();
    const { session_id: sessionId, task_id: taskId } = (await (await created).json()) as {
      session_id: string;
      task_id: string;
    };
    const tab = dialog.getByTestId("quick-chat-tab");
    const button = testPage.getByTestId("app-nav-trigger");
    const indicator = button.getByTestId("quick-chat-activity-indicator");

    await expect(tab).toHaveCount(1);
    await waitForSessionSettledBaseline(apiClient, taskId, sessionId);
    const completed = ws.waitForEvent("session.turn.completed", {
      where: (payload) => payload.session_id === sessionId,
    });
    const settled = waitForSessionSettled(ws, sessionId);
    await setKeyboardViewport(testPage, 415);
    try {
      await expect.poll(() => testPage.evaluate(() => window.visualViewport?.height)).toBe(415);
      await expect
        .poll(() =>
          dialog.evaluate((element) => {
            const viewport = window.visualViewport;
            const composer = element.querySelector<HTMLElement>('[data-testid="chat-input-area"]');
            const send = element.querySelector<HTMLElement>(
              '[data-testid="submit-message-button"]',
            );
            if (!viewport || !composer || !send) return false;
            const visibleBottom = viewport.offsetTop + viewport.height;
            return (
              element.getBoundingClientRect().top >= viewport.offsetTop &&
              element.getBoundingClientRect().bottom <= visibleBottom &&
              composer.getBoundingClientRect().bottom <= visibleBottom &&
              send.getBoundingClientRect().bottom <= visibleBottom &&
              getComputedStyle(element).translate === "none"
            );
          }),
        )
        .toBe(true);
      await prCapture.screenshot("mobile-quick-chat-keyboard", {
        caption:
          "Tablet-width Quick Chat keeps its editor and Send inside the visible keyboard area.",
      });
      await sendQuickChatMessage(dialog, testPage, "/slow 8s");
    } finally {
      await restoreKeyboardViewport(testPage);
    }
    const gridStatus = tab.getByRole("status");
    await expect(gridStatus).toBeVisible();
    await expectCompositorGridMotion(gridStatus);
    await expectReducedStatusMotion(testPage);
    await expectCompositorGridMotion(gridStatus);
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).toBe(true);

    await testPage.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(indicator).toHaveAttribute("data-state", "running");

    await Promise.all([completed, settled]);
    await expect(indicator).toHaveAttribute("data-state", "finished");

    await button.tap();
    await expect(menu).toBeVisible();
    await waitForFiniteAnimations(menu);
    await testPage.getByTestId("mobile-quick-chat-button").tap();
    await expect(menu).toBeHidden();
    await expect(indicator).toHaveCount(0);
    await expect(dialog).toBeVisible();
  });

  test("keeps the task-switcher entry in sync with the same activity state", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const ws = watchWs(testPage);
    const seeded = await apiClient.seedTask(seedData.workspaceId, "Mobile Quick Chat Activity", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    await testPage.goto(`/t/${seeded.task_id}`);
    await new SessionPage(testPage).waitForLoad();

    await testPage.getByTestId("mobile-task-picker-trigger").tap();
    const sheet = testPage.getByRole("dialog", { name: "Tasks" });
    const entry = sheet.getByTestId("mobile-sheet-quick-chat");
    await expect(entry.getByTestId("quick-chat-activity-indicator")).toHaveCount(0);

    const created = testPage.waitForResponse(
      (response) =>
        response.url().includes("/quick-chat") && response.request().method() === "POST",
    );
    await entry.tap();
    const dialog = testPage.getByRole("dialog", { name: "Quick Chat" });
    await startQuickChatFromSetup(dialog, testPage);
    const { session_id: sessionId, task_id: taskId } = (await (await created).json()) as {
      session_id: string;
      task_id: string;
    };
    await waitForSessionSettledBaseline(apiClient, taskId, sessionId);
    const completed = ws.waitForEvent("session.turn.completed", {
      where: (payload) => payload.session_id === sessionId,
    });
    const settled = waitForSessionSettled(ws, sessionId);
    await sendQuickChatMessage(dialog, testPage, "/slow 8s");
    await expect(dialog.getByTestId("quick-chat-tab").getByRole("status")).toBeVisible();
    await dialog.getByTestId("quick-chat-close").tap();

    await testPage.getByTestId("mobile-task-picker-trigger").tap();
    const openEntry = testPage
      .getByRole("dialog", { name: "Tasks" })
      .getByTestId("mobile-sheet-quick-chat");
    await expect(openEntry.getByTestId("quick-chat-activity-indicator")).toHaveAttribute(
      "data-state",
      "running",
    );
    await testPage.keyboard.press("Escape");

    await Promise.all([completed, settled]);
    await testPage.getByTestId("mobile-task-picker-trigger").tap();
    const finishedEntry = testPage
      .getByRole("dialog", { name: "Tasks" })
      .getByTestId("mobile-sheet-quick-chat");
    await expect(finishedEntry.getByTestId("quick-chat-activity-indicator")).toHaveAttribute(
      "data-state",
      "finished",
    );
  });
});
