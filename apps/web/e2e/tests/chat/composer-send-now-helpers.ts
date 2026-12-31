import { expect, type Locator, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { dwell, watchWs, type WsWatcher } from "../../helpers/causal-waits";
import { seedRunningGeneratingSession } from "../../helpers/generating-session";
import { typeWhileBusy } from "../../helpers/type-while-busy";
import type { SessionPage } from "../../pages/session-page";

export const SEND_NOW_KEYS = `${process.platform === "darwin" ? "Meta" : "Control"}+Shift+Enter`;

const SAMPLE_IMAGE = {
  name: "correction.png",
  mimeType: "image/png",
  buffer: Buffer.from(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMB/6X3pZQAAAAASUVORK5CYII=",
    "base64",
  ),
};

/** A composer in front of a turn that works until something stops it. */
export async function openBusyComposer(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
) {
  const ws = watchWs(page);
  const { session, taskId, sessionId } = await seedRunningGeneratingSession(
    page,
    apiClient,
    seedData,
    title,
    {
      startWithGeneratingTurn: true,
      predecessorPrompt: 'e2e:message("Refactoring the login page.")\ne2e:delay(90000)',
    },
  );
  const chat = session.activeChat();
  return {
    ws,
    session,
    taskId,
    sessionId,
    chat,
    editor: chat.locator(".tiptap.ProseMirror:visible"),
    send: chat.getByTestId("submit-message-button"),
    chip: chat.getByTestId("queue-chip"),
    menu: page.getByTestId("send-options-menu"),
    writeDraft: (text: string) =>
      typeWhileBusy(page, chat.locator(".tiptap.ProseMirror:visible"), text),
    attachImage: async () => {
      await chat
        .getByTestId("chat-input-editor-shell")
        .locator('input[type="file"]')
        .setInputFiles(SAMPLE_IMAGE);
      await expect(chat.getByTestId("submit-message-button")).toBeEnabled();
    },
  };
}

/** Runs a send and returns once the server answered the request it makes. */
export async function sendAndAwait(
  ws: WsWatcher,
  action: "message.add" | "message.queue.add" | "message.queue.send_now",
  send: () => Promise<unknown>,
): Promise<void> {
  // A replacement is answered only after the running turn has stopped.
  const reply = ws.waitForResponse(action, { timeout: 40_000 });
  await send();
  await reply;
}

function userMessage(chat: Locator, text: string): Locator {
  return chat.getByTestId("user-message-bubble").filter({ hasText: text });
}

/** The message replaced a turn that still had more than a minute to run. */
export async function expectSentNow(chat: Locator, text: string): Promise<void> {
  await expect(userMessage(chat, text)).toHaveCount(1);
}

export async function expectOnlyQueued(chat: Locator, text: string): Promise<void> {
  await expect(chat.getByTestId("queue-chip")).toContainText("1 queued");
  await expect(userMessage(chat, text)).toHaveCount(0);
}

export async function expectDeliveredAttachment(
  apiClient: ApiClient,
  sessionId: string,
  text: string,
): Promise<void> {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  const message = messages.find(
    ({ author_type, content }) => author_type === "user" && content.includes(text),
  );
  expect(message?.metadata?.attachments).toEqual([
    expect.objectContaining({ name: SAMPLE_IMAGE.name }),
  ]);
}

/** Both turns ran in this order, the queued message after the one that jumped ahead. */
export async function expectQueuedAfter(
  session: SessionPage,
  sentNow: string,
  queued: string,
): Promise<void> {
  const chat = session.activeChat();
  await expect(userMessage(chat, queued)).toHaveCount(1, { timeout: 45_000 });
  const texts = await chat.getByTestId("user-message-bubble").allTextContents();
  const position = (text: string) => texts.findIndex((entry) => entry.includes(text));
  expect(position(sentNow)).toBeLessThan(position(queued));
}

export async function holdFinger(page: Page, target: Locator): Promise<() => Promise<void>> {
  const box = await target.boundingBox();
  if (!box) throw new Error("The send button has no bounding box");
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("Input.dispatchTouchEvent", {
    type: "touchStart",
    touchPoints: [{ x: box.x + box.width / 2, y: box.y + box.height / 2 }],
  });
  await dwell(page, 600, "library-timer", "long-press threshold of the send button");
  return async () => {
    await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
    await cdp.detach();
  };
}

/** Refuses the replacement the way the server does while another one is running. */
export async function refuseSendNow(page: Page): Promise<void> {
  await page.routeWebSocket(/\/ws$/, (socket) => {
    const server = socket.connectToServer();
    socket.onMessage((message) => {
      const frame =
        typeof message === "string"
          ? (JSON.parse(message) as { type?: string; id?: string; action?: string })
          : {};
      if (frame.type !== "request" || frame.action !== "message.queue.send_now") {
        server.send(message);
        return;
      }
      socket.send(
        JSON.stringify({
          type: "error",
          id: frame.id,
          action: frame.action,
          payload: { code: "send_now_conflict", message: "refused by the test" },
        }),
      );
    });
    server.onMessage((message) => socket.send(message));
  });
}
