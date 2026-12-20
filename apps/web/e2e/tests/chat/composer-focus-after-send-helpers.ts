import { expect, type Locator, type Page, type TestInfo } from "@playwright/test";
import type { SessionPage } from "../../pages/session-page";
import { dwell } from "../../helpers/causal-waits";

export type ComposerSendOptions = {
  firstMessage?: string;
  prepareFirstDraft?: (editor: Locator) => Promise<void>;
  submitFirstMessage?: () => Promise<void>;
  afterFirstSend?: (editor: Locator) => Promise<void>;
};

export async function assertComposerFocusAfterSend(
  session: SessionPage,
  page: Page,
  submitFollowUp: () => Promise<void>,
  options: ComposerSendOptions = {},
) {
  const editor = session.activeChat().locator(".tiptap.ProseMirror:visible");
  const firstMessage = options.firstMessage ?? "first message after send";

  if (options.prepareFirstDraft) {
    await options.prepareFirstDraft(editor);
    await (options.submitFirstMessage?.() ?? session.tapSubmitWhenReady());
  } else {
    await session.sendMessageViaButton(firstMessage);
  }
  await expect(editor).toHaveText("");
  const firstSubmittedMessage = session
    .activeChat()
    .getByTestId("user-message-bubble")
    .filter({ hasText: firstMessage.split("\n")[0] });
  await expect(firstSubmittedMessage).toHaveCount(1);
  for (const line of firstMessage.split("\n")) {
    await expect(firstSubmittedMessage).toContainText(line);
  }
  await expect(firstSubmittedMessage).toBeVisible({ timeout: 15_000 });
  await session.waitForChatIdle({ timeout: 30_000, requireEditable: true });
  await expect(editor).toBeFocused({ timeout: 10_000 });
  await options.afterFirstSend?.(editor);

  // No click or editor focus here. The composer must already hold focus.
  await page.keyboard.type("second message after send");
  await submitFollowUp();
  await expect(editor).toHaveText("");
  const secondSubmittedMessage = session
    .activeChat()
    .getByTestId("user-message-bubble")
    .getByText("second message after send", { exact: true });
  await expect(secondSubmittedMessage).toHaveCount(1);
  await expect(secondSubmittedMessage).toBeVisible({ timeout: 15_000 });
  await session.waitForChatIdle({ timeout: 30_000, requireEditable: true });
  await expect(editor).toBeFocused({ timeout: 10_000 });

  await page.reload();
  await session.waitForLoad();
  await expect(firstSubmittedMessage).toHaveCount(1);
  await expect(secondSubmittedMessage).toHaveCount(1);
  for (const line of firstMessage.split("\n")) {
    await expect(firstSubmittedMessage).toContainText(line);
  }
  await expect(secondSubmittedMessage).toContainText("second message after send");
}

export async function assertLatestResponseVisibleAboveComposer(
  session: SessionPage,
  page: Page,
  testInfo: TestInfo,
  message: string,
  state: string,
) {
  const chat = session.activeChat();
  const response = chat.locator("[data-agent-message-body][data-message-id]").filter({
    hasText: message,
  });
  await expect(response).toHaveCount(1);
  await assertResponseVisibleAboveComposer(response, session, page, testInfo, state);
}

export async function assertCurrentLatestResponseVisibleAboveComposer(
  session: SessionPage,
  page: Page,
  testInfo: TestInfo,
  state: string,
  requireFullResponse = false,
) {
  const response = session
    .activeChat()
    .locator("[data-agent-message-body][data-message-id]")
    .last();
  await expect(response).toBeVisible();
  if (requireFullResponse) {
    await assertResponseVisibleAboveComposer(response, session, page, testInfo, state);
  } else {
    await assertResponseReachableAboveComposer(response, session, page, testInfo, state);
  }
}

export async function assertLatestResponseReachableAboveComposer(
  session: SessionPage,
  page: Page,
  testInfo: TestInfo,
  message: string,
  state: string,
) {
  const response = session
    .activeChat()
    .locator("[data-agent-message-body][data-message-id]")
    .filter({
      hasText: message,
    });
  await expect(response).toHaveCount(1);
  await assertResponseReachableAboveComposer(response, session, page, testInfo, state);
}

