import { expect, test } from "../../fixtures/test-base";
import {
  assertComposerFocusAfterSend,
  assertMobileComposerGeometry,
} from "./composer-focus-after-send-helpers";
import { openConversationUsageTask } from "./conversation-usage-helpers";
import { setContextWindowFixture } from "./context-window-source-helpers";

type TestWindow = Window & {
  __originalVisualViewportProperties?: {
    height?: PropertyDescriptor;
    offsetTop?: PropertyDescriptor;
  };
};

async function setSimulatedVisualViewport(
  page: import("@playwright/test").Page,
  top: number,
  height: number,
) {
  await page.evaluate(
    ({ viewportTop, viewportHeight }) => {
      const viewport = window.visualViewport;
      if (!viewport) throw new Error("visualViewport is unavailable");
      const testWindow = window as TestWindow;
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

async function restoreVisualViewport(page: import("@playwright/test").Page) {
  await page.evaluate(() => {
    const viewport = window.visualViewport;
    if (!viewport) return;
    const testWindow = window as TestWindow;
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

// The mobile Playwright project uses touch input and only matches mobile-named
// specs. Keep this regression on the real tap path, not only desktop click.
test.describe("Mobile composer focus after send", () => {
  test.describe.configure({ retries: 0 });

  // @covers AC-UI-COMPOSER-SEND-A11Y-001.1, AC-UI-COMPOSER-SEND-A11Y-001.2, AC-UI-MOBILE-TASK-LAYOUT-001.2
  test("fits usage and Send around a multiline draft across consecutive touch sends", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const { session, sessionId } = await openConversationUsageTask(
      testPage,
      apiClient,
      seedData,
      "Mobile composer focus after send",
    );
    await testPage.setViewportSize({ width: 393, height: 727 });
    await setContextWindowFixture(testPage, sessionId, {
      size: 258_400,
      used: 54_100,
      remaining: 204_300,
      efficiency: 21,
      compactionCount: 2,
      source: "acp",
    });
    const usageTrigger = session.chatStatusBar().getByTestId("conversation-usage-trigger");
    await expect(usageTrigger).toBeVisible();
    await usageTrigger.tap();
    const usageDrawer = testPage.getByTestId("conversation-usage-drawer");
    await expect(usageDrawer).toContainText("1,200");
    await expect(usageDrawer).toContainText("Estimated cost");
    await usageDrawer.getByRole("button", { name: "Close" }).first().tap();

    const toolbar = session.activeChat().getByTestId("mobile-chat-input-toolbar");
    const usage = toolbar.locator('button[aria-label^="Context window:"]');
    await expect(usage).toBeVisible();
    const firstMessage = "first message line one\nfirst message line two";
    const startingViewport = testPage.viewportSize() ?? { width: 393, height: 727 };
    let visualViewportSimulated = false;
    try {
      await assertComposerFocusAfterSend(
        session,
        testPage,
        async () => {
          const send = session.activeChat().getByRole("button", { name: "Send", exact: true });
          await expect(send).toBeVisible();
          await prCapture.screenshot("mobile-send", {
            caption: "Phone task chat with a multiline draft and Send visible after usage appears.",
          });
          await send.tap();
        },
        {
          firstMessage,
          prepareFirstDraft: async (editor) => {
            await editor.fill(firstMessage);
            await expect
              .poll(() =>
                editor.evaluate((element) =>
                  (element as HTMLElement).innerText
                    .split(/\r?\n/)
                    .map((line) => line.trim())
                    .filter(Boolean),
                ),
              )
              .toEqual(["first message line one", "first message line two"]);
            await editor.tap();
            await expect(editor).toBeFocused();
            await setSimulatedVisualViewport(testPage, 0, 415);
            visualViewportSimulated = true;
            await expect
              .poll(() => testPage.evaluate(() => window.visualViewport?.height))
              .toBe(415);
            await assertMobileComposerGeometry(session, test.info(), "keyboard-overlay");
            await prCapture.screenshot("mobile-composer-keyboard-overlay", {
              caption:
                "Phone task chat with usage controls and a multiline draft above a simulated keyboard.",
            });
          },
          afterFirstSend: async (editor) => {
            await restoreVisualViewport(testPage);
            visualViewportSimulated = false;
            await expect
              .poll(() => testPage.evaluate(() => window.visualViewport?.height))
              .toBe(startingViewport.height);
            await expect(editor).toBeFocused();
            await assertMobileComposerGeometry(session, test.info(), "keyboard-dismissed", false);

            await testPage.setViewportSize({ width: 393, height: 420 });
            await assertMobileComposerGeometry(session, test.info(), "layout-resized", false);
            await testPage.setViewportSize(startingViewport);
            await expect(editor).toBeFocused();
            await assertMobileComposerGeometry(session, test.info(), "layout-restored", false);
            await prCapture.screenshot("mobile-composer-restored", {
              caption:
                "Phone task chat after keyboard dismissal and viewport recovery with the composer focused.",
            });
          },
        },
      );
    } finally {
      if (visualViewportSimulated) await restoreVisualViewport(testPage);
    }
  });
});
