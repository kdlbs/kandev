import fs from "node:fs/promises";
import { expect, type Page, type TestInfo } from "@playwright/test";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import {
  createDynamicFallbackProfile,
  expectCurrentCandidate,
  startDynamicFallbackSession,
} from "./dynamic-unclassified-fallback";
import {
  clearCapturedNotifications,
  getCapturedNotifications,
  type CapturedTurnFinishedNotification,
} from "./notifications-capture";
import { waitForAgentMessage, waitForSessionDone } from "./session";

export const DYNAMIC_FALLBACK_DELIVERY_PROMPT = "/e2e:dynamic-fallback-delivery";
export const DYNAMIC_FALLBACK_DELIVERY_RESPONSE = "Dynamic fallback successor response.";

type SessionMessage = Awaited<ReturnType<ApiClient["listSessionMessages"]>>["messages"][number];
type DeliveryStatus = "blocked" | "delivered";
export type FallbackProfile = Awaited<ReturnType<typeof createDynamicFallbackProfile>>;
type CandidateTraceEvent = {
  event: string;
  session_id?: string;
  process_id?: string;
  connection_id?: string;
  prompt?: string;
};
export type FallbackScenarioContext = {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  testInfo: TestInfo;
  profile: FallbackProfile;
  traceFile: string;
  device: string;
  turnFinishedNotifications: CapturedTurnFinishedNotification[];
  onTaskCreated: (taskId: string) => void;
};

async function waitForSavedMessageStatus(
  apiClient: ApiClient,
  sessionId: string,
  content: string,
  status: DeliveryStatus,
): Promise<SessionMessage> {
  let message: SessionMessage | undefined;
  await expect
    .poll(
      async () => {
        const { messages } = await apiClient.listSessionMessages(sessionId);
        message = messages.find(
          (candidate) =>
            candidate.author_type === "user" &&
            candidate.content === content &&
            candidate.metadata?.delivery_status === status,
        );
        return message?.metadata?.delivery_status ?? null;
      },
      { timeout: 60_000, message: `Waiting for the saved instruction to become ${status}` },
    )
    .toBe(status);
  if (!message) throw new Error(`The saved instruction never reached delivery status ${status}`);
  return message;
}

async function waitForCandidateInitialize(tracePath: string) {
  await expect
    .poll(
      async () => {
        try {
          return (await fs.readFile(tracePath, "utf8"))
            .split("\n")
            .filter(Boolean)
            .some((line) => (JSON.parse(line) as { event?: string }).event === "initialize");
        } catch {
          return false;
        }
      },
      { timeout: 60_000, message: "Waiting for fallback candidate B to initialize" },
    )
    .toBe(true);
}

async function waitForCandidatePrompt(tracePath: string) {
  let trace: CandidateTraceEvent[] = [];
  await expect
    .poll(
      async () => {
        try {
          trace = (await fs.readFile(tracePath, "utf8"))
            .split("\n")
            .filter(Boolean)
            .map((line) => JSON.parse(line) as CandidateTraceEvent);
        } catch {
          trace = [];
        }
        return trace.filter((event) => event.event === "prompt").length;
      },
      {
        timeout: 60_000,
        message: "Waiting for fallback candidate B to receive the saved instruction",
      },
    )
    .toBe(1);
  return trace;
}

