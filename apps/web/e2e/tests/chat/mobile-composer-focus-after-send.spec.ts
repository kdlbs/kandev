import { expect, test } from "../../fixtures/test-base";
import type { Locator, Page, TestInfo } from "@playwright/test";
import type { SessionPage } from "../../pages/session-page";
import { waitForHttp } from "../../helpers/causal-waits";
import {
  assertCurrentLatestResponseVisibleAboveComposer,
  assertLatestResponseReachableAboveComposer,
  assertLatestResponseVisibleAboveComposer,
  assertComposerFocusAfterSend,
  assertMobileComposerGeometry,
  assertTranscriptScrollStable,
} from "./composer-focus-after-send-helpers";
import { openConversationUsageTask } from "./conversation-usage-helpers";
import { setContextWindowFixture } from "./context-window-source-helpers";
import { stabilizeTranscriptLayout, waitForTranscriptEnd } from "./reading-stability-helpers";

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

async function assertLatestResponseViewport(
  session: SessionPage,
  page: Page,
  testInfo: TestInfo,
  options: { responseText: string; state: string; oversized: boolean },
) {
  const chat = session.activeChat();
  const response = chat.locator("[data-agent-message-body][data-message-id]").filter({
    hasText: options.responseText,
  });
  const responseHeight = await response.evaluate(
    (element) => element.getBoundingClientRect().height,
  );
  const transcriptHeight = await chat
    .locator(".chat-message-list")
    .evaluate((element) => element.clientHeight);
  if (!options.oversized && responseHeight <= transcriptHeight) {
    await assertLatestResponseVisibleAboveComposer(
      session,
      page,
      testInfo,
      options.responseText,
      options.state,
    );
    return;
  }
  await assertLatestResponseReachableAboveComposer(
    session,
    page,
    testInfo,
    options.responseText,
    options.state,
  );
  await assertTranscriptScrollStable(session, page, testInfo, options.state, true);
}

async function expectEditorDraft(editor: import("@playwright/test").Locator, draft: string) {
  await expect
    .poll(() =>
      editor.evaluate((element) =>
        (element as HTMLElement).innerText
          .split(/\r?\n/)
          .map((line) => line.trim())
          .filter(Boolean),
      ),
    )
    .toEqual(draft.split("\n"));
}

async function assertPannedKeyboardViewport(
  context: {
    session: SessionPage;
    page: Page;
    testInfo: TestInfo;
    transcript: Locator;
    editor: Locator;
    draft: string;
    responseText: string;
  },
  viewportTop: number,
  state: string,
) {
  await setSimulatedVisualViewport(context.page, viewportTop, 350);
  await stabilizeTranscriptLayout(context.page, context.transcript, 1200);
  await expect
    .poll(() => context.page.evaluate(() => window.visualViewport?.offsetTop))
    .toBe(viewportTop);
  await expect.poll(() => context.page.evaluate(() => window.innerWidth)).toBe(393);
  await expect.poll(() => context.page.evaluate(() => window.visualViewport?.height)).toBe(350);
  await expect(context.editor).toBeFocused();
  await expectEditorDraft(context.editor, context.draft);
  await assertMobileComposerGeometry(context.session, context.testInfo, state, true);
  await assertLatestResponseVisibleAboveComposer(
    context.session,
    context.page,
    context.testInfo,
    context.responseText,
    state,
  );
}

async function replaceEditorDraft(
  page: import("@playwright/test").Page,
  editor: import("@playwright/test").Locator,
  draft: string,
) {
  await editor.press("Control+A");
  await editor.press("Backspace");
  await page.keyboard.type(draft);
  await expectEditorDraft(editor, draft);
}

