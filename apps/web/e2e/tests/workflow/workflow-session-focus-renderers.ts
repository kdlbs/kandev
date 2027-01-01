import fs from "node:fs";
import path from "node:path";
import type { Page, TestInfo } from "@playwright/test";
import { expect, type SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { rememberSessionForEntry } from "../../helpers/session-entry";
import { SessionPage } from "../../pages/session-page";
import {
  createWorkflowPromptGateWrapper,
  createWorkflowSessionFocusScenario,
  installWorkflowFocusRowObserver,
  installWorkflowUserMessageGate,
  readWorkflowFocusRows,
  waitForNewWorkflowSession,
  type WorkflowSessionFocusScenario,
} from "./workflow-session-focus-helpers";

export async function moveWorkflowTask(
  page: Page,
  session: SessionPage,
  mobile: boolean,
  scenario: Pick<WorkflowSessionFocusScenario, "task" | "destination">,
): Promise<void> {
  const moveResponse = page.waitForResponse(
    (response) =>
      response.request().method() === "POST" &&
      new URL(response.url()).pathname === `/api/v1/tasks/${scenario.task.id}/move`,
  );
  if (!mobile) {
    await session.moveToWorkflowStep(scenario.destination);
  } else {
    await page.getByTestId("mobile-task-picker-trigger").tap();
    await page.getByTestId("mobile-context-switch-task").tap();
    const sheet = page.getByRole("dialog", { name: "Tasks" });
    const taskRow = sheet.locator(`[data-task-row-id="${scenario.task.id}"]`);
    await expect(taskRow).toBeVisible();
    await taskRow.getByRole("button", { name: "Task actions" }).tap();
    await page.getByTestId("task-context-move-to").tap();
    await page.getByTestId("task-context-move-step").tap();
    await page.getByTestId(`task-context-step-${scenario.destination.id}`).tap();
  }
  const response = await moveResponse;
  expect(response.ok()).toBe(true);
  if (mobile) {
    const sheet = page.getByRole("dialog", { name: "Tasks" });
    if (await sheet.isVisible()) {
      await page.keyboard.press("Escape");
      await expect(sheet).toBeHidden();
    }
  }
}

export async function selectWorkflowSession(
  page: Page,
  session: SessionPage,
  sessionId: string,
  mobile: boolean,
): Promise<void> {
  if (!mobile) {
    await session.sessionTabBySessionId(sessionId).click();
  } else {
    await page.getByTestId("mobile-task-picker-trigger").tap();
    const context = page.getByTestId("mobile-task-context-drawer");
    await expect(context).toBeVisible();
    const row = context.getByTestId(`mobile-session-row-${sessionId}`);
    await expect(row).toBeVisible();
    await row.tap();
  }
  await expect(session.activeChat()).toHaveAttribute("data-session-id", sessionId);
}

export async function waitForExhaustedEmptyHistory(
  page: Page,
  sessionId: string,
  message = `destination session ${sessionId} did not expose exhausted empty history`,
): Promise<void> {
  await expect
    .poll(
      async () =>
        page.evaluate((targetSessionId: string) => {
          type StoreWindow = Window & {
            __KANDEV_E2E_STORE__?: {
              getState: () => {
                messages?: {
                  bySession?: Record<string, Array<{ author_type?: string }> | undefined>;
                  metaBySession?: Record<
                    string,
                    { historyInitialized?: boolean; hasMore?: boolean } | undefined
                  >;
                  timelineBySession?: Record<
                    string,
                    { has_more?: boolean; messages: Array<{ author_type?: string }> } | undefined
                  >;
                };
              };
            };
          };
          const messages = (window as StoreWindow).__KANDEV_E2E_STORE__?.getState().messages;
          // Native chat keeps a timeline; other surfaces keep the raw cache and its metadata.
          const timeline = messages?.timelineBySession?.[targetSessionId];
          const meta = messages?.metaBySession?.[targetSessionId];
          const raw = {
            has_more: meta?.historyInitialized ? meta.hasMore : undefined,
            messages: messages?.bySession?.[targetSessionId] ?? [],
          };
          const history = timeline ?? raw;
          return (
            history.has_more === false &&
            !history.messages.some((entry) => entry.author_type === "user")
          );
        }, sessionId),
      { timeout: 30_000, message },
    )
    .toBe(true);
}

async function assertNoDestinationTaskDescription(
  page: Page,
  session: SessionPage,
  destinationSessionId: string,
  sourceDescription: string,
): Promise<void> {
  const scopedRows = (await readWorkflowFocusRows(page)).filter(
    (row) => row.sessionId === destinationSessionId,
  );
  expect(scopedRows.filter((row) => row.kind === "synthetic")).toEqual([]);
  expect(scopedRows.filter((row) => row.text.includes(sourceDescription))).toEqual([]);
  await expect(session.activeChat().getByText(sourceDescription, { exact: false })).toHaveCount(0);
}

async function assertNoDestinationUserBubble(session: SessionPage): Promise<void> {
  await expect(session.activeChat().getByTestId("user-message-bubble")).toHaveCount(0);
}

async function captureWorkflowSurface(
  page: Page,
  testInfo: TestInfo,
  surface: string,
): Promise<string> {
  const directory = process.env.KANDEV_WORKFLOW_FOCUS_EVIDENCE_DIR || testInfo.outputDir;
  fs.mkdirSync(directory, { recursive: true });
  const forkedToast = page
    .getByTestId("toast-message")
    .filter({ hasText: "Moved task to step" })
    .first();
  if (await forkedToast.isVisible().catch(() => false)) {
    const dismiss = forkedToast.getByRole("button", { name: "Dismiss notification" });
    if (await dismiss.isVisible().catch(() => false)) await dismiss.click();
    await expect(forkedToast)
      .toBeHidden({ timeout: 10_000 })
      .catch(() => undefined);
  }
  const file = path.join(directory, `${surface}.png`);
  if (surface.startsWith("desktop")) await page.mouse.move(0, 0);
  await waitForFiniteAnimations(page.locator("body"));
  await page.screenshot({ path: file });
  return file;
}

type FocusRowLogOptions = {
  name: string;
  destinationSessionId: string;
  sourceDescription: string;
  extra?: Record<string, unknown>;
};

async function writeFocusRowLog(
  page: Page,
  testInfo: TestInfo,
  options: FocusRowLogOptions,
): Promise<string> {
  const { name, destinationSessionId, sourceDescription, extra = {} } = options;
  const directory = process.env.KANDEV_WORKFLOW_FOCUS_EVIDENCE_DIR || testInfo.outputDir;
  fs.mkdirSync(directory, { recursive: true });
  const scopedRows = (await readWorkflowFocusRows(page)).filter(
    (row) => row.sessionId === destinationSessionId,
  );
  const rows = scopedRows.filter(
    (row, index) =>
      scopedRows.findIndex(
        (candidate) =>
          candidate.sessionId === row.sessionId &&
          candidate.rowId === row.rowId &&
          candidate.kind === row.kind,
      ) === index,
  );
  const file = path.join(directory, name);
  fs.writeFileSync(
    file,
    JSON.stringify({ destinationSessionId, sourceDescription, ...extra, rows }, null, 2),
  );
  return file;
}

async function waitForVisiblePreparation(page: Page, session: SessionPage): Promise<void> {
  const panel = session.activeChat().getByTestId("prepare-progress-panel");
  await expect(panel).toBeVisible({ timeout: 60_000 });
  await expect(panel).toContainText(/Environment prepared|Preparing environment/i);
}

async function waitForSubmittedPrompt(args: {
  apiClient: ApiClient;
  session: SessionPage;
  destinationSessionId: string;
  promptMarker: string;
  sourceDescription: string;
}): Promise<void> {
  const { apiClient, session, destinationSessionId, promptMarker, sourceDescription } = args;
  await expect
    .poll(
      async () => {
        const { messages } = await apiClient.listSessionMessages(destinationSessionId);
        const userMessages = messages.filter((message) => message.author_type === "user");
        return {
          count: userMessages.length,
          matches: userMessages.every((message) => message.content.includes(promptMarker)),
        };
      },
      { timeout: 30_000, message: "destination prompt was not stored exactly once" },
    )
    .toEqual({ count: 1, matches: true });
  const bubbles = session.activeChat().getByTestId("user-message-bubble");
  await expect(bubbles).toHaveCount(1);
  await expect(bubbles.first()).toContainText(promptMarker);
  await expect(bubbles.first()).not.toContainText(sourceDescription);
  await expect(session.activeChat().getByText(sourceDescription, { exact: false })).toHaveCount(0);
}

export async function runWorkflowSessionSwitchScenario(options: {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  gateDirectory: string;
  testInfo: TestInfo;
  mobile: boolean;
  surface: "desktop" | "phone";
}): Promise<void> {
  const { page, apiClient, seedData, gateDirectory, testInfo, mobile, surface } = options;
  const nonce = `${surface}-${Date.now()}`;
  const sourceDescription = `Original task brief ${nonce} must stay with its own conversation`;
  const promptMarker = `workflow-step-prompt-${nonce}`;
  const attachmentName = `workflow-source-${nonce}.txt`;
  const gateFile = path.join(gateDirectory, `workflow-prompt-gate-${nonce}.release`);
  const wrapper = createWorkflowPromptGateWrapper(gateDirectory, gateFile);
  const scenario = await createWorkflowSessionFocusScenario(apiClient, seedData, "profile", {
    description: sourceDescription,
    destinationPrompt: `e2e:message("${promptMarker}")`,
    attachments: [
      {
        type: "resource",
        data: Buffer.from(`source attachment ${nonce}`).toString("base64"),
        mime_type: "text/plain",
        name: attachmentName,
        delivery_mode: "path",
      },
    ],
    destinationProfile: { command_prefix: wrapper },
  });
  await expect
    .poll(
      async () => {
        const { messages } = await apiClient.listSessionMessages(scenario.sourceSessionId);
        return messages.some(
          (message) =>
            message.author_type === "user" && message.content.includes(sourceDescription),
        );
      },
      { timeout: 30_000, message: "source prompt was not stored before the workflow move" },
    )
    .toBe(true);
  await installWorkflowFocusRowObserver(page);
  const messageGate = await installWorkflowUserMessageGate(page, [
    scenario.sourceSessionId,
    scenario.secondarySessionId,
  ]);
  await rememberSessionForEntry(page, scenario.task.id, scenario.sourceSessionId);
  await page.goto(`/t/${scenario.task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", scenario.sourceSessionId);
  await messageGate.arm();
  try {
    await moveWorkflowTask(page, session, mobile, scenario);
    const destinationSessionId = await waitForNewWorkflowSession(apiClient, scenario.task.id, [
      scenario.sourceSessionId,
      scenario.secondarySessionId,
    ]);
    await expect(session.activeChat()).toHaveAttribute("data-session-id", destinationSessionId);
    await waitForVisiblePreparation(page, session);
    await waitForExhaustedEmptyHistory(page, destinationSessionId);
    await assertNoDestinationTaskDescription(
      page,
      session,
      destinationSessionId,
      sourceDescription,
    );
    await assertNoDestinationUserBubble(session);
    await captureWorkflowSurface(page, testInfo, `${surface}-starting`);

    await page.reload();
    await session.waitForLoad();
    await expect(session.activeChat()).toHaveAttribute("data-session-id", destinationSessionId);
    await waitForVisiblePreparation(page, session);
    await waitForExhaustedEmptyHistory(page, destinationSessionId);
    await assertNoDestinationTaskDescription(
      page,
      session,
      destinationSessionId,
      sourceDescription,
    );
    await assertNoDestinationUserBubble(session);
    await expect
      .poll(() => messageGate.heldHistoryCount(), {
        timeout: 30_000,
        message: `destination ${destinationSessionId} history did not withhold its user prompt`,
      })
      .toBeGreaterThan(0);
    await captureWorkflowSurface(page, testInfo, `${surface}-reload`);

    fs.writeFileSync(gateFile, "release");
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(scenario.task.id);
          return sessions.find((entry) => entry.id === destinationSessionId)?.state;
        },
        { timeout: 60_000, message: "destination did not settle after its prompt was submitted" },
      )
      .toBe("WAITING_FOR_INPUT");
    await waitForExhaustedEmptyHistory(page, destinationSessionId);
    await assertNoDestinationTaskDescription(
      page,
      session,
      destinationSessionId,
      sourceDescription,
    );
    await assertNoDestinationUserBubble(session);

    messageGate.release();
    await selectWorkflowSession(page, session, scenario.sourceSessionId, mobile);
    await selectWorkflowSession(page, session, destinationSessionId, mobile);
    await waitForSubmittedPrompt({
      apiClient,
      session,
      destinationSessionId,
      promptMarker,
      sourceDescription,
    });
    await captureWorkflowSurface(page, testInfo, `${surface}-submitted`);
    const rowLog = await writeFocusRowLog(page, testInfo, {
      name: `${surface}-switch-rows.json`,
      destinationSessionId,
      sourceDescription,
    });
    await testInfo.attach(`${surface}-switch-rows.json`, {
      path: rowLog,
      contentType: "application/json",
    });

    await selectWorkflowSession(page, session, scenario.sourceSessionId, mobile);
    const sourceBubble = session.activeChat().getByTestId("user-message-bubble");
    await expect(sourceBubble).toHaveCount(1);
    await expect(sourceBubble.first()).toContainText(sourceDescription);
    await expect(sourceBubble.first()).toContainText(attachmentName);
    await sourceBubble.first().scrollIntoViewIfNeeded();
    await captureWorkflowSurface(page, testInfo, `${surface}-source`);
  } finally {
    messageGate.release();
    fs.writeFileSync(gateFile, "release");
  }
}

export async function runWorkflowSessionPreSubmissionFailureScenario(options: {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  testInfo: TestInfo;
  mobile: boolean;
  surface: "desktop" | "phone";
}): Promise<void> {
  const { page, apiClient, seedData, testInfo, mobile, surface } = options;
  const nonce = `${surface}-${Date.now()}`;
  const sourceDescription = `Pre-submission source brief ${nonce}`;
  const promptMarker = `workflow-pre-submission-step-${nonce}`;
  const secret = await apiClient.createSecret(`workflow-pre-submission-${nonce}`, "fixture");
  const scenario = await createWorkflowSessionFocusScenario(apiClient, seedData, "profile", {
    description: sourceDescription,
    destinationPrompt: `e2e:message("${promptMarker}")`,
    destinationProfile: {
      require_exact_model: true,
      env_vars: [{ key: "PRE_SUBMISSION_FIXTURE_TOKEN", secret_id: secret.id }],
    },
  });
  await apiClient.deleteSecret(secret.id, undefined, { force: true });
  await installWorkflowFocusRowObserver(page);
  await rememberSessionForEntry(page, scenario.task.id, scenario.sourceSessionId);
  await page.goto(`/t/${scenario.task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", scenario.sourceSessionId);
  await moveWorkflowTask(page, session, mobile, scenario);
  let destinationSessionId = "";
  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(scenario.task.id);
        const replacement = sessions.find(
          (entry) =>
            entry.id !== scenario.sourceSessionId && entry.id !== scenario.secondarySessionId,
        );
        destinationSessionId = replacement?.id ?? "";
        return replacement?.state ?? "";
      },
      { timeout: 60_000, message: "destination replacement did not fail before prompt submission" },
    )
    .toBe("FAILED");
  const { messages } = await apiClient.listSessionMessages(destinationSessionId);
  const userMessages = messages.filter((message) => message.author_type === "user");
  expect(userMessages).toEqual([]);
  await page.reload();
  await session.waitForLoad();
  const activeSession = await session.activeChat().getAttribute("data-session-id");
  if (activeSession !== destinationSessionId) {
    const tab = session.sessionTabBySessionId(destinationSessionId);
    if (!mobile && (await tab.isVisible().catch(() => false))) {
      await tab.click();
    } else {
      await page.goto(`/t/${scenario.task.id}?sessionId=${destinationSessionId}`);
      await session.waitForLoad();
    }
  }
  await expect(session.activeChat()).toHaveAttribute("data-session-id", destinationSessionId);
  const failure = session
    .activeChat()
    .getByTestId("last-agent-error-notice")
    .or(session.activeChat().getByTestId("session-recovery-card"));
  await expect(failure.first()).toBeVisible({ timeout: 60_000 });
  await assertNoDestinationTaskDescription(page, session, destinationSessionId, sourceDescription);
  await assertNoDestinationUserBubble(session);
  await expect(session.activeChat().getByText(promptMarker, { exact: false })).toHaveCount(0);
  const destinationRows = (await readWorkflowFocusRows(page)).filter(
    (row) => row.sessionId === destinationSessionId,
  );
  expect(destinationRows).toEqual([]);
  await captureWorkflowSurface(page, testInfo, `${surface}-failed-pre-submission`);
  const rowLog = await writeFocusRowLog(page, testInfo, {
    name: `${surface}-pre-submission-failure-rows.json`,
    destinationSessionId,
    sourceDescription,
    extra: {
      withholding: "none-true-pre-submission",
      storedUserMessageCount: 0,
      visibleUserRowCount: 0,
      syntheticRowCount: 0,
    },
  });
  await testInfo.attach(`${surface}-pre-submission-failure-rows.json`, {
    path: rowLog,
    contentType: "application/json",
  });
}

export async function runWorkflowSessionFailureScenario(options: {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  testInfo: TestInfo;
  mobile: boolean;
  surface: "desktop" | "phone";
}): Promise<void> {
  const { page, apiClient, seedData, testInfo, mobile, surface } = options;
  const nonce = `${surface}-${Date.now()}`;
  const sourceDescription = `Failed replacement source brief ${nonce}`;
  const promptMarker = `workflow-failed-step-${nonce}`;
  const scenario = await createWorkflowSessionFocusScenario(apiClient, seedData, "profile", {
    description: sourceDescription,
    destinationPrompt: `e2e:message("${promptMarker}")`,
    destinationProfile: {
      require_exact_model: true,
      env_vars: [{ key: "E2E_MOCK_AGENT_FAIL_INITIALIZE", value: "true" }],
    },
  });
  await installWorkflowFocusRowObserver(page);
  const messageGate = await installWorkflowUserMessageGate(page, [
    scenario.sourceSessionId,
    scenario.secondarySessionId,
  ]);
  await rememberSessionForEntry(page, scenario.task.id, scenario.sourceSessionId);
  await page.goto(`/t/${scenario.task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", scenario.sourceSessionId);
  await messageGate.arm();
  try {
    await moveWorkflowTask(page, session, mobile, scenario);
    const destinationSessionId = await waitForNewWorkflowSession(apiClient, scenario.task.id, [
      scenario.sourceSessionId,
      scenario.secondarySessionId,
    ]);
    await expect(session.activeChat()).toHaveAttribute("data-session-id", destinationSessionId);
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(scenario.task.id);
          return sessions.find((entry) => entry.id === destinationSessionId)?.state;
        },
        { timeout: 60_000, message: "destination replacement did not fail before prompt delivery" },
      )
      .toBe("FAILED");
    await page.reload();
    await session.waitForLoad();
    await selectWorkflowSession(page, session, destinationSessionId, mobile);
    await expect(session.activeChat()).toHaveAttribute("data-session-id", destinationSessionId);
    const failure = session
      .activeChat()
      .getByTestId("last-agent-error-notice")
      .or(session.activeChat().getByTestId("session-recovery-card"));
    await expect(failure.first()).toBeVisible({ timeout: 60_000 });
    await expect
      .poll(() => messageGate.heldHistoryCount(), {
        timeout: 30_000,
        message: `destination ${destinationSessionId} history did not withhold its user prompt`,
      })
      .toBeGreaterThan(0);
    await assertNoDestinationTaskDescription(
      page,
      session,
      destinationSessionId,
      sourceDescription,
    );
    await assertNoDestinationUserBubble(session);
    const { messages } = await apiClient.listSessionMessages(destinationSessionId);
    const userMessages = messages.filter((message) => message.author_type === "user");
    expect(
      userMessages.filter((message) => message.content.includes(sourceDescription)),
    ).toHaveLength(0);
    expect(userMessages.filter((message) => message.content.includes(promptMarker))).toHaveLength(
      1,
    );
    const destinationRows = (await readWorkflowFocusRows(page)).filter(
      (row) => row.sessionId === destinationSessionId,
    );
    expect(destinationRows).toEqual([]);
    await captureWorkflowSurface(page, testInfo, `${surface}-failed`);
    const rowLog = await writeFocusRowLog(page, testInfo, {
      name: `${surface}-failure-rows.json`,
      destinationSessionId,
      sourceDescription,
      extra: {
        withholding: "simulated-user-message-gate",
        storedUserMessageCount: 1,
        visibleUserRowCount: 0,
        syntheticRowCount: 0,
      },
    });
    await testInfo.attach(`${surface}-failure-rows.json`, {
      path: rowLog,
      contentType: "application/json",
    });
  } finally {
    messageGate.release();
  }
}
