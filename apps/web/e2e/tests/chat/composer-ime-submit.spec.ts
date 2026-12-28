import { expect, type Locator, type Page } from "@playwright/test";
import { test, type SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { dwell, watchWs, type WsWatcher } from "../../helpers/causal-waits";
import { openTaskSession, waitForAgentMessage, waitForSessionDone } from "../../helpers/session";
import type { SessionPage } from "../../pages/session-page";

const SUBMIT_MODIFIER = process.platform === "darwin" ? "Meta" : "Control";
const MODIFIER_INIT = SUBMIT_MODIFIER === "Meta" ? { metaKey: true } : { ctrlKey: true };
const COMPOSER_SELECTOR =
  "[data-testid='session-chat'] .tiptap.ProseMirror[contenteditable='true']:visible";

async function seedComposerSession(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
): Promise<{ session: SessionPage; sessionId: string }> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");
  await waitForAgentMessage(apiClient, task.session_id, "simple mock response", 30_000);
  await waitForSessionDone(
    apiClient,
    task.id,
    task.session_id,
    "Waiting for the initial fixture turn to finish",
    30_000,
  );
  const session = await openTaskSession(page, task.id);
  await waitForAgentMessage(
    apiClient,
    task.session_id,
    "This is a simple mock response for e2e testing.",
    30_000,
  );
  await waitForSessionDone(
    apiClient,
    task.id,
    task.session_id,
    "Waiting for the opening mock turn to settle",
    30_000,
  );
  await session.waitForChatIdle({ timeout: 30_000 });
  await session.composerReady();
  return { session, sessionId: task.session_id };
}

/**
 * Waits for the composer to be editable, then asserts the page has exactly one
 * visible composer. `composerReady()` returns the first match, so the count
 * check is what rules out a duplicate render.
 */
async function readySingleComposer(page: Page, session: SessionPage): Promise<Locator> {
  await session.composerReady();
  const composers = page.locator(COMPOSER_SELECTOR);
  await expect(composers).toHaveCount(1);
  return composers;
}

/** Arms the wait for the `message.add` reply to this session's send. */
function sendAcknowledged(ws: WsWatcher, sessionId: string) {
  return ws.waitForResponse("message.add", {
    requestWhere: (payload) => payload.session_id === sessionId,
  });
}

async function countUserMessages(apiClient: ApiClient, sessionId: string, content: string) {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  return messages.filter((message) => message.author_type === "user" && message.content === content)
    .length;
}

async function startComposition(editor: Locator) {
  await editor.dispatchEvent("compositionstart", { data: "" });
}

test.describe("Chat composer IME submit", () => {
  test("submits once on the configured chord during an active composition", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const ws = watchWs(testPage);
    const { session, sessionId } = await seedComposerSession(
      testPage,
      apiClient,
      seedData,
      "Composer IME submit during composition",
    );
    const chat = session.activeChat();
    const editor = await readySingleComposer(testPage, session);
    const draft = "안녕하세요";
    await editor.fill(draft);
    await expect(editor).toHaveText(draft);
    await startComposition(editor);
    await prCapture.screenshot("desktop-ime-draft", {
      caption: "Korean draft in the chat composer before one Cmd/Ctrl+Enter during composition.",
      locator: chat,
    });

    const sent = sendAcknowledged(ws, sessionId);
    await editor.press(`${SUBMIT_MODIFIER}+Enter`);
    await sent;

    await expect(editor).toBeEmpty();
    await expect.poll(() => countUserMessages(apiClient, sessionId, draft)).toBe(1);
    await session.waitForChatIdle({ timeout: 30_000, requireEditable: true });
    const bubble = chat.getByTestId("user-message-bubble").filter({ hasText: draft });
    await expect(bubble).toHaveCount(1);
    await prCapture.screenshot("desktop-ime-submitted", {
      caption: "One Korean chat message sent by a single Cmd/Ctrl+Enter during composition.",
      locator: chat,
    });
  });

  test("flushes composition text that has not reached editor state yet", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const ws = watchWs(testPage);
    const { session, sessionId } = await seedComposerSession(
      testPage,
      apiClient,
      seedData,
      "Composer IME pending composition text",
    );
    const chat = session.activeChat();
    const editor = await readySingleComposer(testPage, session);
    const draft = "안녕하세요";
    await editor.fill("안녕");
    await startComposition(editor);

    const sent = sendAcknowledged(ws, sessionId);
    await editor.evaluate(
      (element, { nextText, modifierInit }) => {
        const text = element.querySelector("p")?.firstChild;
        if (!text) throw new Error("expected paragraph text node");
        text.nodeValue = nextText;
        element.dispatchEvent(
          new KeyboardEvent("keydown", {
            key: "Enter",
            code: "Enter",
            bubbles: true,
            cancelable: true,
            isComposing: true,
            ...modifierInit,
          }),
        );
      },
      { nextText: draft, modifierInit: MODIFIER_INIT },
    );
    await sent;

    await expect(editor).toBeEmpty();
    await expect.poll(() => countUserMessages(apiClient, sessionId, draft)).toBe(1);
    await session.waitForChatIdle({ timeout: 30_000, requireEditable: true });
    await expect(chat.getByTestId("user-message-bubble").filter({ hasText: draft })).toHaveCount(1);
  });

  test("suppresses the companion keydown emitted for the same physical press", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const ws = watchWs(testPage);
    const { session, sessionId } = await seedComposerSession(
      testPage,
      apiClient,
      seedData,
      "Composer IME companion keydown",
    );
    const chat = session.activeChat();
    const editor = await readySingleComposer(testPage, session);
    const draft = "반갑습니다";
    await editor.fill(draft);
    await startComposition(editor);

    const sent = sendAcknowledged(ws, sessionId);
    await editor.evaluate((element, modifierInit) => {
      const init = {
        key: "Enter",
        code: "Enter",
        bubbles: true,
        cancelable: true,
        ...modifierInit,
      };
      const composing = new KeyboardEvent("keydown", { ...init, isComposing: true });
      Object.defineProperty(composing, "keyCode", { value: 229 });
      element.dispatchEvent(composing);
      element.dispatchEvent(new KeyboardEvent("keydown", init));
    }, MODIFIER_INIT);
    await sent;

    await expect(editor).toBeEmpty();
    await expect.poll(() => countUserMessages(apiClient, sessionId, draft)).toBe(1);
    await session.waitForChatIdle({ timeout: 30_000, requireEditable: true });
    await dwell(
      testPage,
      500,
      "negative-assertion",
      "a companion keydown from the same press must not submit a duplicate message",
    );
    expect(await countUserMessages(apiClient, sessionId, draft)).toBe(1);
    await expect(chat.getByTestId("user-message-bubble").filter({ hasText: draft })).toHaveCount(1);
  });
});
