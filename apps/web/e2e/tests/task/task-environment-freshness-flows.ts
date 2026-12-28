import fs from "node:fs";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { dwell, waitForHttp } from "../../helpers/causal-waits";
import { openTaskSession, waitForSessionDone } from "../../helpers/session";
import { routeGatewayNotifications } from "../../helpers/ws-capture";
import {
  captureEnvironmentSurface,
  cleanupEnvironmentTask,
  expectNoHorizontalOverflow,
  openDesktopEnvironmentPanel,
  openPhoneEnvironmentPanel,
  seedEnvironmentTask,
  type EnvironmentFixture,
  type EnvironmentSurfaceKey,
} from "./task-environment-panel-helpers";
import {
  changeFreshnessInputs,
  changeInputsWhilePanelClosed,
  cleanupFreshnessTask,
  FRESHNESS_KEYS,
  LIVE_REFRESH_KEYS,
  observeFreshnessTraffic,
  requireCompleteFreshnessFixture,
  routePendingEnvironmentResponses,
  seedFreshnessTask,
  type FreshnessFixture,
  type PendingEnvironmentResponse,
} from "./task-environment-freshness-journeys";

async function openEnvironmentPanel(page: Page, mobile: boolean): Promise<Locator> {
  if (mobile) return openPhoneEnvironmentPanel(page);
  const existing = page.getByTestId("environment-panel");
  return (await existing.isVisible()) ? existing : openDesktopEnvironmentPanel(page);
}

function retrySuffix(retry: number): string | undefined {
  return retry ? `retry-${retry}` : undefined;
}

function saveFreshnessEvidence(record: Record<string, unknown>): void {
  const configuredDir = process.env.KANDEV_E2E_EVIDENCE_DIR?.trim();
  if (!configuredDir) return;
  const evidenceDir = path.resolve(configuredDir);
  fs.mkdirSync(evidenceDir, { recursive: true, mode: 0o700 });
  const summaryPath = path.join(evidenceDir, "freshness-evidence.ndjson");
  fs.appendFileSync(summaryPath, `${JSON.stringify(record)}\n`, { mode: 0o600 });
  fs.chmodSync(summaryPath, 0o600);
}

function safeTrafficSummary(traffic: ReturnType<typeof observeFreshnessTraffic>) {
  const watchedActions = ["task.environment.reset", "session.stop", "session.launch"];
  return {
    pendingRequestCount: traffic.pendingRequests.length,
    pendingChangeCount: traffic.pendingChanges.length,
    changes: traffic.pendingChanges,
    requestScopeValid: traffic.pendingRequests.every(
      (request) => !request.otherFields && Boolean(request.sessionId),
    ),
    watchedActionCounts: Object.fromEntries(
      watchedActions.map((action) => [
        action,
        traffic.actions.filter((observed) => observed === action).length,
      ]),
    ),
    fixtureSecretValuesAbsent: !traffic.leakedSecretValue(),
  };
}

async function seedMatchingFreshnessTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  fixture: FreshnessFixture,
): Promise<{ taskId: string; sessionId: string; environmentId: string }> {
  requireCompleteFreshnessFixture(fixture);
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    fixture.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      executor_profile_id: fixture.executorProfileId,
    },
  );
  if (!task.session_id) throw new Error("matching freshness task did not return a session_id");
  try {
    await waitForSessionDone(
      apiClient,
      task.id,
      task.session_id,
      "matching freshness turn",
      60_000,
    );
    const environment = await apiClient.getTaskEnvironment(task.id);
    if (!environment?.id) throw new Error("matching freshness task did not create an environment");
    return { taskId: task.id, sessionId: task.session_id, environmentId: environment.id };
  } catch (error) {
    await apiClient.deleteTask(task.id, { discardWorktreeChanges: true });
    throw error;
  }
}

