import fs from "node:fs";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import { pollUntil } from "./poll-until";
import { waitForSessionState } from "./session";
import {
  createClaudeNotificationFixture,
  promptCount,
  releaseFollowUp,
  singleSettledWorkload,
  type NotificationFixture,
} from "./claude-notification-recovery";
import { readMockACPTrace, type MockACPTrace } from "./transient-turn-runtime-continuity";
import type { PrAssetCapture } from "./pr-asset-capture";
import { dwell } from "./causal-waits";
import { SessionPage } from "../pages/session-page";

const WAKE_PARENT_REPLY = "Background wake job is running.";
const WAKE_PERMISSION_TITLE = "Read background log";
const WAKE_FORM_PROMPT = "Continue reading?";
const SIMPLE_PROMPT = "/e2e:simple-message";
const SIMPLE_RESPONSE = "This is a simple mock response for e2e testing.";

function viewportSurface(page: Page): "phone" | "desktop" {
  return (page.viewportSize()?.width ?? 0) < 768 ? "phone" : "desktop";
}

async function activate(locator: Locator, page: Page): Promise<void> {
  if (viewportSurface(page) === "phone") await locator.tap();
  else await locator.click();
}

async function createWakeFixture(
  apiClient: ApiClient,
  seedData: SeedData,
  releaseFile: string,
  command: string,
  title: string,
): Promise<NotificationFixture> {
  return createClaudeNotificationFixture(apiClient, seedData, releaseFile, command, title);
}

async function openWakeTaskWithClient(
  testPage: Page,
  apiClient: ApiClient,
  fixture: NotificationFixture,
): Promise<SessionPage> {
  const session = new SessionPage(testPage);
  await testPage.goto(`/t/${fixture.taskId}`);
  await session.waitForLoad();
  await session.expectChatResponseVisible(WAKE_PARENT_REPLY);
  await waitForSessionState(apiClient, {
    taskId: fixture.taskId,
    sessionId: fixture.sessionId,
    expectedState: "WAITING_FOR_INPUT",
    message: "waiting for the wake-up parent prompt to settle",
    timeout: 30_000,
  });
  return session;
}

async function waitForWakeTrace(
  fixture: NotificationFixture,
  event: string,
  value?: string,
): Promise<MockACPTrace> {
  return pollUntil(
    () => {
      if (!fs.existsSync(fixture.tracePath)) return [];
      return readMockACPTrace(fixture.tracePath);
    },
    (records) =>
      records.some(
        (record) => record.event === event && (value === undefined || record.value === value),
      ),
    30_000,
    `waiting for wake trace ${event}${value ? `=${value}` : ""}`,
  ).then(
    (records) =>
      records.find(
        (record) => record.event === event && (value === undefined || record.value === value),
      )!,
  );
}

function wakeTraceRecords(fixture: NotificationFixture): MockACPTrace[] {
  if (!fs.existsSync(fixture.tracePath)) return [];
  return readMockACPTrace(fixture.tracePath);
}

function traceCount(fixture: NotificationFixture, event: string, value?: string): number {
  return wakeTraceRecords(fixture).filter(
    (record) => record.event === event && (value === undefined || record.value === value),
  ).length;
}

async function waitForPermissionPending(
  session: SessionPage,
  apiClient: ApiClient,
  fixture: NotificationFixture,
): Promise<Locator> {
  const message = session
    .activeChat()
    .getByTestId("permission-request-message")
    .filter({ hasText: WAKE_PERMISSION_TITLE });
  await expect(message).toHaveCount(1, { timeout: 30_000 });
  await expect(message.getByTestId("permission-action-row")).toHaveCount(1, { timeout: 30_000 });
  await expect(message.getByTestId("permission-approve")).toHaveCount(1);
  await expect(message.getByTestId("permission-reject")).toHaveCount(1);
  await waitForWakeTrace(fixture, "wake_permission_request");
  return message;
}

async function captureIfAvailable(
  locator: Locator,
  prCapture: PrAssetCapture | undefined,
  name: string,
  caption: string,
): Promise<void> {
  if (!prCapture) return;
  await locator.scrollIntoViewIfNeeded();
  await prCapture.screenshot(name, { caption });
}

function preserveWakeTrace(fixture: NotificationFixture, name: string): void {
  const outputDir = process.env.KANDEV_E2E_WAKE_TRACE_DIR;
  if (!outputDir || !fs.existsSync(fixture.tracePath)) return;
  fs.mkdirSync(outputDir, { recursive: true });
  fs.copyFileSync(fixture.tracePath, path.join(outputDir, `${name}.jsonl`));
}

async function reloadAndWaitIdle(
  testPage: Page,
  apiClient: ApiClient,
  session: SessionPage,
  fixture: NotificationFixture,
): Promise<void> {
  await testPage.reload();
  await session.waitForLoad();
  await session.waitForDirectInput(30_000);
  await waitForSessionState(apiClient, {
    taskId: fixture.taskId,
    sessionId: fixture.sessionId,
    expectedState: "WAITING_FOR_INPUT",
    message: "waiting for the reloaded wake cycle to stay settled",
    timeout: 30_000,
  });
}