async function waitForSuccessorRouteSignal<T>(options: {
  apiClient: ApiClient;
  taskId: string;
  sessionId: string;
  testInfo: TestInfo;
  wait: () => Promise<T>;
}) {
  try {
    return await options.wait();
  } catch (error) {
    try {
      const [taskSessions, sessionTurns, sessionMessages] = await Promise.all([
        options.apiClient.listTaskSessions(options.taskId),
        options.apiClient.listSessionTurns(options.sessionId),
        options.apiClient.listSessionMessages(options.sessionId),
      ]);
      const session = taskSessions.sessions.find((candidate) => candidate.id === options.sessionId);
      const diagnosticPath = options.testInfo.outputPath("fallback-route-state.json");
      await fs.writeFile(
        diagnosticPath,
        JSON.stringify(
          {
            session: session
              ? {
                  state: session.state,
                  route_state: session.route_state,
                  route_generation: session.route_generation,
                  agent_profile_id: session.agent_profile_id,
                  execution_profile_id: session.execution_profile_id,
                  error_message: session.error_message,
                }
              : null,
            turn_count: sessionTurns.turns.length,
            open_turn_count: sessionTurns.turns.filter((turn) => turn.completed_at == null).length,
            saved_user_messages: sessionMessages.messages
              .filter((message) => message.author_type === "user")
              .map((message) => ({
                id: message.id,
                content: message.content,
                delivery_status: message.metadata?.delivery_status,
              })),
          },
          null,
          2,
        ),
      );
      await options.testInfo.attach("fallback-route-state.json", {
        path: diagnosticPath,
        contentType: "application/json",
      });
    } catch {
      // The original route-signal timeout is the primary test failure.
    }
    throw error;
  }
}

async function expectActiveFirstCandidate(
  apiClient: ApiClient,
  taskId: string,
  sessionId: string,
  profile: FallbackProfile,
) {
  const session = await expectCurrentCandidate(
    apiClient,
    taskId,
    sessionId,
    profile.dynamicProfile.id,
    profile.firstCandidate.id,
  );
  expect(session?.route_generation).toBeGreaterThan(0);
  expect(session?.route_state).toBe("active");
  return session;
}

async function startReadyFallbackSession(options: {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  profileId: string;
  title: string;
  onTaskCreated: (taskId: string) => void;
}) {
  const { page, apiClient, seedData, profileId, title, onTaskCreated } = options;
  const started = await startDynamicFallbackSession(
    page,
    apiClient,
    seedData,
    {
      title,
      prompt: "Prepare the fallback delivery session.",
      profileId,
    },
    onTaskCreated,
  );
  await waitForSessionDone(
    apiClient,
    started.taskId,
    started.sessionId,
    "initial candidate settled",
  );
  return started;
}

async function preventFocusedTaskNotificationSuppression(page: Page) {
  await page.evaluate(() => {
    Object.defineProperty(document, "hasFocus", {
      configurable: true,
      value: () => false,
    });
  });
  await clearCapturedNotifications(page);
}

async function getTurnFinishedNotifications(page: Page, baselineCount: number) {
  const notifications = await getCapturedNotifications(page);
  return notifications
    .slice(baselineCount)
    .filter((notification) => notification.title === "Agent turn finished");
}

async function expectTurnFinishedNotifications(page: Page, baselineCount: number, count: number) {
  await expect
    .poll(async () => (await getTurnFinishedNotifications(page, baselineCount)).length)
    .toBe(count);
  return getTurnFinishedNotifications(page, baselineCount);
}

function getNewTurnFinishedNotifications(
  notifications: CapturedTurnFinishedNotification[],
  baselineCount: number,
  sessionId: string,
  baselineTurnIDs: Set<string>,
) {
  return notifications
    .slice(baselineCount)
    .filter(
      (notification) =>
        notification.sessionId === sessionId &&
        notification.occurrenceId !== undefined &&
        !baselineTurnIDs.has(notification.occurrenceId),
    );
}

async function expectNoNewTurnFinishedNotificationDuringWindow(
  notifications: CapturedTurnFinishedNotification[],
  baselineCount: number,
  sessionId: string,
  baselineTurnIDs: Set<string>,
  windowMs: number,
) {
  const startedAt = Date.now();
  await expect
    .poll(
      () => {
        const newNotifications = getNewTurnFinishedNotifications(
          notifications,
          baselineCount,
          sessionId,
          baselineTurnIDs,
        );
        if (newNotifications.length > 0) return newNotifications.length;
        return Date.now() - startedAt >= windowMs ? 0 : -1;
      },
      {
        interval: 100,
        timeout: windowMs + 1_000,
        message: `Waiting ${windowMs}ms for unexpected turn-finished notifications`,
      },
    )
    .toBe(0);
}