async function assertPendingComparison(
  panel: Locator,
  fixture: FreshnessFixture,
  traffic: ReturnType<typeof observeFreshnessTraffic>,
  sessionIds: string[],
): Promise<void> {
  requireCompleteFreshnessFixture(fixture);
  const notice = panel.getByTestId("env-apply-notice");
  await expect(notice).toBeVisible();
  for (const key of [
    FRESHNESS_KEYS.rotated,
    FRESHNESS_KEYS.rebound,
    FRESHNESS_KEYS.removed,
    FRESHNESS_KEYS.added,
  ]) {
    await expect(notice).toContainText(key);
  }
  for (const key of [
    FRESHNESS_KEYS.stable,
    FRESHNESS_KEYS.shadowed,
    "E2E_FRESH_UNRELATED_UNUSED",
  ]) {
    await expect(notice).not.toContainText(key);
  }
  for (const [key, change, cause, label] of [
    [FRESHNESS_KEYS.rotated, "changed", "secret_value", "(secret rotated)"],
    [FRESHNESS_KEYS.rebound, "changed", "definition", "(definition changed)"],
    [FRESHNESS_KEYS.added, "added", "unknown", "(added)"],
    [FRESHNESS_KEYS.removed, "removed", "unknown", "(removed)"],
  ]) {
    const keyCode = notice.getByTestId("env-apply-notice-key").filter({ hasText: key });
    await expect(keyCode).toBeVisible();
    const changeLabel = keyCode.locator("xpath=..").getByTestId("env-apply-notice-key-change");
    await expect(changeLabel).toBeVisible();
    await expect(changeLabel).toHaveAttribute("data-change", change);
    await expect(changeLabel).toHaveAttribute("data-cause", cause);
    await expect(changeLabel).toHaveText(label);
  }
  const changes = traffic.pendingChanges;
  expect(changes).toEqual(
    expect.arrayContaining([
      { key: FRESHNESS_KEYS.rotated, change: "changed", cause: "secret_value" },
      { key: FRESHNESS_KEYS.rebound, change: "changed", cause: "definition" },
      { key: FRESHNESS_KEYS.added, change: "added" },
      { key: FRESHNESS_KEYS.removed, change: "removed" },
    ]),
  );
  expect(changes.map((change) => change.key)).not.toContain(FRESHNESS_KEYS.stable);
  expect(changes.map((change) => change.key)).not.toContain(FRESHNESS_KEYS.shadowed);
  expect(traffic.pendingRequests.length).toBeGreaterThan(0);
  expect(
    traffic.pendingRequests.every(
      (request) =>
        Boolean(request.sessionId && sessionIds.includes(request.sessionId)) &&
        !request.otherFields,
    ),
  ).toBe(true);
  expect(new Set(traffic.pendingRequests.map((request) => request.sessionId))).toEqual(
    new Set(sessionIds),
  );
  expect(traffic.leakedSecretValue()).toBe(false);
  saveFreshnessEvidence({
    scenario: "compare",
    ...safeTrafficSummary(traffic),
    activeSessionScopeValid: true,
  });
}

/** AC-010.1: selected rotations and definitions persist while shadowed inputs stay absent. */
export async function runFreshnessCompareJourney(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  mobile: boolean,
  retry: number,
): Promise<void> {
  const fixture: FreshnessFixture = { secretIds: [], globalSecretIds: [], secrets: {} };
  let matchingTask: { taskId: string; sessionId: string; environmentId: string } | undefined;
  const surface: EnvironmentSurfaceKey = mobile ? "phone/changed" : "desktop/changed";
  try {
    await seedFreshnessTask(
      apiClient,
      seedData,
      mobile ? "Phone freshness compare" : "Desktop freshness compare",
      fixture,
    );
    requireCompleteFreshnessFixture(fixture);
    const traffic = observeFreshnessTraffic(page, fixture);
    await openTaskSession(page, fixture.taskId);
    let panel = await openEnvironmentPanel(page, mobile);
    await expect(panel.getByTestId("env-pending-status")).toHaveAttribute("data-status", "current");

    await changeFreshnessInputs(apiClient, fixture);
    matchingTask = await seedMatchingFreshnessTask(
      apiClient,
      seedData,
      mobile ? "Phone matching freshness session" : "Desktop matching freshness session",
      fixture,
    );
    expect(matchingTask.environmentId).not.toBe(fixture.environmentId);
    const matchingPending = await apiClient.wsRequest<{
      environment: boolean;
      recorded: boolean;
      keys: Array<{ key: string; change: string }>;
    }>("task.environment.pending", { session_id: matchingTask.sessionId });
    expect(matchingPending).toMatchObject({ environment: true, recorded: true, keys: [] });

    await page.reload();
    panel = await openEnvironmentPanel(page, mobile);
    await assertPendingComparison(panel, fixture, traffic, [fixture.sessionId]);
    if (mobile) await expectNoHorizontalOverflow(page);
    await captureEnvironmentSurface(
      page,
      surface,
      "The session shows selected added, removed, definition-changed, and rotated keys after reload; unchanged and shadowed inputs are absent and secret values stay private.",
      { suffix: retrySuffix(retry) },
    );
  } finally {
    if (matchingTask) {
      await apiClient.deleteTask(matchingTask.taskId, { discardWorktreeChanges: true });
    }
    await cleanupFreshnessTask(apiClient, seedData, fixture);
  }
}

