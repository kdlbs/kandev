import fs from "node:fs";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { firstSessionId, waitForAgentMessage, waitForSessionState } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

const STREAM_GAP_PROMPT = "/e2e:stream-gap";
const STREAM_GAP_FOREGROUND = "Watching the CI run in the background.";
const STREAM_GAP_WAKE_ONE = "Fixed a flaky test, opened a PR";
const STREAM_GAP_WAKE_TWO = "Main CI is green";
const STREAM_GAP_FOLLOWUP = "continue polling the CI";
const STREAM_GAP_REPLY = "Main advanced, CI is running.";
const STREAM_GAP_SIGNAL_ENV = "E2E_MOCK_AGENT_STREAM_GAP_SIGNAL_FILE";

export type StreamGapSurface = "desktop" | "phone";

export type StreamGapJourneyOptions = {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  backend: BackendContext;
  prCapture: PrAssetCapture;
  messageDuringGap: boolean;
  surface: StreamGapSurface;
};

type StreamGapFixture = {
  taskId: string;
  sessionId: string;
  signalFile: string;
  doneFile: string;
  dispose: () => Promise<void>;
};

type StreamGapMessage = {
  id: string;
  content: string;
  author_type: string;
  turn_id?: string;
  created_at?: string;
  metadata?: Record<string, unknown>;
};

function watchMessageAddFrames(page: Page): () => boolean {
  let sent = false;
  page.on("websocket", (socket) => {
    if (!socket.url().endsWith("/ws")) return;
    socket.on("framesent", (event) => {
      try {
        const frame = JSON.parse(event.payload.toString()) as {
          action?: string;
          type?: string;
        };
        if (frame.type === "request" && frame.action === "message.add") sent = true;
      } catch {
        // Ignore non-JSON terminal frames.
      }
    });
  });
  return () => sent;
}