async function expectWakeApprovalAndQuestion(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  releaseFile: string,
  prCapture?: PrAssetCapture,
): Promise<void> {
  const surface = viewportSurface(testPage);
  const fixture = await createWakeFixture(
    apiClient,
    seedData,
    releaseFile,
    "/claude-wake-requests",
    `Claude wake requests ${Date.now()}`,
  );
  try {
    const session = await openWakeTaskWithClient(testPage, apiClient, fixture);
    releaseFollowUp(fixture);
    const permissionMessage = await waitForPermissionPending(session, apiClient, fixture);
    await captureIfAvailable(
      permissionMessage,
      prCapture,
      `${surface}-permission`,
      "Wake-up permission request exposes the normal approval controls.",
    );
    await activate(permissionMessage.getByTestId("permission-approve"), testPage);
    await expect(permissionMessage.getByTestId("permission-action-row")).toHaveCount(0, {
      timeout: 30_000,
    });

    const overlay = session.clarificationOverlay();
    await expect(overlay).toBeVisible({ timeout: 30_000 });
    await expect(overlay).toContainText(WAKE_FORM_PROMPT);
    await captureIfAvailable(
      overlay,
      prCapture,
      `${surface}-question`,
      "Wake-up form question remains answerable through the existing clarification controls.",
    );
    await activate(session.clarificationOption("yes"), testPage);
    await session.submitClarification();
    await expect(overlay).not.toBeVisible({ timeout: 30_000 });
    await waitForSessionState(apiClient, {
      taskId: fixture.taskId,
      sessionId: fixture.sessionId,
      expectedState: "WAITING_FOR_INPUT",
      message: "waiting for the wake approval and question cycle to settle",
      timeout: 60_000,
    });
    await session.waitForChatIdle({ timeout: 30_000, requireEditable: true });
    await waitForWakeTrace(fixture, "wake_permission_response", "selected:allow");
    await waitForWakeTrace(fixture, "wake_form_response", "accept:yes");
    expect(traceCount(fixture, "wake_permission_request")).toBe(1);
    expect(traceCount(fixture, "wake_form_request")).toBe(1);
    expect(promptCount(fixture, "/claude-wake-requests")).toBe(1);
    await expect(
      session.activeChat().getByTestId("permission-request-message").filter({
        hasText: WAKE_PERMISSION_TITLE,
      }),
    ).toHaveCount(0);
    await singleSettledWorkload(apiClient, fixture);

    await reloadAndWaitIdle(testPage, apiClient, session, fixture);
    await expect(
      session.activeChat().getByTestId("permission-request-message").filter({
        hasText: WAKE_PERMISSION_TITLE,
      }),
    ).toHaveCount(0);
    await expect(session.activeChat().getByTestId("permission-action-row")).toHaveCount(0);
    await expect(session.activeChat().getByText(WAKE_PARENT_REPLY).first()).toBeVisible();
    await captureIfAvailable(
      session.activeChat(),
      prCapture,
      `${surface}-settled`,
      "Reloaded wake history is settled without stale permission controls.",
    );
    preserveWakeTrace(fixture, `${surface}-approval-question`);
  } finally {
    await fixture.dispose();
  }
}

async function expectWakeQueuedFollowUp(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  releaseFile: string,
): Promise<void> {
  const fixture = await createWakeFixture(
    apiClient,
    seedData,
    releaseFile,
    "/claude-wake-queue",
    `Claude wake queue ${Date.now()}`,
  );
  try {
    const session = await openWakeTaskWithClient(testPage, apiClient, fixture);
    releaseFollowUp(fixture);
    const permissionMessage = await waitForPermissionPending(session, apiClient, fixture);
    const identity = await apiClient.getQueueSessionIdentity(fixture.taskId, fixture.sessionId);
    await apiClient.setQueueAutoRun(identity, false);
    await apiClient.queueMessage(identity, SIMPLE_PROMPT);
    await expect.poll(async () => (await apiClient.getQueueStatus(identity)).count).toBe(1);
    const started = await apiClient.setQueueAutoRun(identity, true);
    expect(started.dispatched).toBe(false);
    await dwell(
      testPage,
      750,
      "negative-assertion",
      "queued follow-up waits while the wake permission is pending",
    );
    expect(promptCount(fixture, SIMPLE_PROMPT)).toBe(0);
    expect(traceCount(fixture, "session_cancel")).toBe(0);
    await expect(permissionMessage.getByTestId("permission-action-row")).toHaveCount(1);

    await activate(permissionMessage.getByTestId("permission-reject"), testPage);
    await expect(permissionMessage.getByTestId("permission-action-row")).toHaveCount(0, {
      timeout: 30_000,
    });
    await waitForWakeTrace(fixture, "wake_permission_response", "selected:reject");
    await session.expectChatResponseVisible(SIMPLE_RESPONSE, 0, { timeout: 45_000 });
    await expect
      .poll(async () => (await apiClient.getQueueStatus(identity)).count, { timeout: 30_000 })
      .toBe(0);
    await waitForSessionState(apiClient, {
      taskId: fixture.taskId,
      sessionId: fixture.sessionId,
      expectedState: "WAITING_FOR_INPUT",
      message: "waiting for the queued follow-up turn to settle",
      timeout: 60_000,
    });
    await session.waitForChatIdle({ timeout: 30_000, requireEditable: true });
    expect(promptCount(fixture, SIMPLE_PROMPT)).toBe(1);
    expect(promptCount(fixture, "/claude-wake-queue")).toBe(1);
    expect(traceCount(fixture, "wake_permission_request")).toBe(1);
    expect(traceCount(fixture, "wake_permission_response", "selected:reject")).toBe(1);
    expect(traceCount(fixture, "session_cancel")).toBe(0);
    const { messages } = await apiClient.listSessionMessages(fixture.sessionId);
    expect(
      messages.filter(
        (message) => message.author_type === "user" && message.content === SIMPLE_PROMPT,
      ),
    ).toHaveLength(1);
    await expect(permissionMessage).toContainText("Rejected");
    await expect(permissionMessage.getByTestId("permission-action-row")).toHaveCount(0);
    await singleSettledWorkload(apiClient, fixture);

    await reloadAndWaitIdle(testPage, apiClient, session, fixture);
    const reloadedRejected = session
      .activeChat()
      .getByTestId("permission-request-message")
      .filter({ hasText: WAKE_PERMISSION_TITLE });
    await expect(reloadedRejected).toHaveCount(1);
    await expect(reloadedRejected).toContainText("Rejected");
    await expect(reloadedRejected.getByTestId("permission-action-row")).toHaveCount(0);
    await expect(session.activeChat().getByText(SIMPLE_RESPONSE).first()).toBeVisible();
    expect(promptCount(fixture, SIMPLE_PROMPT)).toBe(1);
    expect((await apiClient.getQueueStatus(identity)).count).toBe(0);
    preserveWakeTrace(fixture, `${viewportSurface(testPage)}-queue`);
  } finally {
    await fixture.dispose();
  }
}