export async function runAcceptedFallback(
  options: FallbackScenarioContext & { releaseFile: string; traceFile: string },
) {
  const {
    page,
    apiClient,
    seedData,
    testInfo,
    profile,
    releaseFile,
    traceFile,
    device,
    turnFinishedNotifications,
    onTaskCreated,
  } = options;
  const started = await startReadyFallbackSession({
    page,
    apiClient,
    seedData,
    profileId: profile.dynamicProfile.id,
    title: `${device} accepted fallback`,
    onTaskCreated,
  });
  expect(profile.firstCandidate.id).not.toBe(seedData.agentProfileId);
  await expectActiveFirstCandidate(apiClient, started.taskId, started.sessionId, profile);
  const baseline = await apiClient.listSessionTurns(started.sessionId);
  const baselineTurnIDs = new Set(baseline.turns.map((turn) => turn.id));
  const turnFinishedBaseline = turnFinishedNotifications.length;
  const composer = started.session
    .activeChat()
    .locator('.tiptap.ProseMirror[contenteditable="true"]')
    .first();
  await expect(composer).toBeVisible();
  await composer.evaluate((element) => {
    (element as HTMLElement).dataset.e2eComposerNode = "kept";
  });
  await preventFocusedTaskNotificationSuppression(page);
  const browserNotificationBaseline = (await getCapturedNotifications(page)).length;
  await started.session.sendMessageViaButton(DYNAMIC_FALLBACK_DELIVERY_PROMPT);

  const blockedMessage = await waitForSavedMessageStatus(
    apiClient,
    started.sessionId,
    DYNAMIC_FALLBACK_DELIVERY_PROMPT,
    "blocked",
  );
  const blockedBadge = started.session.activeChat().getByTestId("user-message-delivery-blocked");
  await expect(blockedBadge).toHaveCount(1);
  await expect(
    started.session.activeChat().getByText(DYNAMIC_FALLBACK_DELIVERY_PROMPT, { exact: true }),
  ).toBeVisible();
  await started.session
    .activeChat()
    .screenshot({ path: testInfo.outputPath(`${device}-blocked.png`) });

  await waitForSuccessorRouteSignal({
    apiClient,
    taskId: started.taskId,
    sessionId: started.sessionId,
    testInfo,
    wait: () => waitForCandidateInitialize(traceFile),
  });
  await expectCurrentCandidate(
    apiClient,
    started.taskId,
    started.sessionId,
    profile.dynamicProfile.id,
    profile.secondCandidate.id,
  );
  await expect
    .poll(async () => {
      const { messages } = await apiClient.listSessionMessages(started.sessionId);
      return messages.find((candidate) => candidate.id === blockedMessage.id)?.metadata
        ?.delivery_status;
    })
    .toBe("blocked");
  expect(
    getNewTurnFinishedNotifications(
      turnFinishedNotifications,
      turnFinishedBaseline,
      started.sessionId,
      baselineTurnIDs,
    ),
  ).toEqual([]);
  expect(await getTurnFinishedNotifications(page, browserNotificationBaseline)).toEqual([]);

  const successorNotification = expect
    .poll(
      () =>
        getNewTurnFinishedNotifications(
          turnFinishedNotifications,
          turnFinishedBaseline,
          started.sessionId,
          baselineTurnIDs,
        ).find((notification) => notification.occurrenceId !== undefined) ?? null,
      { timeout: 60_000, message: "Waiting for the accepted successor notification" },
    )
    .not.toBeNull();
  await fs.writeFile(releaseFile, "release fallback prompt acceptance");
  await successorNotification;
  const deliveredMessage = await waitForSavedMessageStatus(
    apiClient,
    started.sessionId,
    DYNAMIC_FALLBACK_DELIVERY_PROMPT,
    "delivered",
  );
  expect(deliveredMessage.id).toBe(blockedMessage.id);
  await waitForAgentMessage(
    apiClient,
    started.sessionId,
    DYNAMIC_FALLBACK_DELIVERY_RESPONSE,
    60_000,
  );
  await waitForSessionDone(
    apiClient,
    started.taskId,
    started.sessionId,
    "fallback successor settled",
  );
  await expect(
    started.session.activeChat().getByTestId("user-message-delivery-blocked"),
  ).toHaveCount(0);
  await expect(
    started.session.activeChat().getByText(DYNAMIC_FALLBACK_DELIVERY_RESPONSE, { exact: true }),
  ).toBeVisible();
  await expect(composer).toHaveAttribute("data-e2e-composer-node", "kept");
  await started.session
    .activeChat()
    .screenshot({ path: testInfo.outputPath(`${device}-accepted.png`) });

  const { messages } = await apiClient.listSessionMessages(started.sessionId);
  const matchingMessages = messages.filter(
    (candidate) =>
      candidate.author_type === "user" && candidate.content === DYNAMIC_FALLBACK_DELIVERY_PROMPT,
  );
  expect(matchingMessages).toHaveLength(1);
  expect(matchingMessages[0]?.id).toBe(blockedMessage.id);
  const { turns } = await apiClient.listSessionTurns(started.sessionId);
  const newTurns = turns.filter((turn) => !baselineTurnIDs.has(turn.id));
  expect(newTurns).toHaveLength(2);
  const failedTurn = newTurns.find((turn) => turn.id === blockedMessage.turn_id);
  expect(failedTurn?.completed_at).toBeTruthy();
  expect(failedTurn?.metadata?.error_terminated).toBe(true);
  const successfulTurn = newTurns.find((turn) => turn.id !== failedTurn?.id);
  expect(successfulTurn?.completed_at).toBeTruthy();
  expect(successfulTurn?.metadata?.error_terminated).not.toBe(true);
  expect(
    getNewTurnFinishedNotifications(
      turnFinishedNotifications,
      turnFinishedBaseline,
      started.sessionId,
      baselineTurnIDs,
    ),
  ).toEqual([
    {
      taskId: started.taskId,
      sessionId: started.sessionId,
      occurrenceId: successfulTurn?.id,
    },
  ]);

  const finished = await expectTurnFinishedNotifications(page, browserNotificationBaseline, 1);
  await testInfo.attach(`${device}-accepted-turn-evidence.json`, {
    body: JSON.stringify({
      message_id: blockedMessage.id,
      failed_turn_id: failedTurn?.id,
      failed_turn_error_terminated: failedTurn?.metadata?.error_terminated,
      successful_turn_id: successfulTurn?.id,
      turn_finished_notification_count: finished.length,
    }),
    contentType: "application/json",
  });

  await page.reload();
  await started.session.waitForLoad();
  await expect(
    started.session.activeChat().getByText(DYNAMIC_FALLBACK_DELIVERY_PROMPT, { exact: true }),
  ).toBeVisible();
  await expect(
    started.session.activeChat().getByTestId("user-message-delivery-blocked"),
  ).toHaveCount(0);
  await started.session
    .activeChat()
    .screenshot({ path: testInfo.outputPath(`${device}-reloaded.png`) });
  const afterReload = await waitForSavedMessageStatus(
    apiClient,
    started.sessionId,
    DYNAMIC_FALLBACK_DELIVERY_PROMPT,
    "delivered",
  );
  expect(afterReload.id).toBe(blockedMessage.id);
}

