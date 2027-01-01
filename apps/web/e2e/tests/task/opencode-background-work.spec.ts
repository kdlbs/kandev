/**
 * E2E coverage for OpenCode background inspection (REQ-AGENTS-BACKGROUND-WORK-007
 * and -009). The mock provider is registered under the real `opencode-acp` agent
 * identity through KANDEV_MOCK_PROVIDERS, so the ACP adapter, normalizer, task
 * projection, WebSocket path, and browser renderer are all production code. The
 * producer frames are deterministic and use the captured OpenCode 2.2.0 launch
 * shape (background=true input, metadata.shellID plus metadata.status=running).
 *
 * This is observation-only evidence. OpenCode 2.2.0 ends its ACP subscription
 * with the foreground prompt, so the suite asserts the honest unknown state and
 * the absence of Stop, Interrupt, and input controls. It does not claim
 * automatic follow-up delivery, which requires the upstream producer from the
 * plan's Task 02.
 */
import { commandJourney } from "../../helpers/command-wait";
import fs from "node:fs";
import path from "node:path";
import { expect, test } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { firstSessionId } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

const OPENCODE_FIXTURE_SCRIPT = "/opencode-background-fixture auto";
const SHELL_IDS = ["ses_e2e_shell_ci", "ses_e2e_shell_await", "ses_e2e_shell_tests"];
const UNSENT_DRAFT = "Report the job status when you have it.";
const UNKNOWN_LABEL_TEST_ID = "background-work-unknown-label";
const UNKNOWN_LABEL_TEXT = "3 jobs, status unknown";
let releaseOpenCodeProvider: (() => Promise<void>) | undefined;

async function expectPersistedNestedOutcomes(
  apiClient: ApiClient,
  sessionId: string,
): Promise<void> {
  const reloadedMessages = (await apiClient.listSessionMessages(sessionId)).messages;
  const persistedTask = (description: string) =>
    reloadedMessages.find((message) => {
      const normalized = message.metadata?.normalized as
        | { subagent_task?: { description?: string; status?: string } }
        | undefined;
      return normalized?.subagent_task?.description === description;
    });
  const persistedExplore = persistedTask("Explore");
  const persistedCheck = persistedTask("Check");
  expect(persistedExplore).toBeDefined();
  expect(persistedCheck).toBeDefined();
  expect(persistedExplore?.metadata?.status).toBe("complete");
  expect(persistedCheck?.metadata?.status).toBe("cancelled");
  expect(persistedCheck?.metadata?.parent_tool_call_id).toBe(
    persistedExplore?.metadata?.tool_call_id,
  );
  const persistedLateTool = reloadedMessages.find(
    (message) => message.metadata?.tool_call_id === "ses_e2e_child_check:late-tool",
  );
  expect(persistedLateTool).toBeDefined();
  expect(persistedLateTool?.metadata?.parent_tool_call_id).toBe(
    persistedCheck?.metadata?.tool_call_id,
  );
}

async function createOpenCodeProfile(
  apiClient: ApiClient,
  envVars?: Array<{ key: string; value: string }>,
): Promise<string> {
  let agentId = "";
  await expect
    .poll(
      async () => {
        const { agents } = await apiClient.listAgents();
        agentId = agents.find((agent) => agent.name === "opencode-acp")?.id ?? "";
        return agentId;
      },
      { message: "opencode-acp agent should be registered", timeout: 30_000 },
    )
    .not.toBe("");

  const profile = await apiClient.createAgentProfile(agentId, `OpenCode E2E ${Date.now()}`, {
    model: "mock-fast",
    ...(envVars ? { env_vars: envVars } : {}),
  });
  return profile.id;
}