async function expectWakeExpiredPermission(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  releaseFile: string,
  prCapture?: PrAssetCapture,
): Promise<void> {
  const surface = viewportSurface(testPage);
  const fixture = await createWakeFixture(
    apiClient,
    seedData,
    releaseFile,
    "/claude-wake-expire",
    `Claude wake expire ${Date.now()}`,
  );
  try {
    const session = await openWakeTaskWithClient(testPage, apiClient, fixture);
    releaseFollowUp(fixture);
    const permissionMessage = await waitForPermissionPending(session, apiClient, fixture);
    fs.writeFileSync(`${releaseFile}.withdraw`, "withdraw-permission");
    await expect(permissionMessage.getByTestId("permission-action-row")).toHaveCount(0, {
      timeout: 30_000,
    });
    await waitForSessionState(apiClient, {
      taskId: fixture.taskId,
      sessionId: fixture.sessionId,
      expectedState: "WAITING_FOR_INPUT",
      message: "waiting for the expired request cycle to settle",
      timeout: 60_000,
    });
    await session.waitForChatIdle({ timeout: 30_000, requireEditable: true });
    await waitForWakeTrace(fixture, "wake_permission_response", "withdrawn");
    await expect
      .poll(async () => {
        const { messages } = await apiClient.listSessionMessages(fixture.sessionId);
        return messages.find(
          (message) =>
            message.type === "permission_request" &&
            message.content?.includes(WAKE_PERMISSION_TITLE),
        )?.metadata?.status;
      })
      .toBe("expired");
    expect(traceCount(fixture, "wake_permission_request")).toBe(1);

    await reloadAndWaitIdle(testPage, apiClient, session, fixture);
    const reloadedPermission = session
      .activeChat()
      .getByTestId("permission-request-message")
      .filter({ hasText: WAKE_PERMISSION_TITLE });
    await expect(reloadedPermission).toHaveCount(1);
    await expect(reloadedPermission.getByTestId("permission-action-row")).toHaveCount(0);
    await expect(reloadedPermission.getByText("Expired", { exact: true })).toBeVisible();
    await expect(reloadedPermission).not.toContainText("Rejected");
    const { messages } = await apiClient.listSessionMessages(fixture.sessionId);
    const persisted = messages.find(
      (message) =>
        message.type === "permission_request" && message.content?.includes(WAKE_PERMISSION_TITLE),
    );
    expect(persisted?.metadata?.status).toBe("expired");
    await captureIfAvailable(
      reloadedPermission,
      prCapture,
      `${surface}-expired`,
      "Reloaded expired wake permission stays inactive without a user rejection.",
    );
    preserveWakeTrace(fixture, `${surface}-expired`);
  } finally {
    await fixture.dispose();
  }
}

export async function expectClaudeWakeRequests(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  releaseFile: string,
  prCapture?: PrAssetCapture,
): Promise<void> {
  testPage.setDefaultTimeout(30_000);
  await expectWakeApprovalAndQuestion(testPage, apiClient, seedData, releaseFile, prCapture);
  await expectWakeQueuedFollowUp(testPage, apiClient, seedData, releaseFile);
  await expectWakeExpiredPermission(testPage, apiClient, seedData, releaseFile, prCapture);
}