export async function assertTranscriptScrollStable(
  session: SessionPage,
  page: Page,
  testInfo: TestInfo,
  state: string,
  requireOversizedResponse = false,
) {
  const transcript = session.activeChat().locator(".chat-message-list");
  const viewport = await page.evaluate(() => ({
    layoutWidth: window.innerWidth,
    layoutHeight: window.innerHeight,
    visibleTop: window.visualViewport?.offsetTop ?? 0,
    visibleHeight: window.visualViewport?.height ?? window.innerHeight,
  }));
  const samples: {
    scrollTop: number;
    transcriptHeight: number;
    responseTop: number;
    responseBottom: number;
  }[] = [];
  for (let index = 0; index < 30; index += 1) {
    samples.push(
      await transcript.evaluate((element) => {
        const responses = element.querySelectorAll<HTMLElement>(
          "[data-agent-message-body][data-message-id]",
        );
        const response = responses[responses.length - 1];
        const bounds = response?.getBoundingClientRect();
        return {
          scrollTop: element.scrollTop,
          transcriptHeight: element.clientHeight,
          responseTop: bounds?.top ?? Number.NaN,
          responseBottom: bounds?.bottom ?? Number.NaN,
        };
      }),
    );
    if (index < 29) {
      await dwell(
        page,
        50,
        "poll-interval",
        "sample transcript scroll through the 100ms docked-response alignment interval",
      );
    }
  }
  const scroll = {
    min: Math.min(...samples.map((sample) => sample.scrollTop)),
    max: Math.max(...samples.map((sample) => sample.scrollTop)),
  };
  const response = {
    topMin: Math.min(...samples.map((sample) => sample.responseTop)),
    topMax: Math.max(...samples.map((sample) => sample.responseTop)),
    bottomMin: Math.min(...samples.map((sample) => sample.responseBottom)),
    bottomMax: Math.max(...samples.map((sample) => sample.responseBottom)),
  };
  const responseHeights = samples.map((sample) => sample.responseBottom - sample.responseTop);
  const transcriptHeights = samples.map((sample) => sample.transcriptHeight);
  console.info(
    "TRANSCRIPT_STABILITY",
    JSON.stringify({
      state,
      viewport,
      sampleCount: samples.length,
      scrollTop: { ...scroll, delta: scroll.max - scroll.min },
      response,
      responseHeight: { min: Math.min(...responseHeights), max: Math.max(...responseHeights) },
      transcriptHeight: {
        min: Math.min(...transcriptHeights),
        max: Math.max(...transcriptHeights),
      },
    }),
  );
  await testInfo.attach(`transcript-scroll-${state}`, {
    body: JSON.stringify({ viewport, samples, scroll, response }),
    contentType: "application/json",
  });
  expect(
    scroll.max - scroll.min,
    `transcript scroll should stay settled at ${state}: ${JSON.stringify({ scroll, response })}`,
  ).toBeLessThanOrEqual(1);
  expect(
    response.topMax - response.topMin,
    `latest response top should stay settled at ${state}: ${JSON.stringify({ scroll, response })}`,
  ).toBeLessThanOrEqual(1);
  expect(
    response.bottomMax - response.bottomMin,
    `latest response bottom should stay settled at ${state}: ${JSON.stringify({ scroll, response })}`,
  ).toBeLessThanOrEqual(1);
  if (requireOversizedResponse) {
    expect(
      samples.every(
        (sample) => sample.responseBottom - sample.responseTop > sample.transcriptHeight,
      ),
      `latest response should remain taller than the transcript at ${state}: ${JSON.stringify(samples)}`,
    ).toBe(true);
  }
}