// The mobile Playwright project uses touch input and only matches mobile-named
// specs. Keep this regression on the real tap path, not only desktop click.
test.describe("Mobile composer focus after send", () => {
  test.describe.configure({ retries: 0 });

  // @covers AC-UI-MOBILE-TASK-LAYOUT-001.2
  test("keeps the transcript and composer reachable across phone keyboard viewports", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 360, height: 727 });
    const { taskId, session, sessionId } = await openConversationUsageTask(
      testPage,
      apiClient,
      seedData,
      "Mobile composer focus after send",
      {
        beforeNavigate: (sessionId, watcher) =>
          watcher.waitForResponse("message.list", {
            requestWhere: (payload) => payload.session_id === sessionId,
          }),
      },
    );
    await testPage.setViewportSize({ width: 393, height: 727 });
    // Explicit line breaks keep the response height independent of installed fonts.
    const latestResponseText = "The build passed.";
    await apiClient.seedAgentMessages(sessionId, 24, "MOBILE_COMPOSER_HISTORY");
    await apiClient.seedSessionMessage(sessionId, {
      type: "message",
      content: [
        latestResponseText,
        "Review the changes in staging.",
        "Check the files before approval.",
        "Confirm that the preview opens.",
        "Check the results on a phone.",
        "Share any issues before release.",
      ].join("  \n"),
    });
    await testPage.reload();
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    const transcript = session.activeChat().locator(".chat-message-list");
    await expect
      .poll(() =>
        transcript.evaluate(
          (element) => element.scrollHeight - element.scrollTop - element.clientHeight,
        ),
      )
      .toBeLessThan(10);
    await assertLatestResponseVisibleAboveComposer(
      session,
      testPage,
      test.info(),
      latestResponseText,
      "layout-restored",
    );
    await setContextWindowFixture(testPage, sessionId, {
      size: 258_400,
      used: 54_100,
      remaining: 204_300,
      efficiency: 21,
      compactionCount: 2,
      source: "acp",
    });
    await testPage.getByTestId("app-nav-trigger").tap();
    const usageTrigger = testPage
      .getByTestId("app-nav-sheet")
      .getByTestId("conversation-usage-trigger");
    await expect(usageTrigger).toBeVisible();
    const usageDetailResponse = waitForHttp(
      testPage,
      "GET",
      new RegExp(`/api/v1/tasks/${taskId}/sessions/${sessionId}/usage/turns/[^/]+$`),
    );
    await usageTrigger.tap();
    const usageDrawer = testPage.getByTestId("conversation-usage-drawer");
    await usageDetailResponse;
    await expect(usageDrawer).toContainText("1,200");
    await expect(usageDrawer).toContainText("Estimated cost");
    await usageDrawer.getByRole("button", { name: "Close" }).first().tap();
    await expect(usageDrawer).toBeHidden();

    const toolbar = session.activeChat().getByTestId("mobile-chat-input-toolbar");
    const usage = toolbar.locator('button[aria-label^="Context window:"]');
    await expect(usage).toBeVisible();
    await assertLatestResponseVisibleAboveComposer(
      session,
      testPage,
      test.info(),
      latestResponseText,
      "usage-before-keyboard",
    );
    const firstMessage = "first message line one\nfirst message line two";
    const expandedMessage = [
      "keyboard draft line one",
      "keyboard draft line two",
      "keyboard draft line three",
      "keyboard draft line four",
      "keyboard draft line five",
    ].join("\n");
    const startingViewport = testPage.viewportSize() ?? { width: 393, height: 727 };
    let visualViewportSimulated = false;
    const editor = session.activeChat().locator(".tiptap.ProseMirror:visible");
    const prepareKeyboardLayout = async () => {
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
      await testPage.setViewportSize({ width: 360, height: startingViewport.height });
      await stabilizeTranscriptLayout(testPage, transcript, 500);
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "before-keyboard-narrow",
      );
      await setSimulatedVisualViewport(testPage, 0, 350);
      visualViewportSimulated = true;
      await stabilizeTranscriptLayout(testPage, transcript, 1200);
      await expect(editor).toBeFocused();
      await expectEditorDraft(editor, firstMessage);
      await assertMobileComposerGeometry(
        session,
        test.info(),
        "keyboard-direct-open-350-narrow",
        true,
      );
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "keyboard-direct-open-350-narrow",
      );
      await assertTranscriptScrollStable(
        session,
        testPage,
        test.info(),
        "keyboard-direct-open-350-narrow",
      );
      await prCapture.screenshot("mobile-composer-direct-open-350-narrow", {
        caption:
          "A focused two-line draft, complete Send row, and latest response remain reachable when the phone keyboard opens directly to 350px.",
      });

      await setSimulatedVisualViewport(testPage, 0, 415);
      await stabilizeTranscriptLayout(testPage, transcript, 1200);
      for (const height of [390, 375, 350, 340, 330]) {
        await setSimulatedVisualViewport(testPage, 0, height);
        await stabilizeTranscriptLayout(testPage, transcript, 1200);
        await expect(editor).toBeFocused();
        await expectEditorDraft(editor, firstMessage);
        await assertMobileComposerGeometry(
          session,
          test.info(),
          `keyboard-resize-${height}-narrow`,
          true,
        );
        await assertLatestResponseViewport(session, testPage, test.info(), {
          responseText: latestResponseText,
          state: `keyboard-resize-${height}-narrow`,
          oversized: height === 330,
        });
      }
      await setSimulatedVisualViewport(testPage, 0, 415);
      await stabilizeTranscriptLayout(testPage, transcript, 1200);
      await restoreVisualViewport(testPage);
      visualViewportSimulated = false;
      await stabilizeTranscriptLayout(testPage, transcript, 500);
      await expect(editor).toBeFocused();
      await expectEditorDraft(editor, firstMessage);

      await testPage.setViewportSize({ width: 393, height: startingViewport.height });
      await stabilizeTranscriptLayout(testPage, transcript, 500);
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "two-lines-before-keyboard-wide",
      );
      await setSimulatedVisualViewport(testPage, 0, 415);
      visualViewportSimulated = true;
      await expect.poll(() => testPage.evaluate(() => window.visualViewport?.height)).toBe(415);
      await stabilizeTranscriptLayout(testPage, transcript, 1200);
      await expect(editor).toBeFocused();
      await expectEditorDraft(editor, firstMessage);
      await assertMobileComposerGeometry(
        session,
        test.info(),
        "two-lines-keyboard-open-wide",
        true,
      );
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "two-lines-keyboard-open-wide",
      );
      await prCapture.screenshot("mobile-composer-two-lines-keyboard-open-wide", {
        caption:
          "A focused two-line draft at 393px keeps the latest response visible when the keyboard opens directly to 415px.",
      });
      for (const height of [390, 375, 350, 340, 330]) {
        await setSimulatedVisualViewport(testPage, 0, height);
        await stabilizeTranscriptLayout(testPage, transcript, 1200);
        await expect(editor).toBeFocused();
        await expectEditorDraft(editor, firstMessage);
        await assertMobileComposerGeometry(
          session,
          test.info(),
          `keyboard-short-height-${height}-wide`,
          true,
        );
        await assertLatestResponseViewport(session, testPage, test.info(), {
          responseText: latestResponseText,
          state: `keyboard-short-height-${height}-wide`,
          oversized: height === 330,
        });
        if (height === 350 || height === 330) {
          await prCapture.screenshot(`mobile-composer-short-height-${height}-wide`, {
            caption: `The latest response and full Send button remain available at a ${height}px keyboard viewport.`,
          });
        }
      }
      await setSimulatedVisualViewport(testPage, 0, 415);
      await stabilizeTranscriptLayout(testPage, transcript, 500);
      await restoreVisualViewport(testPage);
      visualViewportSimulated = false;
      await stabilizeTranscriptLayout(testPage, transcript, 500);

      await editor.fill(expandedMessage);
      await expectEditorDraft(editor, expandedMessage);
      await stabilizeTranscriptLayout(testPage, transcript, 500);
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "five-lines-before-keyboard",
      );
      await setSimulatedVisualViewport(testPage, 0, 415);
      visualViewportSimulated = true;
      await expect.poll(() => testPage.evaluate(() => window.visualViewport?.height)).toBe(415);
      await expect(editor).toBeFocused();
      await stabilizeTranscriptLayout(testPage, transcript, 1200);
      await assertMobileComposerGeometry(
        session,
        test.info(),
        "five-lines-before-keyboard-settled",
        true,
        true,
      );
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "five-lines-before-keyboard-settled",
      );
      await prCapture.screenshot("mobile-composer-five-lines-before-keyboard", {
        caption:
          "Latest response remains readable above the phone composer when a five-line draft is already present before the keyboard opens.",
      });
      for (const height of [390, 375, 350, 340, 330]) {
        await setSimulatedVisualViewport(testPage, 0, height);
        await stabilizeTranscriptLayout(testPage, transcript, 1200);
        await expect(editor).toBeFocused();
        await expectEditorDraft(editor, expandedMessage);
        await assertMobileComposerGeometry(
          session,
          test.info(),
          `keyboard-resize-${height}-wide`,
          true,
          { requireEditorScroll: true },
        );
        await assertLatestResponseViewport(session, testPage, test.info(), {
          responseText: latestResponseText,
          state: `five-line-keyboard-resize-${height}-wide`,
          oversized: height === 330,
        });
      }
      await setSimulatedVisualViewport(testPage, 0, 415);
      await stabilizeTranscriptLayout(testPage, transcript, 1200);
      await expect(editor).toBeFocused();
      await expectEditorDraft(editor, expandedMessage);
      await replaceEditorDraft(testPage, editor, firstMessage);
      await expect.poll(() => testPage.evaluate(() => window.visualViewport?.height)).toBe(415);
      await expect(editor).toBeFocused();
      await testPage.setViewportSize({ width: 360, height: startingViewport.height });
      await stabilizeTranscriptLayout(testPage, transcript, 1200);
      await expect(editor).toBeFocused();
      await expectEditorDraft(editor, firstMessage);
      await assertMobileComposerGeometry(session, test.info(), "keyboard-two-line-narrow", true);
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "keyboard-two-line-narrow",
      );
      await prCapture.screenshot("mobile-composer-two-line-narrow", {
        caption:
          "Latest response and the focused two-line draft remain visible at 360px while the phone keyboard is open.",
      });

      await testPage.setViewportSize({ width: 393, height: startingViewport.height });
      await stabilizeTranscriptLayout(testPage, transcript, 1200);
      await editor.press("Control+End");
      const incrementallyGrownDraft = firstMessage.split("\n");
      for (const line of expandedMessage.split("\n").slice(2)) {
        await editor.press("Shift+Enter");
        await testPage.keyboard.type(line);
        incrementallyGrownDraft.push(line);
        await expect(editor).toBeFocused();
        await expectEditorDraft(editor, incrementallyGrownDraft.join("\n"));
        await stabilizeTranscriptLayout(testPage, transcript, 120);
        const state = `keyboard-growth-${incrementallyGrownDraft.length}-lines`;
        await assertMobileComposerGeometry(
          session,
          test.info(),
          state,
          true,
          incrementallyGrownDraft.length === 5,
        );
        await assertLatestResponseVisibleAboveComposer(
          session,
          testPage,
          test.info(),
          latestResponseText,
          state,
        );
        if (incrementallyGrownDraft.length === 5) {
          await prCapture.screenshot("mobile-composer-five-line-keyboard-growth", {
            caption:
              "Latest response remains readable while a focused phone composer grows from two to five lines.",
          });
        }
      }
      await stabilizeTranscriptLayout(testPage, transcript, 1200);
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "keyboard-five-line-growth-settled",
      );
      await replaceEditorDraft(testPage, editor, firstMessage);
      await stabilizeTranscriptLayout(testPage, transcript, 1200);
      await expect(editor).toBeFocused();
      await assertMobileComposerGeometry(
        session,
        test.info(),
        "keyboard-growth-recovered-two-lines",
        true,
      );
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "keyboard-growth-recovered-two-lines",
      );
      await prCapture.screenshot("mobile-composer-growth-recovered-two-lines", {
        caption:
          "The latest response remains aligned inside the transcript after reducing a five-line draft to two lines.",
      });
      await replaceEditorDraft(testPage, editor, expandedMessage);
      await stabilizeTranscriptLayout(testPage, transcript, 1200);
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "keyboard-five-line-growth",
      );
      await expect(editor).toBeFocused();
      for (const width of [360, 375, 390, 393]) {
        await testPage.setViewportSize({ width, height: startingViewport.height });
        await stabilizeTranscriptLayout(testPage, transcript, 500);
        await expect(editor).toBeFocused();
        await expectEditorDraft(editor, expandedMessage);
        await assertLatestResponseVisibleAboveComposer(
          session,
          testPage,
          test.info(),
          latestResponseText,
          `keyboard-width-${width}`,
        );
      }
      await expect.poll(() => testPage.evaluate(() => window.innerWidth)).toBe(393);
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "keyboard-overlay",
      );
      await assertMobileComposerGeometry(session, test.info(), "keyboard-overlay", true);
      await prCapture.screenshot("mobile-composer-keyboard-overlay", {
        caption:
          "Phone task chat keeps the latest response and usage controls above a simulated keyboard while editing.",
      });
      await setSimulatedVisualViewport(testPage, 0, 500);
      await expect.poll(() => testPage.evaluate(() => window.visualViewport?.height)).toBe(500);
      await expect(editor).toBeFocused();
      await expectEditorDraft(editor, expandedMessage);
      await stabilizeTranscriptLayout(testPage, transcript, 500);
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "keyboard-resized",
      );
      await assertMobileComposerGeometry(session, test.info(), "keyboard-resized", true);
      await prCapture.screenshot("mobile-composer-keyboard-resized", {
        caption:
          "Phone task chat keeps the latest response above the composer after a keyboard viewport resize.",
      });
      await setSimulatedVisualViewport(testPage, 0, 415);
      await expect.poll(() => testPage.evaluate(() => window.visualViewport?.height)).toBe(415);
      await expect(editor).toBeFocused();
      await expectEditorDraft(editor, expandedMessage);
      await stabilizeTranscriptLayout(testPage, transcript, 500);
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "keyboard-restored",
      );
      await restoreVisualViewport(testPage);
      visualViewportSimulated = false;
      await expect
        .poll(() => testPage.evaluate(() => window.visualViewport?.height))
        .toBe(startingViewport.height);
      await expect(editor).toBeFocused();
      await expectEditorDraft(editor, expandedMessage);
      await stabilizeTranscriptLayout(testPage, transcript, 500);
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "keyboard-dismissed-before-send",
      );
      await prCapture.screenshot("mobile-composer-dismissed-response", {
        caption:
          "Latest chat response remains visible and reachable after dismissing the phone keyboard.",
      });
      await setSimulatedVisualViewport(testPage, 0, 415);
      visualViewportSimulated = true;
      await stabilizeTranscriptLayout(testPage, transcript, 1200);
      await expect(editor).toBeFocused();
      await expectEditorDraft(editor, expandedMessage);
      await assertMobileComposerGeometry(
        session,
        test.info(),
        "keyboard-reopened-ready-to-send",
        true,
        true,
      );
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "keyboard-reopened-ready-to-send",
      );
      const pannedViewportContext = {
        session,
        page: testPage,
        testInfo: test.info(),
        transcript,
        editor,
        draft: expandedMessage,
        responseText: latestResponseText,
      };
      await assertPannedKeyboardViewport(pannedViewportContext, 160, "keyboard-panned-160");
      await assertPannedKeyboardViewport(pannedViewportContext, 210, "keyboard-panned-210");
      await prCapture.screenshot("mobile-composer-keyboard-panned", {
        caption:
          "Latest response and focused composer remain visible when the keyboard pans the visual viewport down the page.",
      });
      await setSimulatedVisualViewport(testPage, 0, 415);
      await stabilizeTranscriptLayout(testPage, transcript, 1200);
      await expect(editor).toBeFocused();
      await expectEditorDraft(editor, expandedMessage);
      await assertMobileComposerGeometry(session, test.info(), "keyboard-pan-recovered", true);
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "keyboard-pan-recovered",
      );
      await prCapture.screenshot("mobile-composer-keyboard-pan-recovered", {
        caption:
          "The focused draft and latest response recover after the panned keyboard viewport returns to the top.",
      });
    };
    try {
      await prepareKeyboardLayout();
    } finally {
      if (visualViewportSimulated) await restoreVisualViewport(testPage);
    }
  });

  // @covers AC-UI-COMPOSER-SEND-A11Y-001.1, AC-UI-COMPOSER-SEND-A11Y-001.2, AC-UI-MOBILE-TASK-LAYOUT-001.2
  test("sends with the keyboard open, restores the response, and preserves consecutive messages", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await testPage.setViewportSize({ width: 393, height: 727 });
    const { session, sessionId } = await openConversationUsageTask(
      testPage,
      apiClient,
      seedData,
      "Mobile keyboard active send",
      {
        beforeNavigate: (sessionId, watcher) =>
          watcher.waitForResponse("message.list", {
            requestWhere: (payload) => payload.session_id === sessionId,
          }),
      },
    );
    const latestResponseText =
      "The build passed. You can now review the changes in the staging environment. Please check the updated list of files before you approve this revision.";
    await apiClient.seedAgentMessages(sessionId, 24, "MOBILE_ACTIVE_SEND_HISTORY");
    await apiClient.seedSessionMessage(sessionId, {
      type: "message",
      content: latestResponseText,
    });
    await testPage.reload();
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    const transcript = session.activeChat().locator(".chat-message-list");
    await expect
      .poll(() =>
        transcript.evaluate(
          (element) => element.scrollHeight - element.scrollTop - element.clientHeight,
        ),
      )
      .toBeLessThan(10);
    await assertLatestResponseVisibleAboveComposer(
      session,
      testPage,
      test.info(),
      latestResponseText,
      "active-send-before-keyboard",
    );
    await setContextWindowFixture(testPage, sessionId, {
      size: 258_400,
      used: 54_100,
      remaining: 204_300,
      efficiency: 21,
      compactionCount: 2,
      source: "acp",
    });
    const toolbar = session.activeChat().getByTestId("mobile-chat-input-toolbar");
    await expect(toolbar.locator('button[aria-label^="Context window:"]')).toBeVisible();

    const firstMessage =
      "keyboard active first message line one\nkeyboard active first message line two";
    let visualViewportSimulated = false;
    try {
      await assertComposerFocusAfterSend(
        session,
        testPage,
        async () => session.tapSubmitWhenReady(),
        {
          firstMessage,
          prepareFirstDraft: async (draftEditor) => {
            await draftEditor.fill(firstMessage);
            await draftEditor.tap();
            await expect(draftEditor).toBeFocused();
            await setSimulatedVisualViewport(testPage, 0, 415);
            visualViewportSimulated = true;
            await stabilizeTranscriptLayout(testPage, transcript, 1200);
            await expectEditorDraft(draftEditor, firstMessage);
          },
          submitFirstMessage: async () => {
            await expect.poll(() => testPage.evaluate(() => window.innerWidth)).toBe(393);
            await expect.poll(() => testPage.evaluate(() => window.innerHeight)).toBe(727);
            await expect
              .poll(() => testPage.evaluate(() => window.visualViewport?.height))
              .toBe(415);
            await expect
              .poll(() => testPage.evaluate(() => window.visualViewport?.offsetTop))
              .toBe(0);
            await assertMobileComposerGeometry(
              session,
              test.info(),
              "keyboard-active-ready-to-send",
              true,
            );
            await assertLatestResponseVisibleAboveComposer(
              session,
              testPage,
              test.info(),
              latestResponseText,
              "keyboard-active-ready-to-send",
            );
            await assertTranscriptScrollStable(
              session,
              testPage,
              test.info(),
              "keyboard-active-ready-to-send",
            );
            await expect(session.submitButton()).toHaveAttribute("aria-label", "Send");
            await session.tapSubmitWhenReady();
            await expect
              .poll(async () => {
                const { messages } = await apiClient.listSessionMessages(sessionId);
                return messages.filter((message) => message.content === firstMessage).length;
              })
              .toBe(1);
          },
          afterFirstSend: async (draftEditor) => {
            await expect
              .poll(() => testPage.evaluate(() => window.visualViewport?.height))
              .toBe(415);
            const longKeyboardResponse = [
              "The keyboard-active send completed and this is the latest response.",
              "The focused draft and Send control remain reachable while the phone keyboard is open.",
              "This response can exceed the transcript height without moving the scroll position.",
              "Its visible portion stays hit-testable while the remaining text is reachable by scrolling.",
              "After the keyboard closes, the complete response is visible again.",
            ].join("\n\n");
            await apiClient.seedSessionMessage(sessionId, {
              type: "message",
              content: longKeyboardResponse,
            });
            await expect(
              session.activeChat().locator("[data-agent-message-body][data-message-id]").last(),
            ).toContainText("The keyboard-active send completed");
            await stabilizeTranscriptLayout(testPage, transcript, 1200);
            await assertMobileComposerGeometry(
              session,
              test.info(),
              "keyboard-active-after-send",
              true,
              { requireCaret: false },
            );
            await assertCurrentLatestResponseVisibleAboveComposer(
              session,
              testPage,
              test.info(),
              "keyboard-active-after-send",
            );
            await assertTranscriptScrollStable(
              session,
              testPage,
              test.info(),
              "keyboard-active-after-send",
              true,
            );
            const latestResponse = session
              .activeChat()
              .locator("[data-agent-message-body][data-message-id]")
              .last();
            const responseTail = latestResponse.locator("p").last();
            await expect(responseTail).toContainText(
              "After the keyboard closes, the complete response is visible again.",
            );
            await transcript.hover();
            await testPage.mouse.wheel(0, 125);
            await stabilizeTranscriptLayout(testPage, transcript, 900);
            const afterFirstWheel = await transcript.evaluate((element) => element.scrollTop);
            await testPage.mouse.wheel(0, 100);
            await stabilizeTranscriptLayout(testPage, transcript, 900);
            const [tailBox, transcriptBox, composerBox, viewport, finalScroll] = await Promise.all([
              responseTail.boundingBox(),
              transcript.boundingBox(),
              session.activeChat().getByTestId("chat-input-area").boundingBox(),
              testPage.evaluate(() => ({
                top: window.visualViewport?.offsetTop ?? 0,
                bottom:
                  (window.visualViewport?.offsetTop ?? 0) +
                  (window.visualViewport?.height ?? window.innerHeight),
              })),
              transcript.evaluate((element) => ({
                top: element.scrollTop,
                end: element.scrollHeight - element.scrollTop - element.clientHeight,
              })),
            ]);
            expect(tailBox).not.toBeNull();
            expect(transcriptBox).not.toBeNull();
            expect(composerBox).not.toBeNull();
            if (!tailBox || !transcriptBox || !composerBox) {
              throw new Error("Expected the latest response tail and composer to be measurable");
            }
            const tailHitTest = await responseTail.evaluate((element) => {
              const bounds = element.getBoundingClientRect();
              const hit = document.elementFromPoint(
                bounds.left + bounds.width / 2,
                bounds.top + bounds.height / 2,
              );
              return hit === element || element.contains(hit);
            });
            const visibleTop = Math.max(tailBox.y, transcriptBox.y, viewport.top);
            const visibleBottom = Math.min(
              tailBox.y + tailBox.height,
              transcriptBox.y + transcriptBox.height,
              composerBox.y,
              viewport.bottom,
            );
            const wheelTailEvidence = {
              afterFirstWheel,
              finalScroll,
              tail: tailBox,
              transcript: transcriptBox,
              composer: composerBox,
              viewport,
              visibleTop,
              visibleBottom,
              tailHitTest,
            };
            console.info("RESPONSE_TAIL_SCROLL", JSON.stringify(wheelTailEvidence));
            await test.info().attach("keyboard-active-fast-wheel-response-tail", {
              body: JSON.stringify(wheelTailEvidence),
              contentType: "application/json",
            });
            expect(
              tailBox.y,
              `the final response paragraph should remain inside the transcript after fast wheel scrolling: ${JSON.stringify(wheelTailEvidence)}`,
            ).toBeGreaterThanOrEqual(Math.max(transcriptBox.y, viewport.top) - 1);
            expect(
              tailBox.y + tailBox.height,
              `the final response paragraph should remain above the composer after fast wheel scrolling: ${JSON.stringify(wheelTailEvidence)}`,
            ).toBeLessThanOrEqual(
              Math.min(transcriptBox.y + transcriptBox.height, composerBox.y, viewport.bottom) + 1,
            );
            expect(tailHitTest).toBe(true);
            expect(
              tailBox.y + tailBox.height,
              `the second wheel gesture should reach the final response paragraph at the transcript end: ${JSON.stringify(wheelTailEvidence)}`,
            ).toBeGreaterThanOrEqual(transcriptBox.y + transcriptBox.height - 2);
            await prCapture.screenshot("mobile-composer-fast-wheel-response-tail", {
              caption:
                "Fast wheel scrolling reaches the final response paragraph without snapping it away from the visible phone transcript.",
            });
            await restoreVisualViewport(testPage);
            visualViewportSimulated = false;
            await expect
              .poll(() => testPage.evaluate(() => window.visualViewport?.height))
              .toBe(727);
            await expect(draftEditor).toBeFocused();
            await assertMobileComposerGeometry(
              session,
              test.info(),
              "keyboard-dismissed-after-send",
            );
            await assertCurrentLatestResponseVisibleAboveComposer(
              session,
              testPage,
              test.info(),
              "keyboard-dismissed-after-send",
              true,
            );
          },
        },
      );
    } finally {
      if (visualViewportSimulated) await restoreVisualViewport(testPage);
    }
  });

  // @covers AC-UI-MOBILE-TASK-LAYOUT-001.2
  test("keeps the transcript and composer visible through keyboard panning and recovery", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(60_000);
    await testPage.setViewportSize({ width: 393, height: 727 });
    const { session, sessionId } = await openConversationUsageTask(
      testPage,
      apiClient,
      seedData,
      "Mobile composer panned keyboard",
      {
        beforeNavigate: (id, watcher) =>
          watcher.waitForResponse("message.list", {
            requestWhere: (payload) => payload.session_id === id,
          }),
      },
    );
    await apiClient.seedAgentMessages(sessionId, 24, "MOBILE_PANNED_COMPOSER_HISTORY");
    const latestResponseText = "MOBILE_PANNED_LATEST_RESPONSE";
    await apiClient.seedSessionMessage(sessionId, {
      type: "message",
      content: latestResponseText,
    });
    await testPage.reload();
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    await setContextWindowFixture(testPage, sessionId, {
      size: 258_400,
      used: 54_100,
      remaining: 204_300,
      efficiency: 21,
      compactionCount: 2,
      source: "acp",
    });
    const editor = session.activeChat().locator(".tiptap.ProseMirror:visible");
    const transcript = session.activeChat().locator(".chat-message-list");
    const draft = "panned draft line one\npanned draft line two";
    await editor.fill(draft);
    await editor.tap();
    await expect(editor).toBeFocused();
    await waitForTranscriptEnd(transcript);
    let visualViewportSimulated = false;
    try {
      await testPage.setViewportSize({ width: 390, height: 844 });
      await setSimulatedVisualViewport(testPage, 0, 415);
      visualViewportSimulated = true;
      await stabilizeTranscriptLayout(testPage, transcript, 1200);
      await expectEditorDraft(editor, draft);
      await assertMobileComposerGeometry(session, test.info(), "keyboard-before-pan", true);
      await expect(session.activeChat().getByTestId("chat-input-editor-shell")).toHaveCSS(
        "height",
        "110px",
      );
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "keyboard-before-pan",
      );

      await testPage.evaluate(() => {
        document.documentElement.style.fontSize = "20px";
      });
      const shell = session.activeChat().getByTestId("chat-input-editor-shell");
      await expect.poll(async () => (await shell.boundingBox())?.height).toBeGreaterThan(110);
      await assertMobileComposerGeometry(session, test.info(), "keyboard-enlarged-text", true);
      await testPage.evaluate(() => {
        document.documentElement.style.removeProperty("font-size");
      });

      await testPage.setViewportSize({ width: 393, height: 727 });
      const context = {
        session,
        page: testPage,
        testInfo: test.info(),
        transcript,
        editor,
        draft,
        responseText: latestResponseText,
      };
      await assertPannedKeyboardViewport(context, 210, "keyboard-panned-210");
      await prCapture.screenshot("mobile-composer-keyboard-panned", {
        caption:
          "The latest response, focused draft, and Send control remain visible in a panned phone viewport.",
      });

      await setSimulatedVisualViewport(testPage, 0, 415);
      await stabilizeTranscriptLayout(testPage, transcript, 1200);
      await expect(editor).toBeFocused();
      await expectEditorDraft(editor, draft);
      await assertMobileComposerGeometry(session, test.info(), "keyboard-pan-recovered", true);
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "keyboard-pan-recovered",
      );
      await prCapture.screenshot("mobile-composer-keyboard-pan-recovered", {
        caption:
          "The transcript and composer return to their visible positions when the keyboard viewport pans back to the top.",
      });

      await restoreVisualViewport(testPage);
      visualViewportSimulated = false;
      await expect(editor).toBeFocused();
      await expectEditorDraft(editor, draft);
      await assertMobileComposerGeometry(session, test.info(), "keyboard-pan-dismissed");
      await prCapture.screenshot("mobile-draft-dismissed", {
        caption: "The focused draft survives keyboard dismissal.",
      });
      await assertLatestResponseVisibleAboveComposer(
        session,
        testPage,
        test.info(),
        latestResponseText,
        "keyboard-pan-dismissed",
      );
    } finally {
      if (visualViewportSimulated) await restoreVisualViewport(testPage);
    }
  });
});