async function editSecretInSettings(page: Page, secretName: string, value: string): Promise<void> {
  await page.getByRole("button", { name: `Edit secret ${secretName}`, exact: true }).click();
  await page.getByPlaceholder("Secret value").fill(value);
  const save = page
    .getByTestId("settings-floating-save")
    .getByRole("button", { name: "Save changes" });
  await expect(save).toBeEnabled();
  const saved = waitForHttp(page, "PUT", /\/api\/v1\/secrets\/[^/]+$/, {
    predicate: (response) => response.status() === 200,
  });
  await save.click();
  await saved;
}

/** Replaces the agent process while the task keeps its provisioned environment. */
export async function warmResumeWithoutReprovisioning(
  apiClient: ApiClient,
  fixture: {
    taskId: string;
    sessionId: string;
    agentProfileId: string;
    executorProfileId: string;
  },
): Promise<void> {
  const before = await apiClient.getTaskEnvironment(fixture.taskId);
  const executionBefore = await sessionExecutionId(apiClient, fixture);
  expect(executionBefore).toBeTruthy();
  await apiClient.stopSession({ session_id: fixture.sessionId });
  const resumed = await apiClient.launchSession({
    task_id: fixture.taskId,
    session_id: fixture.sessionId,
    agent_profile_id: fixture.agentProfileId,
    executor_profile_id: fixture.executorProfileId,
    intent: "resume",
    prompt: "/e2e:simple-message",
  });
  expect(resumed.session_id).toBe(fixture.sessionId);
  await waitForSessionDone(apiClient, fixture.taskId, fixture.sessionId, "warm freshness resume");
  const after = await apiClient.getTaskEnvironment(fixture.taskId);
  expect(after?.id).toBe(before?.id);
  const executionAfter = await sessionExecutionId(apiClient, fixture);
  expect(executionAfter).toBeTruthy();
  expect(executionAfter).not.toBe(executionBefore);
}

async function sessionExecutionId(
  apiClient: ApiClient,
  fixture: { taskId: string; sessionId: string },
): Promise<string | undefined> {
  const { sessions } = await apiClient.listTaskSessions(fixture.taskId);
  return sessions.find((session) => session.id === fixture.sessionId)?.agent_execution_id;
}