async function assertResponseVisibleAboveComposer(
  response: Locator,
  session: SessionPage,
  page: Page,
  testInfo: TestInfo,
  state: string,
) {
  const chat = session.activeChat();
  const composer = chat.getByTestId("chat-input-area");
  const transcript = chat.locator(".chat-message-list");
  const [responseBox, composerBox, transcriptBox, transcriptScroll, viewport] = await Promise.all([
    response.boundingBox(),
    composer.boundingBox(),
    transcript.boundingBox(),
    transcript.evaluate((element) => ({
      scrollTop: element.scrollTop,
      scrollHeight: element.scrollHeight,
      clientHeight: element.clientHeight,
      overflowY: getComputedStyle(element).overflowY,
    })),
    page.evaluate(() => {
      const visible = window.visualViewport;
      return {
        top: visible?.offsetTop ?? 0,
        bottom: (visible?.offsetTop ?? 0) + (visible?.height ?? window.innerHeight),
      };
    }),
  ]);
  expect(responseBox).not.toBeNull();
  expect(composerBox).not.toBeNull();
  expect(transcriptBox).not.toBeNull();
  if (!responseBox || !composerBox || !transcriptBox) return;

  const responseBottom = responseBox.y + responseBox.height;
  const hitTest = await response.evaluate((element) => {
    const rect = element.getBoundingClientRect();
    const hit = document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2);
    return hit === element || element.contains(hit);
  });
  await testInfo.attach(`latest-response-${state}`, {
    body: JSON.stringify({
      viewport,
      response: responseBox,
      transcript: transcriptBox,
      transcriptScroll,
      composer: composerBox,
      responseBottom,
      hitTest,
    }),
    contentType: "application/json",
  });

  expect(responseBox.y).toBeGreaterThanOrEqual(viewport.top - 1);
  expect(responseBottom).toBeLessThanOrEqual(viewport.bottom + 1);
  expect(
    responseBox.y,
    `latest response should start inside the transcript: ${JSON.stringify({ response: responseBox, transcript: transcriptBox, transcriptScroll, composer: composerBox, viewport, hitTest })}`,
  ).toBeGreaterThanOrEqual(transcriptBox.y - 1);
  expect(
    responseBottom,
    `latest response should stay inside the transcript: ${JSON.stringify({ response: responseBox, transcript: transcriptBox, transcriptScroll, composer: composerBox, viewport, hitTest })}`,
  ).toBeLessThanOrEqual(transcriptBox.y + transcriptBox.height + 1);
  expect(responseBottom).toBeLessThanOrEqual(composerBox.y + 1);
  expect(hitTest).toBe(true);
}

async function assertResponseReachableAboveComposer(
  response: Locator,
  session: SessionPage,
  page: Page,
  testInfo: TestInfo,
  state: string,
) {
  const chat = session.activeChat();
  const [responseBox, transcriptBox, composerBox, viewport] = await Promise.all([
    response.boundingBox(),
    chat.locator(".chat-message-list").boundingBox(),
    chat.getByTestId("chat-input-area").boundingBox(),
    page.evaluate(() => {
      const visible = window.visualViewport;
      return {
        top: visible?.offsetTop ?? 0,
        bottom: (visible?.offsetTop ?? 0) + (visible?.height ?? window.innerHeight),
      };
    }),
  ]);
  expect(responseBox).not.toBeNull();
  expect(transcriptBox).not.toBeNull();
  expect(composerBox).not.toBeNull();
  if (!responseBox || !transcriptBox || !composerBox) return;

  const visibleTop = Math.max(responseBox.y, transcriptBox.y, viewport.top);
  const visibleBottom = Math.min(
    responseBox.y + responseBox.height,
    transcriptBox.y + transcriptBox.height,
    composerBox.y,
    viewport.bottom,
  );
  const visibleHeight = Math.max(0, visibleBottom - visibleTop);
  const minimumVisibleHeight = Math.min(24, responseBox.height);
  const hitTest = await response.evaluate(
    (element, point) => {
      const hit = document.elementFromPoint(point.x, point.y);
      return hit === element || element.contains(hit);
    },
    { x: responseBox.x + responseBox.width / 2, y: visibleTop + visibleHeight / 2 },
  );
  await testInfo.attach(`latest-response-reachable-${state}`, {
    body: JSON.stringify({
      viewport,
      response: responseBox,
      transcript: transcriptBox,
      composer: composerBox,
      visibleTop,
      visibleBottom,
      visibleHeight,
      minimumVisibleHeight,
      hitTest,
    }),
    contentType: "application/json",
  });
  expect(
    visibleHeight,
    `latest response should leave a readable, hit-testable line above the composer: ${JSON.stringify({ response: responseBox, transcript: transcriptBox, composer: composerBox, viewport, visibleHeight, hitTest })}`,
  ).toBeGreaterThanOrEqual(minimumVisibleHeight);
  expect(hitTest).toBe(true);
}

