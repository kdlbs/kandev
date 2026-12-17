import { expect, type Locator, type Page, type TestInfo } from "@playwright/test";
import type { SessionPage } from "../../pages/session-page";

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
  const composer = chat.getByTestId("chat-input-area");
  const transcript = chat.locator(".chat-message-list");
  await expect(response).toHaveCount(1);
  const [responseBox, composerBox, transcriptBox, viewport] = await Promise.all([
    response.boundingBox(),
    composer.boundingBox(),
    transcript.boundingBox(),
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
      composer: composerBox,
      responseBottom,
      hitTest,
    }),
    contentType: "application/json",
  });

  expect(responseBox.y).toBeGreaterThanOrEqual(viewport.top - 1);
  expect(responseBottom).toBeLessThanOrEqual(viewport.bottom + 1);
  expect(responseBox.y).toBeGreaterThanOrEqual(transcriptBox.y - 1);
  expect(responseBottom).toBeLessThanOrEqual(transcriptBox.y + transcriptBox.height + 1);
  expect(responseBottom).toBeLessThanOrEqual(composerBox.y + 1);
  expect(hitTest).toBe(true);
}

export async function readMobileComposerGeometry(session: SessionPage) {
  return session.activeChat().evaluate((chat) => {
    const visibleViewport = window.visualViewport
      ? {
          top: window.visualViewport.offsetTop,
          height: window.visualViewport.height,
          bottom: window.visualViewport.offsetTop + window.visualViewport.height,
        }
      : { top: 0, height: window.innerHeight, bottom: window.innerHeight };
    const shell = chat.querySelector<HTMLElement>('[data-testid="chat-input-editor-shell"]');
    const field = shell?.querySelector<HTMLElement>(".composer-editor-field");
    const toolbar = shell?.querySelector<HTMLElement>(".phone-composer-toolbar");
    const editable = shell?.querySelector<HTMLElement>(".tiptap.ProseMirror");
    const secondaryRow = toolbar?.firstElementChild as HTMLElement | null | undefined;
    const primaryRow = toolbar?.querySelector<HTMLElement>(
      '[data-testid="mobile-chat-toolbar-left-actions"]',
    );
    const send = toolbar?.querySelector<HTMLElement>('[data-testid="submit-message-button"]');
    const rect = (element: HTMLElement | null | undefined) => {
      if (!element) return null;
      const { x, y, width, height, bottom, right } = element.getBoundingClientRect();
      return { x, y, width, height, bottom, right };
    };
    return {
      viewport: { width: window.innerWidth, height: window.innerHeight },
      visualViewport: visibleViewport,
      shell: rect(shell),
      field: rect(field),
      editable: rect(editable),
      toolbar: rect(toolbar),
      secondaryRow: rect(secondaryRow),
      primaryRow: rect(primaryRow),
      send: rect(send),
      fieldMinHeight: field ? getComputedStyle(field).minHeight : null,
      documentWidth: document.documentElement.scrollWidth,
      documentClientWidth: document.documentElement.clientWidth,
    };
  });
}

export async function assertMobileComposerGeometry(
  session: SessionPage,
  testInfo: TestInfo,
  state: string,
  requireSecondaryRow = true,
) {
  const metrics = await readMobileComposerGeometry(session);
  await testInfo.attach(`mobile-composer-${state}`, {
    body: JSON.stringify(metrics, null, 2),
    contentType: "application/json",
  });

  expect(metrics.shell).not.toBeNull();
  expect(metrics.field).not.toBeNull();
  expect(metrics.editable).not.toBeNull();
  expect(metrics.toolbar).not.toBeNull();
  expect(metrics.secondaryRow).not.toBeNull();
  expect(metrics.primaryRow).not.toBeNull();
  expect(metrics.send).not.toBeNull();
  if (
    !metrics.shell ||
    !metrics.field ||
    !metrics.editable ||
    !metrics.toolbar ||
    !metrics.secondaryRow ||
    !metrics.primaryRow ||
    !metrics.send
  ) {
    return;
  }

  expect(metrics.shell.x).toBeGreaterThanOrEqual(0);
  expect(metrics.shell.y).toBeGreaterThanOrEqual(0);
  expect(metrics.shell.right).toBeLessThanOrEqual(metrics.viewport.width);
  expect(metrics.shell.y).toBeGreaterThanOrEqual(metrics.visualViewport.top);
  expect(metrics.shell.bottom).toBeLessThanOrEqual(metrics.visualViewport.bottom);
  if (requireSecondaryRow) {
    expect(metrics.secondaryRow.height).toBeGreaterThan(0);
    expect(metrics.primaryRow.y).toBeGreaterThanOrEqual(
      metrics.secondaryRow.y + metrics.secondaryRow.height - 1,
    );
  }
  expect(metrics.field.height).toBeGreaterThanOrEqual(48);
  expect(metrics.editable.height).toBeGreaterThanOrEqual(48);
  expect(metrics.editable.y).toBeGreaterThanOrEqual(metrics.visualViewport.top);
  expect(metrics.field.bottom).toBeLessThanOrEqual(metrics.toolbar.y + 1);
  expect(metrics.toolbar.bottom).toBeLessThanOrEqual(metrics.shell.bottom + 1);
  expect(metrics.send.width).toBeGreaterThanOrEqual(44);
  expect(metrics.send.height).toBeGreaterThanOrEqual(44);
  expect(metrics.send.bottom).toBeLessThanOrEqual(metrics.toolbar.bottom + 1);
  expect(metrics.send.bottom).toBeLessThanOrEqual(metrics.visualViewport.bottom);
  expect(metrics.documentWidth).toBeLessThanOrEqual(metrics.documentClientWidth + 1);
}