export async function runHeldFallback(
  options: FallbackScenarioContext & { releaseFile: string; promptReleaseFile: string },
) {
  const state = await startHeldFallback(options);
  const working = await assertHeldFallbackWorking(options, state);
  await finishHeldFallback(options, state, working);
}

type HeldFallbackState = {
  started: Awaited<ReturnType<typeof startReadyFallbackSession>>;
  blockedMessage: SessionMessage;
  baselineTurnIDs: Set<string>;
  turnFinishedBaseline: number;
  browserNotificationBaseline: number;
};

async function startHeldFallback(
  options: FallbackScenarioContext & { releaseFile: string; promptReleaseFile: string },
): Promise<HeldFallbackState> {
  const {
    page,
    apiClient,
    seedData,
    profile,
    testInfo,
    releaseFile,
    traceFile,
    device,
    turnFinishedNotifications,
    onTaskCreated,
  } = options;
  const started = await startReadyFallbackSession({
    page,
    apiClient,
    seedData,
    profileId: profile.dynamicProfile.id,
    title: `${device} held fallback`,
    onTaskCreated,
  });
  expect(profile.firstCandidate.id).not.toBe(seedData.agentProfileId);
  await expectActiveFirstCandidate(apiClient, started.taskId, started.sessionId, profile);
  const baseline = await apiClient.listSessionTurns(started.sessionId);
  const baselineTurnIDs = new Set(baseline.turns.map((turn) => turn.id));
  const turnFinishedBaseline = turnFinishedNotifications.length;
  await preventFocusedTaskNotificationSuppression(page);
  const browserNotificationBaseline = (await getCapturedNotifications(page)).length;
  await started.session.sendMessageViaButton(DYNAMIC_FALLBACK_DELIVERY_PROMPT);

  const blockedMessage = await waitForSavedMessageStatus(
    apiClient,
    started.sessionId,
    DYNAMIC_FALLBACK_DELIVERY_PROMPT,
    "blocked",
  );
  const chat = started.session.activeChat();
  const blockedBadge = chat.getByTestId("user-message-delivery-blocked");
  await expect(blockedBadge).toHaveCount(1);

  await waitForSuccessorRouteSignal({
    apiClient,
    taskId: started.taskId,
    sessionId: started.sessionId,
    testInfo,
    wait: () => waitForCandidateInitialize(traceFile),
  });
  await expectCurrentCandidate(
    apiClient,
    started.taskId,
    started.sessionId,
    profile.dynamicProfile.id,
    profile.secondCandidate.id,
  );
  await fs.writeFile(releaseFile, "release fallback candidate initialization");
  const successorTrace = await waitForCandidatePrompt(traceFile);
  expect(successorTrace.filter((event) => event.event === "initialize")).toHaveLength(1);
  expect(successorTrace.filter((event) => event.event === "session_new")).toHaveLength(1);
  expect(successorTrace.filter((event) => event.event === "prompt")).toMatchObject([
    { prompt: expect.stringContaining(DYNAMIC_FALLBACK_DELIVERY_PROMPT) },
  ]);

  return {
    started,
    blockedMessage,
    baselineTurnIDs,
    turnFinishedBaseline,
    browserNotificationBaseline,
  };
}

