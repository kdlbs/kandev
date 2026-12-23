import fs from "node:fs/promises";
import { expect, type Page, type TestInfo } from "@playwright/test";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import {
  cleanupDynamicFallbackProfiles,
  createDynamicFallbackProfile,
  expectCurrentCandidate,
  startDynamicFallbackSession,
} from "./dynamic-unclassified-fallback";
import {
  attachTurnFinishedNotificationCapture,
  clearCapturedNotifications,
  getCapturedNotifications,
  type CapturedTurnFinishedNotification,
} from "./notifications-capture";
import { waitForAgentMessage, waitForSessionDone } from "./session";

export const DYNAMIC_FALLBACK_DELIVERY_PROMPT = "/e2e:dynamic-fallback-delivery";
export const DYNAMIC_FALLBACK_DELIVERY_RESPONSE = "Dynamic fallback successor response.";

type SessionMessage = Awaited<ReturnType<ApiClient["listSessionMessages"]>>["messages"][number];
type DeliveryStatus = "blocked" | "delivered";
type FallbackProfile = Awaited<ReturnType<typeof createDynamicFallbackProfile>>;
type FallbackScenarioContext = {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  testInfo: TestInfo;
  profile: FallbackProfile;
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

async function expectTurnFinishedNotifications(page: Page, count: number) {
  const notifications = await getCapturedNotifications(page);
  const finished = notifications.filter(
    (notification) => notification.title === "Agent turn finished",
  );
  expect(finished).toHaveLength(count);
  return finished;
}

function getNewTurnFinishedNotifications(
  notifications: CapturedTurnFinishedNotification[],
  sessionId: string,
  baselineTurnIDs: Set<string>,
) {
  return notifications.filter(
    (notification) =>
      notification.sessionId === sessionId && !baselineTurnIDs.has(notification.occurrenceId ?? ""),
  );
}

async function runAcceptedFallback(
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
  const baseline = await apiClient.listSessionTurns(started.sessionId);
  const baselineTurnIDs = new Set(baseline.turns.map((turn) => turn.id));
  turnFinishedNotifications.length = 0;
  await preventFocusedTaskNotificationSuppression(page);
  await started.session.sendMessageViaButton(DYNAMIC_FALLBACK_DELIVERY_PROMPT);

  const blockedMessage = await waitForSavedMessageStatus(
    apiClient,
    started.sessionId,
    DYNAMIC_FALLBACK_DELIVERY_PROMPT,
    "blocked",
  );
  await expect(
    started.session.activeChat().getByTestId("user-message-delivery-blocked"),
  ).toHaveCount(1);
  await expect(
    started.session.activeChat().getByText(DYNAMIC_FALLBACK_DELIVERY_PROMPT, { exact: true }),
  ).toBeVisible();
  await started.session
    .activeChat()
    .screenshot({ path: testInfo.outputPath(`${device}-blocked.png`) });

  await waitForCandidateInitialize(traceFile);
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
    getNewTurnFinishedNotifications(turnFinishedNotifications, started.sessionId, baselineTurnIDs),
  ).toEqual([]);
  await expectTurnFinishedNotifications(page, 0);

  await fs.writeFile(releaseFile, "release fallback prompt acceptance");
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
    getNewTurnFinishedNotifications(turnFinishedNotifications, started.sessionId, baselineTurnIDs),
  ).toEqual([
    {
      taskId: started.taskId,
      sessionId: started.sessionId,
      occurrenceId: successfulTurn?.id,
    },
  ]);

  const finished = await expectTurnFinishedNotifications(page, 1);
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

async function runRejectedFallback(options: FallbackScenarioContext) {
  const {
    page,
    apiClient,
    seedData,
    testInfo,
    profile,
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
  const baseline = await apiClient.listSessionTurns(started.sessionId);
  const baselineTurnIDs = new Set(baseline.turns.map((turn) => turn.id));
  turnFinishedNotifications.length = 0;
  await preventFocusedTaskNotificationSuppression(page);
  await started.session.sendMessageViaButton(DYNAMIC_FALLBACK_DELIVERY_PROMPT);
  const blockedMessage = await waitForSavedMessageStatus(
    apiClient,
    started.sessionId,
    DYNAMIC_FALLBACK_DELIVERY_PROMPT,
    "blocked",
  );
  await expect(
    started.session.activeChat().getByTestId("user-message-delivery-blocked"),
  ).toHaveCount(1);

  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(started.taskId);
        return sessions.find((session) => session.id === started.sessionId)?.route_state;
      },
      { timeout: 90_000, message: "Waiting for rejected fallback candidate recovery state" },
    )
    .toBe("action_required");
  await expect(
    started.session.activeChat().getByTestId("user-message-delivery-blocked"),
  ).toHaveCount(1);
  await started.session
    .activeChat()
    .screenshot({ path: testInfo.outputPath(`${device}-rejected.png`) });
  const finished = await expectTurnFinishedNotifications(page, 0);
  expect(
    getNewTurnFinishedNotifications(turnFinishedNotifications, started.sessionId, baselineTurnIDs),
  ).toEqual([]);
  const { turns } = await apiClient.listSessionTurns(started.sessionId);
  const failedTurn = turns.find((turn) => turn.id === blockedMessage.turn_id);
  expect(failedTurn?.completed_at).toBeTruthy();
  expect(failedTurn?.metadata?.error_terminated).toBe(true);
  await testInfo.attach(`${device}-rejected-turn-evidence.json`, {
    body: JSON.stringify({
      message_id: blockedMessage.id,
      failed_turn_id: failedTurn?.id,
      failed_turn_error_terminated: failedTurn?.metadata?.error_terminated,
      turn_finished_notification_count: finished.length,
    }),
    contentType: "application/json",
  });

  await page.reload();
  await started.session.waitForLoad();
  await expect(
    started.session.activeChat().getByTestId("user-message-delivery-blocked"),
  ).toHaveCount(1);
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
}