export async function readMobileComposerGeometry(session: SessionPage) {
  const chat = session.activeChat();
  const [layout, editor, caret] = await Promise.all([
    chat.evaluate((chat) => {
      const visibleViewport = window.visualViewport
        ? {
            left: 0,
            top: window.visualViewport.offsetTop,
            height: window.visualViewport.height,
            bottom: window.visualViewport.offsetTop + window.visualViewport.height,
            right: window.innerWidth,
          }
        : {
            left: 0,
            top: 0,
            height: window.innerHeight,
            bottom: window.innerHeight,
            right: window.innerWidth,
          };
      const rect = (element: HTMLElement | null) => {
        if (!element) return null;
        const { x, y, width, height, bottom, right } = element.getBoundingClientRect();
        return { x, y, width, height, bottom, right };
      };
      const areaStyle = (element: HTMLElement | null) => {
        if (!element) return null;
        const style = getComputedStyle(element);
        return {
          inline: element.getAttribute("style"),
          height: style.height,
          maxHeight: style.maxHeight,
          minHeight: style.minHeight,
          overflow: style.overflow,
        };
      };
      const shellStyle = (element: HTMLElement | null) => {
        if (!element) return null;
        const style = getComputedStyle(element);
        return {
          inline: element.getAttribute("style"),
          height: style.height,
          minHeight: style.minHeight,
        };
      };
      const area = chat.querySelector<HTMLElement>('[data-testid="chat-input-area"]');
      const shell = chat.querySelector<HTMLElement>('[data-testid="chat-input-editor-shell"]');
      const transcript = chat.querySelector<HTMLElement>(".chat-message-list");
      const toolbar = shell?.querySelector<HTMLElement>(".phone-composer-toolbar") ?? null;
      const secondaryRow =
        toolbar?.querySelector<HTMLElement>('[data-testid="mobile-chat-toolbar-secondary-row"]') ??
        null;
      const primaryRow =
        toolbar?.querySelector<HTMLElement>('[data-testid="mobile-chat-toolbar-left-actions"]') ??
        null;
      const send =
        toolbar?.querySelector<HTMLElement>('[data-testid="submit-message-button"]') ?? null;
      const getClipBounds = (element: HTMLElement) => {
        let left = visibleViewport.left ?? 0;
        let top = visibleViewport.top;
        let right = window.innerWidth;
        let bottom = visibleViewport.bottom;
        for (let ancestor = element.parentElement; ancestor; ancestor = ancestor.parentElement) {
          const style = getComputedStyle(ancestor);
          const bounds = ancestor.getBoundingClientRect();
          if (/hidden|clip|auto|scroll/.test(style.overflowX)) {
            left = Math.max(left, bounds.left + ancestor.clientLeft);
            right = Math.min(right, bounds.left + ancestor.clientLeft + ancestor.clientWidth);
          }
          if (/hidden|clip|auto|scroll/.test(style.overflowY)) {
            top = Math.max(top, bounds.top + ancestor.clientTop);
            bottom = Math.min(bottom, bounds.top + ancestor.clientTop + ancestor.clientHeight);
          }
        }
        return { left, top, right, bottom };
      };
      const sendClipBounds = send ? getClipBounds(send) : null;
      return {
        area: rect(area),
        areaStyle: areaStyle(area),
        keyboardSpacer: rect((area?.nextElementSibling as HTMLElement | null) ?? null),
        transcript: rect(transcript),
        transcriptScroll: transcript
          ? {
              scrollTop: transcript.scrollTop,
              scrollHeight: transcript.scrollHeight,
              clientHeight: transcript.clientHeight,
            }
          : null,
        keyboardDocked: area?.dataset.keyboardDockedTaskChat === "true",
        viewport: { width: window.innerWidth, height: window.innerHeight },
        visualViewport: visibleViewport,
        shell: rect(shell),
        shellStyle: shellStyle(shell),
        toolbar: rect(toolbar),
        secondaryRow: rect(secondaryRow),
        primaryRow: rect(primaryRow),
        send: rect(send),
        sendClipBounds,
      };
    }),
    chat.evaluate((chat) => {
      const shell = chat.querySelector<HTMLElement>('[data-testid="chat-input-editor-shell"]');
      const field = shell?.querySelector<HTMLElement>(".composer-editor-field") ?? null;
      const editable = shell?.querySelector<HTMLElement>(".tiptap.ProseMirror") ?? null;
      const editableStyle = editable ? getComputedStyle(editable) : null;
      return {
        field: field?.getBoundingClientRect().toJSON() ?? null,
        fieldMinHeight: field ? getComputedStyle(field).minHeight : null,
        fieldOverflowY: field ? getComputedStyle(field).overflowY : null,
        editable: editable?.getBoundingClientRect().toJSON() ?? null,
        editableOverflowY: editableStyle?.overflowY ?? null,
        editableScroll: editable
          ? {
              scrollTop: editable.scrollTop,
              scrollHeight: editable.scrollHeight,
              clientHeight: editable.clientHeight,
            }
          : null,
        editorFocused: document.activeElement === editable,
        documentWidth: document.documentElement.scrollWidth,
        documentClientWidth: document.documentElement.clientWidth,
      };
    }),
    chat.evaluate(() => {
      const selection = window.getSelection();
      if (!selection?.rangeCount) return { caret: null };
      const range = selection.getRangeAt(0).cloneRange();
      range.collapse(false);
      const rect = range.getBoundingClientRect();
      return {
        caret: {
          x: rect.x,
          y: rect.y,
          width: rect.width,
          height: rect.height,
          bottom: rect.bottom,
        },
      };
    }),
  ]);
  return { ...layout, ...editor, ...caret };
}