/** AC-010.2: a generic chat warning links to key details and survives warm resume. */
export async function runFreshnessWarningJourney(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  mobile: boolean,
  retry: number,
): Promise<void> {
  const fixture: FreshnessFixture = { secretIds: [], globalSecretIds: [], secrets: {} };
  let settingsPage: Page | undefined;
  const chatSurface: EnvironmentSurfaceKey = mobile ? "phone/chat" : "desktop/chat";
  try {
    await seedFreshnessTask(
      apiClient,
      seedData,
      mobile ? "Phone freshness warning" : "Desktop freshness warning",
      fixture,
    );
    requireCompleteFreshnessFixture(fixture);
    const traffic = observeFreshnessTraffic(page, fixture);
    await openTaskSession(page, fixture.taskId);
    settingsPage = await page.context().newPage();
    await settingsPage.goto(`/settings/workspaces/${seedData.workspaceId}/secrets`);
    const secret = fixture.secrets.rotated;
    if (!secret) throw new Error("rotated secret fixture was incomplete");
    await expect(settingsPage.getByText(secret.name, { exact: true })).toBeVisible();
    await editSecretInSettings(settingsPage, secret.name, "E2E_SECRET_ROTATED_AFTER_SENTINEL");

    const warning = page.getByTestId("env-chat-warning");
    await expect(warning).toBeVisible();
    await expect(warning).not.toContainText(FRESHNESS_KEYS.rotated);
    await expect(warning).not.toContainText(secret.value);
    await expect(warning).not.toContainText("E2E_SECRET_ROTATED_AFTER_SENTINEL");
    await expect(warning).not.toContainText(/reset environment/i);
    await expect(page.getByTestId("env-chat-warning-open")).toHaveCount(1);
    await captureEnvironmentSurface(
      page,
      chatSurface,
      "Task chat presents one generic fresh-environment warning after the selected Workspace secret rotates in Settings; the notice reveals no key name or value.",
      { suffix: retrySuffix(retry) },
    );

    const responsesBeforeResume = traffic.pendingResponses.length;
    await warmResumeWithoutReprovisioning(apiClient, fixture);
    await expect
      .poll(() =>
        traffic.pendingResponses
          .slice(responsesBeforeResume)
          .some((response) => response.recorded && response.keyCount > 0),
      )
      .toBe(true);
    const resumedWarning = page.getByTestId("env-chat-warning");
    await expect(resumedWarning).toHaveAttribute("data-state", "pending");
    await expect(resumedWarning).not.toContainText(FRESHNESS_KEYS.rotated);
    await expect(resumedWarning).not.toContainText(secret.value);
    await expect(resumedWarning).not.toContainText("E2E_SECRET_ROTATED_AFTER_SENTINEL");
    const openWarning = page.getByTestId("env-chat-warning-open");
    const actionsBeforeOpen = traffic.actions.length;
    if (mobile) await openWarning.tap();
    else await openWarning.click();
    const panel = page.getByTestId("environment-panel");
    await expect(panel).toBeVisible();
    await expect(panel.getByTestId("env-apply-notice")).toContainText(FRESHNESS_KEYS.rotated);
    const warningActions = traffic.actions.slice(actionsBeforeOpen);
    expect(warningActions).not.toContain("task.environment.reset");
    expect(warningActions).not.toContain("session.stop");
    expect(warningActions).not.toContain("session.launch");
    expect(traffic.pendingRequests.length).toBeGreaterThan(0);
    expect(
      traffic.pendingRequests.every(
        (request) => request.sessionId === fixture.sessionId && !request.otherFields,
      ),
    ).toBe(true);
    expect(traffic.leakedSecretValue()).toBe(false);
    saveFreshnessEvidence({
      scenario: "warning",
      ...safeTrafficSummary(traffic),
      warningKeyless: true,
      resetActionAbsent: true,
      warningActionsAbsent: true,
    });
    if (mobile) {
      await expectNoHorizontalOverflow(page);
      await captureEnvironmentSurface(
        page,
        "phone/details",
        "Opening the phone chat warning shows the affected key in Environment after warm resume; no reset or launch action came from the warning.",
        { suffix: retrySuffix(retry) },
      );
    }
  } finally {
    await settingsPage?.close();
    await cleanupFreshnessTask(apiClient, seedData, fixture);
  }
}

async function retryPendingCheck(
  panel: Locator,
  pending: Awaited<ReturnType<typeof routePendingEnvironmentResponses>>,
  response: PendingEnvironmentResponse,
): Promise<void> {
  const requestCount = pending.requestCount();
  pending.setResponse(response);
  const retryResponse = expect.poll(() => pending.requestCount()).toBeGreaterThan(requestCount);
  const retry = panel.getByTestId("env-retry-pending");
  await expect(retry).toBeVisible();
  await retry.click();
  await retryResponse;
}