async function assertHeldFallbackWorking(
  options: FallbackScenarioContext,
  state: HeldFallbackState,
) {
  const { page, apiClient, testInfo, device, turnFinishedNotifications } = options;
  const {
    started,
    blockedMessage,
    baselineTurnIDs,
    turnFinishedBaseline,
    browserNotificationBaseline,
  } = state;
  const chat = started.session.activeChat();
  const blockedBadge = chat.getByTestId("user-message-delivery-blocked");
  const workingMessage = await waitForSavedMessageStatus(
    apiClient,
    started.sessionId,
    DYNAMIC_FALLBACK_DELIVERY_PROMPT,
    "delivered",
  );
  expect(workingMessage.id).toBe(blockedMessage.id);
  await waitForAgentMessage(
    apiClient,
    started.sessionId,
    DYNAMIC_FALLBACK_DELIVERY_RESPONSE,
    60_000,
  );
  await expect(blockedBadge).toHaveCount(0);
  await expect(chat.getByText(DYNAMIC_FALLBACK_DELIVERY_RESPONSE, { exact: false })).toBeVisible();

  const turnsWhileWorking = await apiClient.listSessionTurns(started.sessionId);
  const successorTurn = turnsWhileWorking.turns.find(
    (turn) => !baselineTurnIDs.has(turn.id) && turn.id !== blockedMessage.turn_id,
  );
  expect(successorTurn?.id).toBeTruthy();
  expect(successorTurn?.completed_at ?? null).toBeNull();
  expect(
    getNewTurnFinishedNotifications(
      turnFinishedNotifications,
      turnFinishedBaseline,
      started.sessionId,
      baselineTurnIDs,
    ),
  ).toEqual([]);
  expect(await getTurnFinishedNotifications(page, browserNotificationBaseline)).toEqual([]);
  await started.session
    .activeChat()
    .screenshot({ path: testInfo.outputPath(`${device}-working-before-completion.png`) });

  await page.reload();
  await started.session.waitForLoad();
  await expect(
    started.session.activeChat().getByText(DYNAMIC_FALLBACK_DELIVERY_PROMPT, { exact: true }),
  ).toBeVisible();
  await expect(
    started.session.activeChat().getByTestId("user-message-delivery-blocked"),
  ).toHaveCount(0);
  await expect(
    started.session.activeChat().getByText(DYNAMIC_FALLBACK_DELIVERY_RESPONSE, { exact: false }),
  ).toBeVisible();
  const afterReload = await waitForSavedMessageStatus(
    apiClient,
    started.sessionId,
    DYNAMIC_FALLBACK_DELIVERY_PROMPT,
    "delivered",
  );
  expect(afterReload.id).toBe(blockedMessage.id);
  const turnsAfterReload = await apiClient.listSessionTurns(started.sessionId);
  expect(
    turnsAfterReload.turns.find((turn) => turn.id === successorTurn?.id)?.completed_at ?? null,
  ).toBeNull();
  await started.session
    .activeChat()
    .screenshot({ path: testInfo.outputPath(`${device}-working-reloaded-before-completion.png`) });
  await expectNoNewTurnFinishedNotificationDuringWindow(
    turnFinishedNotifications,
    turnFinishedBaseline,
    started.sessionId,
    baselineTurnIDs,
    1_000,
  );
  expect(await getTurnFinishedNotifications(page, browserNotificationBaseline)).toEqual([]);

  return { afterReload, successorTurn, turnsAfterReload };
}