type MobileComposerGeometry = Awaited<ReturnType<typeof readMobileComposerGeometry>>;

function assertComposerMetricsPresent(metrics: MobileComposerGeometry, keyboardDocked: boolean) {
  expect(metrics.shell).not.toBeNull();
  expect(metrics.area).not.toBeNull();
  expect(metrics.transcript).not.toBeNull();
  expect(metrics.field).not.toBeNull();
  expect(metrics.editable).not.toBeNull();
  expect(metrics.toolbar).not.toBeNull();
  expect(metrics.secondaryRow !== null).toBe(!keyboardDocked);
  expect(metrics.primaryRow).not.toBeNull();
  expect(metrics.send).not.toBeNull();
}

function assertSecondaryRowOrder(metrics: MobileComposerGeometry, keyboardDocked: boolean) {
  if (keyboardDocked || !metrics.secondaryRow || metrics.secondaryRow.height <= 0) return;
  expect(metrics.primaryRow!.y).toBeGreaterThanOrEqual(
    metrics.secondaryRow.y + metrics.secondaryRow.height - 1,
  );
}

function assertComposerBounds(metrics: MobileComposerGeometry) {
  expect(metrics.shell!.x).toBeGreaterThanOrEqual(0);
  expect(metrics.shell!.y).toBeGreaterThanOrEqual(0);
  expect(metrics.shell!.right).toBeLessThanOrEqual(metrics.viewport.width);
  expect(metrics.shell!.y).toBeGreaterThanOrEqual(metrics.area!.y - 1);
  expect(metrics.shell!.y).toBeGreaterThanOrEqual(metrics.visualViewport.top);
  expect(metrics.shell!.bottom).toBeLessThanOrEqual(metrics.visualViewport.bottom);
  expect(metrics.field!.height).toBeGreaterThanOrEqual(48);
  expect(metrics.editable!.height).toBeGreaterThanOrEqual(48);
  expect(metrics.editable!.y).toBeGreaterThanOrEqual(metrics.visualViewport.top);
  expect(metrics.field!.bottom).toBeLessThanOrEqual(metrics.toolbar!.y + 1);
  expect(
    metrics.toolbar!.bottom,
    `toolbar must fit inside the composer: ${JSON.stringify(metrics)}`,
  ).toBeLessThanOrEqual(metrics.area!.bottom + 1);
  expect(metrics.send!.width).toBeGreaterThanOrEqual(44);
  expect(metrics.send!.height).toBeGreaterThanOrEqual(44);
  expect(metrics.send!.bottom).toBeLessThanOrEqual(metrics.toolbar!.bottom + 1);
  expect(metrics.send!.bottom).toBeLessThanOrEqual(metrics.area!.bottom + 1);
  expect(metrics.send!.bottom).toBeLessThanOrEqual(metrics.visualViewport.bottom);
  expect(metrics.send!.x).toBeGreaterThanOrEqual(metrics.visualViewport.left);
  expect(metrics.send!.right).toBeLessThanOrEqual(metrics.visualViewport.right);
  expect(metrics.send!.y).toBeGreaterThanOrEqual(metrics.visualViewport.top);
  expect(metrics.send!.bottom).toBeLessThanOrEqual(metrics.visualViewport.bottom);
  expect(metrics.sendClipBounds).not.toBeNull();
  expect(metrics.send!.x).toBeGreaterThanOrEqual(metrics.sendClipBounds!.left - 1);
  expect(metrics.send!.right).toBeLessThanOrEqual(metrics.sendClipBounds!.right + 1);
  expect(metrics.send!.y).toBeGreaterThanOrEqual(metrics.sendClipBounds!.top - 1);
  expect(
    metrics.send!.bottom,
    `Send must fit every clipping ancestor: ${JSON.stringify(metrics)}`,
  ).toBeLessThanOrEqual(metrics.sendClipBounds!.bottom + 1);
  expect(metrics.documentWidth).toBeLessThanOrEqual(metrics.documentClientWidth + 1);
}