/** AC-010.3: failed or missing records remain unknown; only verified current or no-environment states settle. */
export async function runFreshnessIdentityJourney(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  mobile: boolean,
  retry: number,
): Promise<void> {
  let fixture: EnvironmentFixture | undefined;
  const firstSurface: EnvironmentSurfaceKey = mobile ? "phone/untracked" : "desktop/unknown";
  try {
    fixture = await seedEnvironmentTask(
      apiClient,
      seedData,
      mobile ? "Phone freshness identity" : "Desktop freshness identity",
    );
    const initial: PendingEnvironmentResponse = mobile
      ? { environment: true, recorded: false, untracked: true, keys: [] }
      : { environment: true, recorded: false, keys: [], error: true };
    const pending = await routePendingEnvironmentResponses(page, initial);
    await openTaskSession(page, fixture.taskId);
    const panel = await openEnvironmentPanel(page, mobile);
    const status = panel.getByTestId("env-pending-status");
    await expectSettingsLinkLabels(panel);
    if (mobile) await expectUntracked(panel, status);
    else {
      await expect(status).toHaveAttribute("data-status", "unknown");
      await expect(panel.getByTestId("env-pending-unavailable")).toBeVisible();
      await expect(panel.getByTestId("env-retry-pending")).toBeVisible();
    }
    await captureEnvironmentSurface(
      page,
      firstSurface,
      mobile
        ? "A session without a launch record explains why changes cannot be compared and how to start tracking, with no Retry."
        : "A failed check stays Unknown with Retry.",
      { suffix: retrySuffix(retry) },
    );

    if (mobile) {
      const requestCount = pending.requestCount();
      pending.setResponse({ environment: false, recorded: false, keys: [] });
      await page.reload();
      await expect.poll(() => pending.requestCount()).toBeGreaterThan(requestCount);
      const noEnvPanel = await openEnvironmentPanel(page, true);
      await expect(noEnvPanel.getByTestId("env-pending-status")).toHaveAttribute(
        "data-status",
        "no_environment",
      );
      await expect(noEnvPanel.getByTestId("env-fresh-environment")).toBeVisible();
      await expectNoHorizontalOverflow(page);
      await captureEnvironmentSurface(
        page,
        "phone/no-environment",
        "A successful check that reports no task environment uses its own status on the phone.",
        { suffix: retrySuffix(retry) },
      );
      saveFreshnessEvidence({
        scenario: "identity",
        pendingRequestCount: pending.requestCount(),
        statusSequence: ["untracked", "no_environment"],
      });
      return;
    }

    await retryPendingCheck(panel, pending, {
      environment: true,
      recorded: false,
      untracked: true,
      keys: [],
    });
    await expectUntracked(panel, status);
    await captureEnvironmentSurface(
      page,
      "desktop/untracked",
      "Retry answered without a launch record: the panel explains how to start tracking and no longer offers Retry.",
      { suffix: retrySuffix(retry) },
    );
    const requestCount = pending.requestCount();
    pending.setResponse({ environment: true, recorded: true, keys: [] });
    await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
    await expect.poll(() => pending.requestCount()).toBeGreaterThan(requestCount);
    await expect(status).toHaveAttribute("data-status", "current");
    await expect(page.getByTestId("env-chat-warning")).toHaveCount(0);
    await captureEnvironmentSurface(
      page,
      "desktop/current",
      "An automatic refresh replaces the untracked state with Up to date after a verified matching record.",
      { suffix: retrySuffix(retry) },
    );
    saveFreshnessEvidence({
      scenario: "identity",
      pendingRequestCount: pending.requestCount(),
      statusSequence: ["unknown", "untracked", "current"],
      retryAvailable: true,
    });
  } finally {
    await cleanupEnvironmentTask(apiClient, seedData, fixture);
  }
}

async function expectUntracked(panel: Locator, status: Locator): Promise<void> {
  await expect(status).toHaveAttribute("data-status", "untracked");
  await expect(panel.getByTestId("env-pending-untracked")).toHaveText(
    "Change tracking is off for this session.",
  );
  await expect(panel.getByTestId("env-new-session")).toBeVisible();
  await expect(panel.getByTestId("env-retry-pending")).toHaveCount(0);
  const page = panel.page();
  const details = page.getByTestId("env-status-details");
  await panel.getByTestId("env-status-why").click();
  await expect(details).toContainText("Reset environment");
  await page.keyboard.press("Escape");
  await expect(details).toHaveCount(0);
}

async function expectSettingsLinkLabels(panel: Locator): Promise<void> {
  const links = panel.getByTestId("env-toolbar").getByRole("link");
  await expect(links).toHaveText(["Workspace secrets", "Global secrets"]);
}