async function finishHeldFallback(
  options: FallbackScenarioContext & { promptReleaseFile: string },
  state: HeldFallbackState,
  working: Awaited<ReturnType<typeof assertHeldFallbackWorking>>,
) {
  const { apiClient, testInfo, device, promptReleaseFile, turnFinishedNotifications } = options;
  const { started, blockedMessage, baselineTurnIDs, turnFinishedBaseline } = state;
  const { afterReload, successorTurn, turnsAfterReload } = working;
  const successorNotification = expect
    .poll(
      () =>
        getNewTurnFinishedNotifications(
          turnFinishedNotifications,
          turnFinishedBaseline,
          started.sessionId,
          baselineTurnIDs,
        ).find((notification) => notification.occurrenceId === successorTurn?.id) ?? null,
      { timeout: 60_000, message: "Waiting for the held successor's finished notification" },
    )
    .not.toBeNull();
  await fs.writeFile(promptReleaseFile, "release successful fallback prompt");
  await successorNotification;
  await waitForSessionDone(
    apiClient,
    started.taskId,
    started.sessionId,
    "held fallback successor settled",
  );

  const finalTurns = await apiClient.listSessionTurns(started.sessionId);
  const finalSuccessorTurn = finalTurns.turns.find((turn) => turn.id === successorTurn?.id);
  expect(finalSuccessorTurn?.completed_at).toBeTruthy();
  expect(
    getNewTurnFinishedNotifications(
      turnFinishedNotifications,
      turnFinishedBaseline,
      started.sessionId,
      baselineTurnIDs,
    ),
  ).toEqual([
    {
      taskId: started.taskId,
      sessionId: started.sessionId,
      occurrenceId: successorTurn?.id,
    },
  ]);

  const evidencePath = testInfo.outputPath(`${device}-held-turn-evidence.json`);
  await fs.writeFile(
    evidencePath,
    JSON.stringify(
      {
        message_id: blockedMessage.id,
        reloaded_message_id: afterReload.id,
        successor_turn_id: successorTurn?.id,
        turn_completed_before_release: turnsAfterReload.turns.find(
          (turn) => turn.id === successorTurn?.id,
        )?.completed_at,
        turn_finished_notifications_before_release: 0,
        turn_finished_notifications_after_release: 1,
      },
      null,
      2,
    ),
  );
  await testInfo.attach(`${device}-held-turn-evidence.json`, {
    path: evidencePath,
    contentType: "application/json",
  });
}