async function createStreamGapFixture(
  apiClient: ApiClient,
  seedData: SeedData,
  backend: BackendContext,
  title: string,
): Promise<StreamGapFixture> {
  const suffix = `${Date.now()}-${Math.random().toString(16).slice(2)}`;
  const signalFile = path.join(backend.tmpDir, `stream-gap-${suffix}.signal`);
  const doneFile = `${signalFile}.done`;
  fs.rmSync(signalFile, { force: true });
  fs.rmSync(doneFile, { force: true });

  let profileId = "";
  let taskId = "";
  let sessionId = "";
  const dispose = async () => {
    if (sessionId) {
      await apiClient.releaseSessionAgentUpdatesStream(sessionId).catch(() => undefined);
    }
    if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
    if (profileId) await apiClient.deleteAgentProfile(profileId, true).catch(() => undefined);
    fs.rmSync(signalFile, { force: true });
    fs.rmSync(doneFile, { force: true });
  };

  try {
    const { agents } = await apiClient.listAgents();
    const agentId = agents.find((agent) => agent.name === "mock-agent")?.id;
    if (!agentId) throw new Error("The generic mock ACP agent is not registered");
    const profile = await apiClient.createAgentProfile(agentId, `Stream gap ${suffix}`, {
      model: "mock-fast",
      env_vars: [{ key: STREAM_GAP_SIGNAL_ENV, value: signalFile }],
    });
    profileId = profile.id;
    const task = await apiClient.createTaskWithAgent(seedData.workspaceId, title, profileId, {
      description: STREAM_GAP_PROMPT,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    taskId = task.id;
    sessionId = task.session_id ?? (await firstSessionId(apiClient, taskId));
    return { taskId, sessionId, signalFile, doneFile, dispose };
  } catch (error) {
    await dispose();
    throw error;
  }
}

async function openStreamGapSession(
  page: Page,
  fixture: StreamGapFixture,
  apiClient: ApiClient,
): Promise<SessionPage> {
  const session = new SessionPage(page);
  await page.goto(`/t/${fixture.taskId}`);
  await session.waitForLoad();
  await waitForAgentMessage(apiClient, fixture.sessionId, STREAM_GAP_FOREGROUND, 90_000);
  await waitForSessionState(apiClient, {
    taskId: fixture.taskId,
    sessionId: fixture.sessionId,
    expectedState: "WAITING_FOR_INPUT",
    message: "waiting for the stream-gap setup turn to settle",
    timeout: 90_000,
  });
  await session.expectChatResponseVisible(STREAM_GAP_FOREGROUND, 0, { timeout: 60_000 });
  await session.waitForDirectInput(30_000);
  return session;
}

async function releaseAndAwaitWakes(
  apiClient: ApiClient,
  fixture: StreamGapFixture,
  session: SessionPage,
  waitForCatchUp: boolean,
): Promise<void> {
  await apiClient.releaseSessionAgentUpdatesStream(fixture.sessionId, { waitForCatchUp });
  await waitForAgentMessage(apiClient, fixture.sessionId, STREAM_GAP_WAKE_ONE, 60_000);
  await waitForAgentMessage(apiClient, fixture.sessionId, STREAM_GAP_WAKE_TWO, 60_000);
  await expect
    .poll(
      async () => {
        const { messages } = await apiClient.listSessionMessages(fixture.sessionId);
        const wakeTurns = messages
          .filter((message) => message.author_type === "agent")
          .filter(
            (message) =>
              message.content.includes(STREAM_GAP_WAKE_ONE) ||
              message.content.includes(STREAM_GAP_WAKE_TWO),
          )
          .map((message) => message.turn_id ?? "");
        if (wakeTurns.length !== 2 || wakeTurns.some((turnId) => !turnId)) return false;
        const { turns } = await apiClient.listSessionTurns(fixture.sessionId);
        return wakeTurns.every((turnId) =>
          turns.some((turn) => turn.id === turnId && Boolean(turn.completed_at)),
        );
      },
      { timeout: 60_000, message: "waiting for both delayed wake turns to complete" },
    )
    .toBe(true);
  await session.expectChatResponseVisible(STREAM_GAP_WAKE_ONE, 0, { timeout: 60_000 });
  await session.expectChatResponseVisible(STREAM_GAP_WAKE_TWO, 0, { timeout: 60_000 });
}

async function readDisplayedTimestamp(page: Page, message: StreamGapMessage): Promise<string> {
  const row = page.locator(`#msg-${message.id}`);
  const timestamp = row.locator("time[datetime]").first();
  if (!(await timestamp.isVisible())) {
    const body =
      message.author_type === "user"
        ? row.getByTestId("user-message-bubble")
        : row.getByTestId("agent-message-highlight");
    await body.first().tap();
  }
  await expect(timestamp).toBeVisible({ timeout: 15_000 });
  const label = (await timestamp.innerText()).trim();
  expect(label).toMatch(/\d{1,2}:\d{2}:\d{2}/);
  return label;
}

function assertMessageChronology(
  messages: StreamGapMessage[],
  ordered: StreamGapMessage[],
  wakeOne: StreamGapMessage,
  wakeTwo: StreamGapMessage,
  user: StreamGapMessage | null,
) {
  expect(wakeOne.turn_id).toBeTruthy();
  expect(wakeTwo.turn_id).toBeTruthy();
  expect(wakeOne.turn_id).not.toBe(wakeTwo.turn_id);
  const wakeOneCreated = Date.parse(wakeOne.created_at ?? "");
  const wakeTwoCreated = Date.parse(wakeTwo.created_at ?? "");
  expect(wakeOneCreated).toBeLessThan(wakeTwoCreated);
  const wakeReply = ordered.at(-1)!;
  if (user) {
    const replyCreated = Date.parse(wakeReply.created_at ?? "");
    const userCreated = Date.parse(user.created_at ?? "");
    expect(wakeTwoCreated).toBeLessThan(userCreated);
    expect(userCreated).toBeLessThanOrEqual(replyCreated);
    expect(
      messages.filter(
        (message) =>
          message.author_type === "user" && message.content.includes(STREAM_GAP_FOLLOWUP),
      ),
    ).toHaveLength(1);
  } else {
    expect(messages.filter((message) => message.author_type === "user")).toHaveLength(1);
  }
  return wakeTwoCreated;
}

function findStreamGapMessage(
  messages: StreamGapMessage[],
  authorType: string,
  text: string,
): StreamGapMessage {
  const found = messages.find(
    (message) => message.author_type === authorType && message.content.includes(text),
  );
  if (!found) throw new Error(`missing ${authorType} message containing ${JSON.stringify(text)}`);
  return found;
}

function resolveConversationMessages(messages: StreamGapMessage[], messageDuringGap: boolean) {
  const wakeOne = findStreamGapMessage(messages, "agent", STREAM_GAP_WAKE_ONE);
  const wakeTwo = findStreamGapMessage(messages, "agent", STREAM_GAP_WAKE_TWO);
  if (!messageDuringGap) return { wakeOne, wakeTwo, user: null, ordered: [wakeOne, wakeTwo] };
  const user = findStreamGapMessage(messages, "user", STREAM_GAP_FOLLOWUP);
  const reply = findStreamGapMessage(messages, "agent", STREAM_GAP_REPLY);
  return { wakeOne, wakeTwo, user, ordered: [wakeOne, wakeTwo, user, reply] };
}

function assertDistinctDisplayedTimes(
  labels: Map<string, string>,
  wakeOneId: string,
  wakeTwoId: string,
  userId: string | null,
) {
  const wakeOneLabel = labels.get(wakeOneId)!;
  const wakeTwoLabel = labels.get(wakeTwoId)!;
  expect(wakeOneLabel).not.toBe(wakeTwoLabel);
  if (!userId) return;
  const userLabel = labels.get(userId)!;
  expect(userLabel).not.toBe(wakeOneLabel);
  expect(userLabel).not.toBe(wakeTwoLabel);
}

function assertNoticeFollowsEachWake(
  messages: StreamGapMessage[],
  domOrder: string[],
  wakes: StreamGapMessage[],
) {
  const notices = messages.filter((message) => message.metadata?.kind === "turn_ended_detached");
  expect(notices).toHaveLength(wakes.length);
  for (const wake of wakes) {
    const notice = notices.find((message) => message.turn_id === wake.turn_id);
    expect(domOrder[domOrder.indexOf(`msg-${wake.id}`) + 1]).toBe(`msg-${notice?.id}`);
  }
}

async function collectConversation(
  page: Page,
  apiClient: ApiClient,
  fixture: StreamGapFixture,
  messageDuringGap: boolean,
) {
  const { messages } = await apiClient.listSessionMessages(fixture.sessionId);
  const { wakeOne, wakeTwo, user, ordered } = resolveConversationMessages(
    messages,
    messageDuringGap,
  );
  const rows = ordered.map((message) => page.locator(`#msg-${message.id}`));
  for (const row of rows) await expect(row).toBeVisible({ timeout: 30_000 });

  const domOrder = await page
    .locator('[id^="msg-"]')
    .evaluateAll((elements) => elements.map((element) => element.id));
  const indexes = ordered.map((message) => domOrder.indexOf(`msg-${message.id}`));
  expect(indexes.every((index) => index >= 0)).toBe(true);
  expect([...indexes].sort((left, right) => left - right)).toEqual(indexes);

  assertNoticeFollowsEachWake(messages, domOrder, [wakeOne, wakeTwo]);

  const labels = new Map<string, string>();
  for (const message of ordered) {
    labels.set(message.id, await readDisplayedTimestamp(page, message));
  }
  assertDistinctDisplayedTimes(labels, wakeOne.id, wakeTwo.id, user?.id ?? null);

  const wakeTwoCreated = assertMessageChronology(messages, ordered, wakeOne, wakeTwo, user);
  const { turns } = await apiClient.listSessionTurns(fixture.sessionId);
  const wakeOneTurn = turns.find((turn) => turn.id === wakeOne.turn_id);
  const wakeTwoTurn = turns.find((turn) => turn.id === wakeTwo.turn_id);
  expect(wakeOneTurn?.completed_at).toBeTruthy();
  expect(wakeTwoTurn?.completed_at).toBeTruthy();
  if (user) {
    const userCreated = Date.parse(user.created_at ?? "");
    expect(Date.parse(wakeOneTurn!.completed_at!)).toBeLessThanOrEqual(userCreated);
    expect(Date.parse(wakeTwoTurn!.completed_at!)).toBeLessThanOrEqual(userCreated);
    expect(wakeTwoCreated).toBeLessThan(userCreated);
  }
  return { ordered, labels };
}

export async function runStreamGapJourney(options: StreamGapJourneyOptions): Promise<void> {
  const { page, apiClient, seedData, backend, prCapture, messageDuringGap, surface } = options;
  await apiClient.saveUserSettings({ message_time_display: "absolute_long" });
  const messageAddSent = messageDuringGap ? watchMessageAddFrames(page) : null;
  const fixture = await createStreamGapFixture(
    apiClient,
    seedData,
    backend,
    `Stream gap ${surface} ${messageDuringGap ? "message" : "recovered"}`,
  );
  try {
    const session = await openStreamGapSession(page, fixture, apiClient);
    const disconnected = await apiClient.disconnectSessionAgentUpdatesStream(fixture.sessionId, {
      hold: true,
    });
    expect(disconnected).toMatchObject({ disconnected: true, held: true });
    fs.writeFileSync(fixture.signalFile, "go");
    await expect
      .poll(() => fs.existsSync(fixture.doneFile), {
        timeout: 45_000,
        message: "waiting for the two mock wakes to reach the agentctl journal",
      })
      .toBe(true);

    if (messageDuringGap) {
      await session.sendMessageViaButton(STREAM_GAP_FOLLOWUP);
      await expect
        .poll(() => messageAddSent?.() ?? false, {
          timeout: 30_000,
          message: "waiting for the user message request to reach the backend during the hold",
        })
        .toBe(true);
      await releaseAndAwaitWakes(apiClient, fixture, session, true);
      await session.expectChatResponseVisible(STREAM_GAP_FOLLOWUP, 0, { timeout: 60_000 });
      await session.expectChatResponseVisible(STREAM_GAP_REPLY, 0, { timeout: 60_000 });
    } else {
      await releaseAndAwaitWakes(apiClient, fixture, session, false);
    }
    await waitForSessionState(apiClient, {
      taskId: fixture.taskId,
      sessionId: fixture.sessionId,
      expectedState: "WAITING_FOR_INPUT",
      message: "waiting for the conversation to settle after catch-up",
      timeout: 60_000,
    });
    await session.waitForChatIdle({ timeout: 30_000, requireEditable: true });
    const beforeReload = await collectConversation(page, apiClient, fixture, messageDuringGap);

    await page.reload();
    await session.waitForLoad();
    await session.waitForDirectInput(30_000);
    const afterReload = await collectConversation(page, apiClient, fixture, messageDuringGap);
    expect(afterReload.ordered.map((message) => message.id)).toEqual(
      beforeReload.ordered.map((message) => message.id),
    );
    expect(Object.fromEntries(afterReload.labels)).toEqual(Object.fromEntries(beforeReload.labels));

    await assertNoDocumentHorizontalOverflow(page, `${surface} stream gap`);
    const lastRow = page.locator(`#msg-${afterReload.ordered.at(-1)!.id}`);
    await lastRow.scrollIntoViewIfNeeded();
    if (surface === "desktop") await lastRow.hover();
    const captureName = `${surface}/${messageDuringGap ? "message-during-gap" : "recovered"}`;
    await prCapture.screenshot(captureName, {
      caption: messageDuringGap
        ? "Two delayed agent turns appear above the user message sent during the gap, unchanged after reload."
        : "Two delayed agent turns appear together without a user message, unchanged after reload.",
    });
  } finally {
    await fixture.dispose();
  }
}