/** AC-010.4: missed source updates are recovered on return/reconnect without cross-session warnings. */
export async function runFreshnessRefreshJourney(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  mobile: boolean,
  retry: number,
): Promise<void> {
  const fixture: FreshnessFixture = { secretIds: [], globalSecretIds: [], secrets: {} };
  let otherWorkspace: { id: string; name: string } | undefined;
  let otherTask: { taskId: string; sessionId: string } | undefined;
  const surface: EnvironmentSurfaceKey = mobile ? "phone/reconnected" : "desktop/reconnected";
  const blockedNotifications = ["secret.changed", "agent.profile.updated", "repository.updated"];
  try {
    await seedFreshnessTask(
      apiClient,
      seedData,
      mobile ? "Phone freshness refresh" : "Desktop freshness refresh",
      fixture,
      { includePersonalSecret: true },
    );
    requireCompleteFreshnessFixture(fixture);
    otherWorkspace = await apiClient.createWorkspace(
      mobile ? "Phone freshness unrelated workspace" : "Desktop freshness unrelated workspace",
    );
    const workflows = (await apiClient.listWorkflows(otherWorkspace.id)).workflows ?? [];
    const workflow =
      workflows.find((candidate) => !candidate.hidden) ??
      (await apiClient.createWorkflow(otherWorkspace.id, "Freshness unrelated workflow", "simple"));
    const { steps } = await apiClient.listWorkflowSteps(workflow.id);
    const startStep = [...steps]
      .sort((left, right) => left.position - right.position)
      .find((step) => step.is_start_step);
    if (!startStep) throw new Error("unrelated workspace has no start workflow step");
    const task = await apiClient.createTaskWithAgent(
      otherWorkspace.id,
      "Freshness unrelated session",
      seedData.agentProfileId,
      {
        workflow_id: workflow.id,
        workflow_step_id: startStep.id,
        repository_ids: [],
        executor_profile_id: seedData.worktreeExecutorProfileId,
        start_agent: false,
        prepare_session: true,
      },
    );
    if (!task.session_id) throw new Error("unrelated prepared task did not return a session_id");
    otherTask = { taskId: task.id, sessionId: task.session_id };
    const expectedSessionIds = new Set([fixture.sessionId, otherTask.sessionId]);
    const traffic = observeFreshnessTraffic(page, fixture);
    await routeGatewayNotifications(page, blockedNotifications);
    await openTaskSession(page, fixture.taskId);
    await expect(page.getByTestId("env-chat-warning")).toHaveCount(0);

    await openTaskSession(page, otherTask.taskId);
    await expect(page.getByTestId("env-chat-warning")).toHaveCount(0);
    await changeInputsWhilePanelClosed(apiClient, fixture);
    await dwell(
      500,
      "negative-assertion",
      "allowing blocked freshness notifications to reach the other session",
    );
    await expect(page.getByTestId("env-chat-warning")).toHaveCount(0);
    await expect(page.locator("body")).not.toContainText(LIVE_REFRESH_KEYS.profile);
    await expect(page.locator("body")).not.toContainText(LIVE_REFRESH_KEYS.repository);

    blockedNotifications.length = 0;
    await page.reload();
    await openTaskSession(page, fixture.taskId);
    const warning = page.getByTestId("env-chat-warning");
    await expect(warning).toBeVisible();
    await expect(warning).toHaveCount(1);
    await expect(warning).not.toContainText(FRESHNESS_KEYS.rotated);
    await expect(warning).not.toContainText(fixture.personalSecretValue!);
    const panel = await openEnvironmentPanel(page, mobile);
    const notice = panel.getByTestId("env-apply-notice");
    await expect(notice).toContainText(LIVE_REFRESH_KEYS.profile);
    await expect(notice).toContainText(LIVE_REFRESH_KEYS.repository);
    await expect(notice).toContainText("E2E_FRESH_PERSONAL");
    expect(traffic.leakedSecretValue()).toBe(false);
    expect(traffic.pendingRequests.length).toBeGreaterThan(0);
    expect(
      traffic.pendingRequests.every(
        (request) =>
          !request.otherFields &&
          request.sessionId !== undefined &&
          expectedSessionIds.has(request.sessionId),
      ),
    ).toBe(true);
    await captureEnvironmentSurface(
      page,
      surface,
      "After profile, repository, and personal-secret changes were missed while another session was active, returning to the task recovers one generic warning and the affected keys in Environment.",
      { suffix: retrySuffix(retry) },
    );
    saveFreshnessEvidence({
      scenario: "refresh",
      ...safeTrafficSummary(traffic),
      unrelatedSessionStayedClear: true,
      oneWarningAfterReconnect: true,
    });
    if (mobile) await expectNoHorizontalOverflow(page);
  } finally {
    if (otherTask) await apiClient.deleteTask(otherTask.taskId, { discardWorktreeChanges: true });
    if (otherWorkspace) await apiClient.deleteWorkspace(otherWorkspace.id, otherWorkspace.name);
    await cleanupFreshnessTask(apiClient, seedData, fixture);
  }
}