function assertRejectedFallbackTurnPair(
  turns: Awaited<ReturnType<ApiClient["listSessionTurns"]>>["turns"],
  baselineTurnIDs: Set<string>,
  failedTurnID: SessionMessage["turn_id"],
) {
  const newTurns = turns.filter((turn) => !baselineTurnIDs.has(turn.id));
  expect(newTurns).toHaveLength(2);
  const failedTurn = turns.find((turn) => turn.id === failedTurnID);
  expect(failedTurn?.completed_at).toBeTruthy();
  expect(failedTurn?.metadata?.error_terminated).toBe(true);
  const rejectedSuccessorTurn = newTurns.find((turn) => turn.id !== failedTurnID);
  expect(rejectedSuccessorTurn?.id).toBeTruthy();
  expect(rejectedSuccessorTurn?.id).not.toBe(failedTurn?.id);
  expect(rejectedSuccessorTurn?.completed_at).toBeTruthy();
  expect(rejectedSuccessorTurn?.metadata?.error_terminated).toBe(true);
  return { failedTurn, rejectedSuccessorTurn };
}

export async function runRejectedFallback(options: FallbackScenarioContext) {
  const {
    page,
    apiClient,
    seedData,
    testInfo,
    profile,
    traceFile,
    device,
    turnFinishedNotifications,
    onTaskCreated,
  } = options;
  const started = await startReadyFallbackSession({
    page,
    apiClient,
    seedData,
    profileId: profile.dynamicProfile.id,
    title: `${device} rejected fallback`,
    onTaskCreated,
  });
  expect(profile.firstCandidate.id).not.toBe(seedData.agentProfileId);
  await expectActiveFirstCandidate(apiClient, started.taskId, started.sessionId, profile);
  const baseline = await apiClient.listSessionTurns(started.sessionId);
  const baselineTurnIDs = new Set(baseline.turns.map((turn) => turn.id));
  const turnFinishedBaseline = turnFinishedNotifications.length;
  await preventFocusedTaskNotificationSuppression(page);
  const browserNotificationBaseline = (await getCapturedNotifications(page)).length;
  await started.session.sendMessageViaButton(DYNAMIC_FALLBACK_DELIVERY_PROMPT);
  const blockedMessage = await waitForSavedMessageStatus(
    apiClient,
    started.sessionId,
    DYNAMIC_FALLBACK_DELIVERY_PROMPT,
    "blocked",
  );
  const blockedBadge = started.session.activeChat().getByTestId("user-message-delivery-blocked");
  await expect(blockedBadge).toHaveCount(1);

  const successorTrace = await waitForSuccessorRouteSignal({
    apiClient,
    taskId: started.taskId,
    sessionId: started.sessionId,
    testInfo,
    wait: () => waitForCandidatePrompt(traceFile),
  });
  expect(successorTrace.filter((event) => event.event === "initialize")).toHaveLength(1);
  expect(successorTrace.filter((event) => event.event === "session_new")).toHaveLength(1);
  expect(successorTrace.filter((event) => event.event === "prompt")).toMatchObject([
    { prompt: expect.stringContaining(DYNAMIC_FALLBACK_DELIVERY_PROMPT) },
  ]);

  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(started.taskId);
        return sessions.find((session) => session.id === started.sessionId)?.route_state;
      },
      { timeout: 90_000, message: "Waiting for rejected fallback candidate recovery state" },
    )
    .toBe("action_required");
  await expectCurrentCandidate(
    apiClient,
    started.taskId,
    started.sessionId,
    profile.dynamicProfile.id,
    profile.secondCandidate.id,
  );
  const blockedAfterRejection = await waitForSavedMessageStatus(
    apiClient,
    started.sessionId,
    DYNAMIC_FALLBACK_DELIVERY_PROMPT,
    "blocked",
  );
  expect(blockedAfterRejection.id).toBe(blockedMessage.id);
  await blockedBadge.scrollIntoViewIfNeeded();
  await started.session
    .activeChat()
    .screenshot({ path: testInfo.outputPath(`${device}-rejected.png`) });
  const { turns } = await apiClient.listSessionTurns(started.sessionId);
  const { failedTurn, rejectedSuccessorTurn } = assertRejectedFallbackTurnPair(
    turns,
    baselineTurnIDs,
    blockedMessage.turn_id,
  );

  await expectNoNewTurnFinishedNotificationDuringWindow(
    turnFinishedNotifications,
    turnFinishedBaseline,
    started.sessionId,
    baselineTurnIDs,
    1_000,
  );
  const finished = await expectTurnFinishedNotifications(page, browserNotificationBaseline, 0);
  expect(
    getNewTurnFinishedNotifications(
      turnFinishedNotifications,
      turnFinishedBaseline,
      started.sessionId,
      baselineTurnIDs,
    ),
  ).toEqual([]);

  await page.reload();
  await started.session.waitForLoad();
  const blockedBadgeAfterReload = started.session
    .activeChat()
    .getByTestId("user-message-delivery-blocked");
  await expect(blockedBadgeAfterReload).toHaveCount(1);
  await blockedBadgeAfterReload.scrollIntoViewIfNeeded();
  await started.session
    .activeChat()
    .screenshot({ path: testInfo.outputPath(`${device}-rejected-reloaded.png`) });
  const stored = await waitForSavedMessageStatus(
    apiClient,
    started.sessionId,
    DYNAMIC_FALLBACK_DELIVERY_PROMPT,
    "blocked",
  );
  expect(stored.id).toBe(blockedMessage.id);
  const { messages } = await apiClient.listSessionMessages(started.sessionId);
  const savedInstructions = messages.filter(
    (candidate) =>
      candidate.author_type === "user" && candidate.content === DYNAMIC_FALLBACK_DELIVERY_PROMPT,
  );
  expect(savedInstructions).toHaveLength(1);
  const rejectedTurnEvidence = {
    message_id: blockedMessage.id,
    stored_after_reload_id: stored.id,
    saved_instruction_count: savedInstructions.length,
    seeded_profile_id: seedData.agentProfileId,
    initial_candidate_profile_id: profile.firstCandidate.id,
    initial_candidate_isolated: profile.firstCandidate.id !== seedData.agentProfileId,
    failed_turn_id: failedTurn?.id,
    failed_turn_error_terminated: failedTurn?.metadata?.error_terminated,
    successor_profile_id: profile.secondCandidate.id,
    rejected_successor_turn_id: rejectedSuccessorTurn?.id,
    successor_turn_error_terminated: rejectedSuccessorTurn?.metadata?.error_terminated,
    successor_trace: successorTrace.map(({ event, session_id, process_id, prompt }) => ({
      event,
      session_id,
      process_id,
      ...(prompt === undefined ? {} : { prompt }),
    })),
    turn_finished_notification_count: finished.length,
  };
  const rejectedTurnEvidencePath = testInfo.outputPath(`${device}-rejected-turn-evidence.json`);
  await fs.writeFile(rejectedTurnEvidencePath, JSON.stringify(rejectedTurnEvidence, null, 2));
  await testInfo.attach(`${device}-rejected-turn-evidence.json`, {
    path: rejectedTurnEvidencePath,
    contentType: "application/json",
  });
}