async function createFallbackScenarioSetup(options: {
  apiClient: ApiClient;
  seedData: SeedData;
  testInfo: TestInfo;
  outcome: "accepted" | "rejected";
  device: string;
  notificationProviderIDs: string[];
  dynamicProfileIDs: string[];
  candidateProfileIDs: string[];
}) {
  const {
    apiClient,
    seedData,
    testInfo,
    outcome,
    device,
    notificationProviderIDs,
    dynamicProfileIDs,
    candidateProfileIDs,
  } = options;
  const notificationProviderResponse = await apiClient.rawRequest(
    "POST",
    "/api/v1/notification-providers",
    {
      name: `${device} dynamic fallback delivery ${Date.now()}`,
      type: "local",
      events: ["session.turn_finished"],
    },
  );
  expect(notificationProviderResponse.ok).toBe(true);
  const notificationProvider = (await notificationProviderResponse.json()) as { id: string };
  notificationProviderIDs.push(notificationProvider.id);
  const releaseFile =
    outcome === "accepted" ? testInfo.outputPath("fallback-successor.release") : "";
  const traceFile =
    outcome === "accepted" ? testInfo.outputPath("fallback-successor-acp.jsonl") : "";
  if (releaseFile) await fs.rm(releaseFile, { force: true });
  if (traceFile) await fs.rm(traceFile, { force: true });
  const profile = await createDynamicFallbackProfile(apiClient, seedData, {
    name: `${device} dynamic fallback delivery ${outcome} ${Date.now()}`,
    enabled: false,
    transientOnExhausted: "skip",
    successorModel: "mock-smart",
    successorEnvVars:
      outcome === "accepted"
        ? [
            { key: "E2E_MOCK_AGENT_INITIALIZE_RELEASE_FILE", value: releaseFile },
            { key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: traceFile },
          ]
        : [{ key: "E2E_MOCK_AGENT_REJECT_DYNAMIC_FALLBACK", value: "true" }],
  });
  dynamicProfileIDs.push(profile.dynamicProfile.id);
  candidateProfileIDs.push(profile.secondCandidate.id);
  return { profile, releaseFile, traceFile };
}

export async function runDynamicFallbackDeliveryScenario(options: {
  page: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  testInfo: TestInfo;
  outcome: "accepted" | "rejected";
}) {
  const { page, apiClient, backend, seedData, testInfo, outcome } = options;
  const device = testInfo.project.name.startsWith("mobile") ? "phone" : "desktop";
  const turnFinishedNotifications = attachTurnFinishedNotificationCapture(page);
  const releaseFeature = await backend.useEnv({
    KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
  });
  const dynamicProfileIDs: string[] = [];
  const candidateProfileIDs: string[] = [];
  const taskIDs: string[] = [];
  const notificationProviderIDs: string[] = [];

  try {
    const setup = await createFallbackScenarioSetup({
      apiClient,
      seedData,
      testInfo,
      outcome,
      device,
      notificationProviderIDs,
      dynamicProfileIDs,
      candidateProfileIDs,
    });
    const { profile, releaseFile, traceFile } = setup;
    const onTaskCreated = (taskID: string) => taskIDs.push(taskID);
    const scenarioContext = {
      page,
      apiClient,
      seedData,
      testInfo,
      profile,
      device,
      turnFinishedNotifications,
      onTaskCreated,
    };
    if (outcome === "accepted") {
      await runAcceptedFallback({ ...scenarioContext, releaseFile, traceFile });
    } else {
      await runRejectedFallback(scenarioContext);
    }
  } finally {
    const failures: unknown[] = [];
    for (const taskID of taskIDs) {
      try {
        await apiClient.deleteTask(taskID);
      } catch (error) {
        failures.push(error);
      }
    }
    try {
      await cleanupDynamicFallbackProfiles(apiClient, dynamicProfileIDs, candidateProfileIDs);
    } catch (error) {
      failures.push(error);
    }
    for (const providerID of notificationProviderIDs) {
      try {
        const response = await apiClient.rawRequest(
          "DELETE",
          `/api/v1/notification-providers/${providerID}`,
        );
        if (!response.ok)
          throw new Error(`Notification provider cleanup failed: ${response.status}`);
      } catch (error) {
        failures.push(error);
      }
    }
    try {
      await releaseFeature();
    } catch (error) {
      failures.push(error);
    }
    if (failures.length > 0) {
      throw new AggregateError(failures, "Dynamic fallback delivery cleanup failed");
    }
  }
}