test.describe("OpenCode background inspection", () => {
  test.beforeAll(async ({ backend }) => {
    releaseOpenCodeProvider = await backend.useEnv({ KANDEV_MOCK_PROVIDERS: "opencode-acp" });
  });

  test.afterAll(async () => {
    await releaseOpenCodeProvider?.();
  });

  test("command wait takeover and questions", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, info) => {
    test.setTimeout(120000);
    const signal = path.join(
      backend.tmpDir,
      `command-wait-${Date.now()}-${info.workerIndex}.signal`,
    );
    try {
      const profile = await createOpenCodeProfile(apiClient, [
        { key: "E2E_MOCK_AGENT_OPENCODE_WAIT_SIGNAL_FILE", value: signal },
      ]);
      await commandJourney({ page: testPage, api: apiClient, seed: seedData }, profile, info, () =>
        fs.writeFileSync(signal, "finish"),
      );
    } finally {
      fs.rmSync(signal, { force: true });
    }
  });

  test("command wait and recovery", async ({ testPage, apiClient, seedData, prCapture }, info) => {
    test.setTimeout(180000);
    await commandJourney(
      { page: testPage, api: apiClient, seed: seedData },
      await createOpenCodeProfile(apiClient),
      info,
      undefined,
      prCapture,
    );
  });

  test("three identified launches stay inspectable after the foreground settles", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(180_000);
    const agentProfileId = await createOpenCodeProfile(apiClient);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "OpenCode background inspection",
      agentProfileId,
      {
        description: OPENCODE_FIXTURE_SCRIPT,
        repository_ids: [seedData.repositoryId],
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const settledSessionId = await firstSessionId(apiClient, task.id);
    // Observation barrier: the foreground response settles before the mock
    // agent starts its automatic launches, so these records are not
    // prompt-owned work.
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          return sessions.find((candidate) => candidate.id === settledSessionId)?.state ?? "";
        },
        { message: "the foreground response should settle first", timeout: 30_000 },
      )
      .toBe("WAITING_FOR_INPUT");
    await expect
      .poll(
        async () => {
          const { workloads } = await apiClient.listBackgroundWorkloads(settledSessionId);
          return {
            count: workloads.length,
            running: workloads.filter((workload) => workload.state === "running").length,
          };
        },
        { message: "the three automatic launches should settle to unknown", timeout: 30_000 },
      )
      .toEqual({ count: SHELL_IDS.length, running: 0 });
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          return sessions.find((candidate) => candidate.id === settledSessionId)?.state ?? "";
        },
        { message: "the automatic turn should return to input", timeout: 30_000 },
      )
      .toBe("WAITING_FOR_INPUT");

    const unknownLabel = testPage.getByTestId(UNKNOWN_LABEL_TEST_ID);
    await expect(testPage.getByTestId("background-work-chip")).toHaveCount(0);
    await expect(unknownLabel).toBeVisible();
    await expect(unknownLabel).toHaveAccessibleName(UNKNOWN_LABEL_TEXT);

    // Reload replays the same durable projection: the launches stay Unknown,
    // no running count is claimed, and the recent unknown label persists.
    await testPage.reload();
    await session.waitForLoad();
    await expect(testPage.getByTestId("background-work-chip")).toHaveCount(0);
    await expect(unknownLabel).toBeVisible();
    await expect(unknownLabel).toHaveAccessibleName(UNKNOWN_LABEL_TEXT);
    await expect
      .poll(async () => {
        const { workloads } = await apiClient.listBackgroundWorkloads(settledSessionId);
        return workloads.filter((workload) => workload.state === "running").length;
      })
      .toBe(0);
    await prCapture.screenshot("unknown-label-desktop", {
      caption: "Desktop: recent unknown jobs label above the composer opens job History",
    });

    // AC-008.1 / AC-008.2: the label opens History without disturbing a draft.
    const editor = await session.fillMessage(UNSENT_DRAFT);
    await unknownLabel.click();
    const overview = testPage.getByTestId("background-work-overview");
    await expect(overview).toBeVisible();
    await expect(testPage.getByTestId("background-work-tab-history")).toHaveAttribute(
      "data-state",
      "active",
    );
    for (const shellID of SHELL_IDS) {
      await expect(testPage.getByTestId(`background-workload-card-${shellID}`)).toBeVisible();
      await expect(testPage.getByTestId(`background-work-state-${shellID}`)).toHaveText("Unknown");
    }
    await prCapture.screenshot("unknown-label-history-desktop", {
      caption: "Desktop: History lists the unknown jobs",
    });
    const backgroundTab = testPage.locator(".dv-tab").filter({ hasText: "Background Work" }).last();
    await backgroundTab.locator(".dv-default-tab-action").click();
    await expect(testPage.getByTestId("background-work-overview")).toHaveCount(0);
    await expect(editor).toHaveText(UNSENT_DRAFT);
    await editor.fill("");

    // AC-007.1: each confirmed launch keeps one shared workload identity, even
    // after the launch tool finished and the foreground prompt settled. Legacy
    // delivery cannot establish liveness, so no running chip is claimed; the
    // independent entry keeps all three unknown records inspectable.
    await testPage.getByTestId("dockview-add-panel-btn").first().click();
    await testPage.getByTestId("add-panel-background-work").click();
    await expect(overview).toBeVisible();
    await expect(testPage.getByTestId("background-work-tab-history")).toHaveAttribute(
      "data-state",
      "active",
    );
    for (const shellID of SHELL_IDS) {
      await expect(testPage.getByTestId(`background-workload-card-${shellID}`)).toBeVisible();
    }
    await expect(testPage.getByTestId("background-work-chip")).toHaveCount(0);

    // AC-007.4 / AC-008.5: legacy delivery cannot establish liveness, so
    // History keeps the honest unknown status instead of claiming completion.
    for (const shellID of SHELL_IDS) {
      await expect(testPage.getByTestId(`background-work-state-${shellID}`)).toHaveText("Unknown");
    }

    // AC-009.4: a job opens its own central detail tab, with unavailable output
    // and no controls the runtime never advertised.
    await testPage.getByTestId(`open-workload-${SHELL_IDS[2]}`).click();
    const detail = testPage.getByTestId(`background-work-detail-${SHELL_IDS[2]}`);
    await expect(detail).toBeVisible();
    await expect(detail).toContainText("Output is not available for this job");
    await expect(testPage.getByTestId("stop-workload-button")).toHaveCount(0);
    await expect(testPage.getByTestId("interrupt-workload-button")).toHaveCount(0);
    await expect(testPage.getByTestId("background-work-actions-unavailable")).toBeVisible();

    // AC-009.2: the idle foreground accepts an ordinary new prompt while the
    // earlier jobs remain inspectable (AC-007.5). Return to Chat first: opening
    // a job focused its own central tab.
    await session.clickSessionChatTab();
    await session.waitForDirectInput(30_000);

    // A verified live sibling alone contributes the running count; the three
    // unsupported launches stay in History.
    await apiClient.recordBackgroundWorkload(settledSessionId, {
      work_id: "ses_e2e_shell_live",
      run_id: "ses_e2e_shell_live",
      kind: "shell",
      title: "Verified watcher",
      state: "running",
      revision: 1,
    });
    await expect(testPage.getByTestId("background-work-chip")).toHaveAccessibleName("1 background");
    await expect(unknownLabel).toHaveCount(0);
    await apiClient.recordBackgroundWorkload(settledSessionId, {
      work_id: "ses_e2e_shell_live",
      run_id: "ses_e2e_shell_live",
      kind: "shell",
      title: "Verified watcher",
      state: "completed",
      exit_code: 0,
      revision: 2,
    });
    await expect(testPage.getByTestId("background-work-chip")).toHaveCount(0);
    await expect(unknownLabel).toBeVisible();

    await session.sendMessage(UNSENT_DRAFT);
    await expect(session.activeChat()).toContainText(UNSENT_DRAFT);
    await expect(testPage.getByTestId("background-work-chip")).toHaveCount(0);
    await expect(unknownLabel).toHaveCount(0);
  });

  test("history remains reachable after a terminal job and no active count", async ({
    apiClient,
    seedData,
    testPage,
  }) => {
    test.setTimeout(120_000);
    const agentProfileId = await createOpenCodeProfile(apiClient);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "OpenCode background history",
      agentProfileId,
      {
        description: OPENCODE_FIXTURE_SCRIPT,
        repository_ids: [seedData.repositoryId],
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();

    let sessionId = task.session_id ?? "";
    if (!sessionId) {
      await expect
        .poll(
          async () => {
            const { sessions } = await apiClient.listTaskSessions(task.id);
            sessionId = sessions[0]?.id ?? "";
            return sessionId;
          },
          { message: "session row should be created", timeout: 30_000 },
        )
        .not.toBe("");
    }
    await expect
      .poll(
        async () => {
          const { workloads } = await apiClient.listBackgroundWorkloads(sessionId);
          return workloads.length;
        },
        { message: "the fixture should register three workloads", timeout: 30_000 },
      )
      .toBe(SHELL_IDS.length);

    // Resolve every job through the shared API with a terminal state. The
    // viewer, not a provider branch, must keep history reachable once the
    // running count is zero (AC-009.5).
    for (const shellID of SHELL_IDS) {
      await apiClient.recordBackgroundWorkload(sessionId, {
        work_id: shellID,
        run_id: shellID,
        kind: "shell",
        title: shellID,
        state: "completed",
        exit_code: 0,
        revision: 99,
      });
    }

    await expect(testPage.getByTestId("background-work-chip")).toHaveCount(0);
    await expect(testPage.getByTestId("background-work-history-chip")).toHaveCount(0);

    await testPage.getByTestId("dockview-add-panel-btn").first().click();
    await testPage.getByTestId("add-panel-background-work").click();
    await expect(testPage.getByTestId("background-work-overview")).toBeVisible();
    await expect(testPage.getByTestId("background-work-tab-history")).toHaveAttribute(
      "data-state",
      "active",
    );
    for (const shellID of SHELL_IDS) {
      await expect(testPage.getByTestId(`background-work-state-${shellID}`)).toHaveText(
        "Completed",
      );
    }
  });

  test("nested children stay live after the root turn and survive reload", async ({
    apiClient,
    seedData,
    testPage,
    backend,
    prCapture,
  }, testInfo) => {
    test.setTimeout(180_000);
    const signalFile = path.join(
      backend.tmpDir,
      `opencode-child-${Date.now()}-${testInfo.workerIndex}.signal`,
    );
    fs.rmSync(signalFile, { force: true });
    try {
      const agentProfileId = await createOpenCodeProfile(apiClient, [
        { key: "E2E_MOCK_AGENT_OPENCODE_CHILD_SIGNAL_FILE", value: signalFile },
      ]);
      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "OpenCode nested children",
        agentProfileId,
        {
          description: "/opencode-background-fixture nested",
          repository_ids: [seedData.repositoryId],
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
        },
      );
      let sessionId = task.session_id ?? "";
      await testPage.goto(`/t/${task.id}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      if (!sessionId) {
        await expect
          .poll(async () => (await apiClient.listTaskSessions(task.id)).sessions[0]?.id ?? "")
          .not.toBe("");
        sessionId = (await apiClient.listTaskSessions(task.id)).sessions[0].id;
      }
      await session.expectChatResponseVisible("Started two nested OpenCode children.");
      await session.waitForChatIdle({ timeout: 30_000 });
      await session.waitForDirectInput(30_000);

      await expect
        .poll(async () => {
          const { workloads } = await apiClient.listBackgroundWorkloads(sessionId);
          return workloads.map((workload) => `${workload.title}:${workload.state}`).sort();
        })
        .toEqual(["Check:running", "Explore:running"]);

      // Sending a normal prompt works while child jobs are active.
      await session.sendMessage("/e2e:simple-message");
      await session.expectChatResponseVisible(
        "This is a simple mock response for e2e testing.",
        0,
        {
          timeout: 30_000,
        },
      );
      await session.waitForChatIdle({ timeout: 30_000 });
      await session.waitForDirectInput(30_000);
      const replies = (await apiClient.listSessionMessages(sessionId)).messages.filter(
        (message) => message.author_type === "agent" && message.type === "message",
      ).length;

      const chat = session.activeChat();
      const rows = chat.locator('[data-testid="subagent-row"]');
      await expect(rows).toHaveCount(1, { timeout: 30_000 });
      const outerRow = rows.filter({ hasText: "Explore" });
      await expect(outerRow).toHaveCount(1, { timeout: 30_000 });
      await expect(outerRow).toHaveAttribute("data-state", "running");

      fs.writeFileSync(signalFile, "complete-outer");
      await expect
        .poll(async () => {
          const { workloads } = await apiClient.listBackgroundWorkloads(sessionId);
          return workloads.map((workload) => `${workload.title}:${workload.state}`).sort();
        })
        .toEqual(["Check:running", "Explore:completed"]);
      const chip = testPage.getByTestId("background-work-chip");
      await expect(chip).toHaveAccessibleName("1 agent");
      await expect(outerRow).toHaveAttribute("data-state", "completed");
      await expect(outerRow.getByLabel("Completed", { exact: true })).toHaveCount(1);

      await outerRow.click();
      const outerDetail = testPage.locator('[data-testid="agent-detail-panel"]:visible');
      await expect(outerDetail.getByTestId("agent-detail-title")).toHaveText("Explore");
      await expect(outerDetail.getByTestId("agent-detail-meta")).toContainText("Completed");
      const nestedRow = outerDetail
        .locator('[data-testid="subagent-row"]')
        .filter({ hasText: "Check" });
      await expect(nestedRow).toHaveCount(1, { timeout: 30_000 });
      await expect(nestedRow).toHaveAttribute("data-state", "running");
      await expect(nestedRow.getByLabel("Completed", { exact: true })).toHaveCount(0);

      await nestedRow.click();
      const checkDetail = testPage.locator('[data-testid="agent-detail-panel"]:visible');
      await expect(checkDetail.getByTestId("agent-detail-title")).toHaveText("Check");
      await expect(checkDetail.getByTestId("agent-detail-meta")).toContainText("Running");
      const checkBody = checkDetail.getByTestId("agent-detail-body");
      await expect(checkBody).not.toContainText("late-inner-text-marker");
      fs.writeFileSync(signalFile, "late-tool");
      await expect(checkBody).toContainText("late-inner-text-marker", { timeout: 30_000 });
      await expect(checkBody).toContainText("late-inner-marker");
      const desktopScrollOk = await checkDetail.evaluate((el) => {
        const body = el.querySelector('[data-testid="agent-detail-body"]');
        return Boolean(
          body &&
          getComputedStyle(body).overflowY === "auto" &&
          body.scrollWidth <= body.clientWidth &&
          document.documentElement.scrollWidth <= window.innerWidth,
        );
      });
      expect(desktopScrollOk).toBe(true);
      await prCapture.screenshot("nested-desktop-running", {
        caption:
          "Desktop: nested Check agent detail shows streamed text and late tool activity with one scroll owner",
      });

      fs.writeFileSync(signalFile, "interrupt-inner");
      await expect
        .poll(async () => {
          const { workloads } = await apiClient.listBackgroundWorkloads(sessionId);
          return workloads.map((workload) => `${workload.title}:${workload.state}`).sort();
        })
        .toEqual(["Check:interrupted", "Explore:completed"]);
      await expect(checkDetail.getByTestId("agent-detail-meta")).toContainText("Stopped", {
        timeout: 30_000,
      });
      await expect(checkBody).toContainText("late-inner-text-marker");
      await expect(checkBody).toContainText("late-inner-marker");

      await session.clickSessionChatTab();
      await expect(chat).toBeVisible();
      await expect(chip).toHaveCount(0);
      await expect(rows).toHaveCount(1);
      await expect(outerRow).toHaveAttribute("data-state", "completed");
      await expect(outerRow.getByLabel("Completed", { exact: true })).toHaveCount(1);

      const afterMessages = (await apiClient.listSessionMessages(sessionId)).messages;
      expect(
        afterMessages.filter(
          (message) => message.author_type === "agent" && message.type === "message",
        ),
      ).toHaveLength(replies);

      await testPage.reload();
      await session.waitForLoad();
      await session.waitForChatIdle({ timeout: 30_000 });
      await session.waitForDirectInput(30_000);
      await expectPersistedNestedOutcomes(apiClient, sessionId);
      const reloadedRows = session.activeChat().locator('[data-testid="subagent-row"]');
      await expect(reloadedRows).toHaveCount(1, { timeout: 30_000 });
      const reloadedOuter = reloadedRows.filter({ hasText: "Explore" });
      await expect(reloadedOuter).toHaveCount(1, { timeout: 30_000 });
      await expect(reloadedOuter).toHaveAttribute("data-state", "completed");
      await expect(reloadedOuter.getByLabel("Completed", { exact: true })).toHaveCount(1);
      await reloadedOuter.click();
      const reloadedOuterDetail = testPage.locator('[data-testid="agent-detail-panel"]:visible');
      await expect(reloadedOuterDetail.getByTestId("agent-detail-title")).toHaveText("Explore");
      await expect(reloadedOuterDetail.getByTestId("agent-detail-meta")).toContainText("Completed");
      const reloadedNested = reloadedOuterDetail
        .locator('[data-testid="subagent-row"]')
        .filter({ hasText: "Check" });
      await expect(reloadedNested).toHaveCount(1, { timeout: 30_000 });
      await expect(reloadedNested).toHaveAttribute("data-state", "stopped");
      await expect(reloadedNested.getByLabel("Stopped", { exact: true })).toHaveCount(1);
      await reloadedNested.click();
      const reloadedDetail = testPage.locator('[data-testid="agent-detail-panel"]:visible');
      await expect(reloadedDetail.getByTestId("agent-detail-title")).toHaveText("Check");
      await expect(reloadedDetail.getByTestId("agent-detail-meta")).toContainText("Stopped");
      const reloadedBody = reloadedDetail.getByTestId("agent-detail-body");
      await expect(reloadedBody).toContainText("late-inner-text-marker");
      await expect(reloadedBody).toContainText("late-inner-marker");
      await expect
        .poll(async () => {
          const { workloads } = await apiClient.listBackgroundWorkloads(sessionId);
          return workloads.map((workload) => `${workload.title}:${workload.state}`).sort();
        })
        .toEqual(["Check:interrupted", "Explore:completed"]);
      await expect(testPage.getByTestId("background-work-chip")).toHaveCount(0);
      await prCapture.screenshot("nested-desktop-reloaded", {
        caption:
          "Desktop after reload: nested agent details retain completed and stopped outcomes with late activity",
      });

      await testPage.getByTestId("dockview-add-panel-btn").first().click();
      await testPage.getByTestId("add-panel-agents").click();
      const agentsPanel = testPage.getByTestId("agents-panel");
      await expect(agentsPanel).toBeVisible();
      const panelList = agentsPanel.getByTestId("agents-panel-list");
      await expect(panelList.locator('[data-testid^="agent-list-item-"]')).toHaveCount(2);
      const panelOuter = panelList
        .locator('[data-testid^="agent-list-item-"]')
        .filter({ hasText: "Explore" });
      await expect(panelOuter.getByLabel("Completed", { exact: true })).toHaveCount(1);
      const panelInner = panelList
        .locator('[data-testid^="agent-list-item-"]')
        .filter({ hasText: "Check" });
      await expect(panelInner.getByLabel("Stopped", { exact: true })).toHaveCount(1);
      await expect(panelInner).toHaveCSS("padding-left", "16px");
    } finally {
      fs.rmSync(signalFile, { force: true });
    }
  });
});