function assertDockedEditorGeometry(
  metrics: MobileComposerGeometry,
  requireEditorScroll: boolean,
  requireCaret: boolean,
  state: string,
) {
  expect(
    metrics.transcript!.height,
    `docked transcript must retain one response line at ${state}: ${JSON.stringify(metrics)}`,
  ).toBeGreaterThanOrEqual(24);
  expect(metrics.fieldOverflowY).toBe("hidden");
  expect(metrics.editableOverflowY).toBe("auto");
  expect(metrics.editorFocused).toBe(true);
  expect(metrics.editableScroll).not.toBeNull();
  if (requireEditorScroll && metrics.editableScroll) {
    expect(metrics.editableScroll.scrollHeight).toBeGreaterThan(
      metrics.editableScroll.clientHeight + 1,
    );
    expect(metrics.editableScroll.scrollTop).toBeGreaterThan(0);
  }
  if (requireCaret) {
    expect(metrics.caret).not.toBeNull();
    expect(metrics.caret!.y).toBeGreaterThanOrEqual(metrics.field!.y - 1);
    expect(metrics.caret!.bottom).toBeLessThanOrEqual(metrics.field!.bottom + 1);
  }
}

async function assertMobileSendHitTest(session: SessionPage) {
  const hitTests = await session.activeChat().evaluate((chat) => {
    const send = chat.querySelector<HTMLElement>(
      '[data-testid="mobile-chat-input-toolbar"] [data-testid="submit-message-button"]',
    );
    if (!send) return { center: false, lowerEdge: false };
    const rect = send.getBoundingClientRect();
    const hitsSend = (x: number, y: number) => {
      const hit = document.elementFromPoint(x, y);
      return hit === send || (hit instanceof Node && send.contains(hit));
    };
    return {
      center: hitsSend(rect.x + rect.width / 2, rect.y + rect.height / 2),
      lowerEdge: hitsSend(rect.x + rect.width / 2, rect.bottom - 3),
      bounds: { top: rect.top, bottom: rect.bottom, height: rect.height },
    };
  });
  expect(hitTests.center, `Send center should be hit-testable: ${JSON.stringify(hitTests)}`).toBe(
    true,
  );
  expect(
    hitTests.lowerEdge,
    `Send lower edge should be hit-testable: ${JSON.stringify(hitTests)}`,
  ).toBe(true);
}

export async function assertMobileComposerGeometry(
  session: SessionPage,
  testInfo: TestInfo,
  state: string,
  keyboardDocked = false,
  options: { requireEditorScroll?: boolean; requireCaret?: boolean } = {},
) {
  const { requireEditorScroll = false, requireCaret = true } = options;
  const metrics = await readMobileComposerGeometry(session);
  await testInfo.attach(`mobile-composer-${state}`, {
    body: JSON.stringify(metrics, null, 2),
    contentType: "application/json",
  });
  assertComposerMetricsPresent(metrics, keyboardDocked);
  assertSecondaryRowOrder(metrics, keyboardDocked);
  assertComposerBounds(metrics);
  if (keyboardDocked) {
    assertDockedEditorGeometry(metrics, requireEditorScroll, requireCaret, state);
  }
  await assertMobileSendHitTest(session);
}
