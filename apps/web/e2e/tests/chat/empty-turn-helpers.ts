import { expect, type Page, type WebSocketRoute } from "@playwright/test";
import type { StoreApi } from "zustand";
import type { AppState } from "../../../lib/state/store";
import type { SessionPage } from "../../pages/session-page";
import type { ApiClient } from "../../helpers/api-client";
import { watchWs, type WsFrame, type WsWatcher } from "../../helpers/causal-waits";

type ConnectionStatusWindow = Window & {
  __KANDEV_E2E_STORE__: StoreApi<AppState>;
};

/**
 * Routes the main WebSocket so a test can close the live client connection and
 * wait for the client's own reconnect, without reloading the page.
 */
export async function installReconnectableWebSocket(
  page: Page,
): Promise<{ reconnect: () => Promise<void> }> {
  const sockets: WebSocketRoute[] = [];
  await page.routeWebSocket(/\/ws(?:\?.*)?$/, (socket) => {
    sockets.push(socket);
    const server = socket.connectToServer();
    socket.onClose(() => server.close());
  });
  return {
    async reconnect() {
      const socket = sockets.at(-1);
      expect(socket, "main WebSocket was not opened").toBeDefined();
      const before = sockets.length;
      await socket!.close({ code: 1012, reason: "empty-turn reconnect" });
      await expect.poll(() => sockets.length, { timeout: 20_000 }).toBeGreaterThan(before);
      await expect
        .poll(
          () =>
            page.evaluate(
              () =>
                (window as ConnectionStatusWindow).__KANDEV_E2E_STORE__.getState().connection
                  .status,
            ),
          { timeout: 20_000 },
        )
        .toBe("connected");
    },
  };
}

type TranscriptEntry = { turnId: string; text: string };

/**
 * Asserts one outcome row shares its prompt's turn and follows that prompt in
 * transcript order. Global text counts alone cannot prove prompt association.
 */
export async function expectOutcomeUnderPrompt(
  session: SessionPage,
  prompt: string,
  outcome: string,
): Promise<void> {
  const entries = (await session.chat.locator("[data-turn-id]").evaluateAll((nodes) =>
    nodes.map((node) => ({
      turnId: node.getAttribute("data-turn-id") ?? "",
      text: (node.textContent ?? "").replace(/\s+/g, " ").trim(),
    })),
  )) as TranscriptEntry[];
  const promptIndex = entries.findIndex((entry) => entry.turnId && entry.text.includes(prompt));
  expect(promptIndex, `prompt ${prompt} is not rendered`).toBeGreaterThanOrEqual(0);
  const turnId = entries[promptIndex].turnId;
  const outcomeIndex = entries.findIndex(
    (entry, index) =>
      index > promptIndex && entry.turnId === turnId && entry.text.includes(outcome),
  );
  expect(outcomeIndex, `outcome ${outcome} is not under prompt ${prompt}`).toBeGreaterThan(
    promptIndex,
  );
  expect(
    entries
      .slice(promptIndex + 1, outcomeIndex)
      .filter((entry) => entry.turnId === turnId && entry.text.includes(prompt)),
    `prompt ${prompt} was rendered again before its outcome`,
  ).toHaveLength(0);
}

/** Arms `watchWs` before navigation for a session-scoped completion wait. */
export function watchTurnCompletion(page: Page): WsWatcher {
  return watchWs(page);
}

/** Waits for the next completion on this exact session; arm before sending. */
export function waitForSessionTurnCompletion(ws: WsWatcher, sessionId: string): Promise<WsFrame> {
  return ws.waitForEvent("session.turn.completed", {
    where: (payload) => payload.session_id === sessionId,
  });
}

/** Resolves the task's primary session ID through the API. */
export async function primaryTaskSessionId(apiClient: ApiClient, taskId: string): Promise<string> {
  const { sessions } = await apiClient.listTaskSessions(taskId);
  const session = sessions.find((candidate) => candidate.is_primary) ?? sessions[0];
  expect(session, `task ${taskId} has no session`).toBeDefined();
  return session.id;
}

/** Asserts durable reply outcomes in the backend snapshot for prompt turns. */
export async function expectOutcomesInSnapshot(
  apiClient: ApiClient,
  sessionId: string,
  expected: Array<{ prompt: string; outcome: string }>,
): Promise<void> {
  const [{ messages }, { turns }] = await Promise.all([
    apiClient.listSessionMessages(sessionId),
    apiClient.listSessionTurns(sessionId),
  ]);
  const turnsById = new Map(turns.map((turn) => [turn.id, turn]));
  for (const { prompt, outcome } of expected) {
    const promptMessage = messages.find(
      (message) => message.author_type === "user" && message.content.includes(prompt),
    );
    expect(promptMessage?.turn_id, `prompt ${prompt} is missing its turn id`).toBeTruthy();
    const turn = turnsById.get(promptMessage!.turn_id!);
    expect(turn?.metadata?.reply_outcome, `reply_outcome for prompt ${prompt}`).toBe(outcome);
  }
}

export const UNANSWERED_QUESTION_PROMPT = "Which database should the task use?";

/**
 * Seeds a detached question on a turn older than the current one, followed by
 * enough replies to push it out of view.
 */
export async function seedUnansweredQuestion(
  apiClient: ApiClient,
  sessionId: string,
): Promise<void> {
  const startedAt = new Date(Date.now() - 600_000).toISOString();
  await apiClient.seedSessionMessage(sessionId, {
    type: "clarification_request",
    newTurn: true,
    turnStartedAt: startedAt,
    turnCompletedAt: startedAt,
    metadata: {
      pending_id: "pending-empty-turn-link",
      session_id: sessionId,
      question_id: "q1",
      question_index: 0,
      question_total: 1,
      status: "pending",
      agent_disconnected: true,
      question: {
        id: "q1",
        prompt: UNANSWERED_QUESTION_PROMPT,
        options: [{ option_id: "opt-sqlite", label: "SQLite", description: "" }],
      },
    },
  });
  // One completed turn: a message seeded without `newTurn` opens an active turn
  // that the next prompt would join, giving it output.
  await apiClient.seedSessionMessage(sessionId, {
    type: "message",
    content: Array.from(
      { length: 20 },
      (_, index) => `Progress update ${index + 1}\n\nStill working through the review comments.`,
    ).join("\n\n"),
    newTurn: true,
    turnStartedAt: startedAt,
    turnCompletedAt: startedAt,
  });
}

/** Follows the empty-reply row's link and proves it only scrolls. */
export async function expectQuestionLinkScrolls(
  apiClient: ApiClient,
  session: SessionPage,
  sessionId: string,
): Promise<void> {
  const question = session.chat
    .getByTestId("clarification-request-message")
    .filter({ hasText: UNANSWERED_QUESTION_PROMPT });
  const button = session.chat.getByRole("button", { name: "Show question" });
  await expect(button).toBeVisible();
  await expect(question).not.toBeInViewport();
  const before = (await apiClient.listSessionMessages(sessionId)).messages.length;
  await button.click();
  await expect(question).toBeInViewport();
  await expect(question.getByTestId("clarification-answer-as-new-message")).toBeVisible();
  expect((await apiClient.listSessionMessages(sessionId)).messages).toHaveLength(before);
}
