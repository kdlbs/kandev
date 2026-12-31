/**
 * Phone coverage for OpenCode background inspection (REQ-AGENTS-BACKGROUND-WORK-009).
 * Same deterministic OpenCode 2.2.0 launch fixture as the desktop suite. Legacy
 * delivery cannot establish liveness, so the running-only composer chip stays
 * absent and the independent Panels entry opens History.
 *
 * Observation-only scope: the producer ends delivery with the foreground
 * prompt, so History keeps unknown activity and no unsupported controls appear.
 */
import { commandJourney } from "../../helpers/command-wait";
import fs from "node:fs";
import path from "node:path";
import { expect, test } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import type { ApiClient } from "../../helpers/api-client";
import { SessionPage } from "../../pages/session-page";

const OPENCODE_FIXTURE_SCRIPT = "/opencode-background-fixture auto";
const SHELL_IDS = ["ses_e2e_shell_ci", "ses_e2e_shell_await", "ses_e2e_shell_tests"];
const UNSENT_DRAFT = "keep this draft while I inspect the jobs";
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

  const profile = await apiClient.createAgentProfile(agentId, `OpenCode Mobile E2E ${Date.now()}`, {
    model: "mock-fast",
    ...(envVars ? { env_vars: envVars } : {}),
  });
  return profile.id;
}

test.describe("OpenCode background inspection on a phone", () => {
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

  test("command wait and recovery", async ({ testPage, apiClient, seedData }, info) => {
    test.setTimeout(180000);
    await commandJourney(
      { page: testPage, api: apiClient, seed: seedData },
      await createOpenCodeProfile(apiClient),
      info,
    );
  });

  test("independent Panels entry keeps unknown history and the full-height detail honest", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(180_000);
    const agentProfileId = await createOpenCodeProfile(apiClient);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "OpenCode phone background",
      agentProfileId,
      {
        description: OPENCODE_FIXTURE_SCRIPT,
        repository_ids: [seedData.repositoryId],
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );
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

    // Phone coverage exercises the page's initial workload snapshot. Wait for
    // the three unknown observations to be durable before navigation so the
    // one-time list fetch cannot race their commit.
    await expect
      .poll(
        async () => {
          const response = await apiClient.rawRequest(
            "GET",
            `/api/v1/task-sessions/${sessionId}/background-work`,
          );
          if (!response.ok) return [];
          const { workloads } = (await response.json()) as {
            workloads: Array<{ work_id: string; state: string }>;
          };
          return SHELL_IDS.map(
            (workId) => workloads.find((workload) => workload.work_id === workId)?.state ?? "",
          );
        },
        { message: "OpenCode should persist all three unknown jobs", timeout: 30_000 },
      )
      .toEqual(SHELL_IDS.map(() => "unknown"));

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();

    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          return sessions[0]?.state ?? "";
        },
        { message: "the foreground turn should settle", timeout: 30_000 },
      )
      .toBe("WAITING_FOR_INPUT");
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          const sessionId = sessions[0]?.id ?? "";
          if (!sessionId) {
            return 0;
          }
          const { workloads } = await apiClient.listBackgroundWorkloads(sessionId);
          return workloads.length;
        },
        { message: "automatic launches should enter history", timeout: 30_000 },
      )
      .toBe(SHELL_IDS.length);
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          return sessions[0]?.state ?? "";
        },
        { message: "the automatic turn should return to input", timeout: 30_000 },
      )
      .toBe("WAITING_FOR_INPUT");

    const unknownLabel = testPage.getByTestId(UNKNOWN_LABEL_TEST_ID);
    await expect(testPage.getByTestId("background-work-chip")).toHaveCount(0);
    await expect(testPage.getByTestId("background-work-history-chip")).toHaveCount(0);
    await expect(unknownLabel).toBeVisible();
    await expect(unknownLabel).toHaveAccessibleName(UNKNOWN_LABEL_TEXT);

    await testPage.reload();
    await session.waitForLoad();
    await expect(unknownLabel).toBeVisible();
    await expect(unknownLabel).toHaveAccessibleName(UNKNOWN_LABEL_TEXT);
    await prCapture.screenshot("unknown-label-phone", {
      caption: "Phone: recent unknown jobs label above the composer opens full-height History",
    });

    // AC-008.1 / AC-008.2: the phone label opens full-height History and keeps the draft.
    const editor = await session.fillMessage(UNSENT_DRAFT);
    await unknownLabel.tap();
    const unknownDrawer = testPage.getByTestId("background-work-drawer-content");
    await expect(unknownDrawer).toBeVisible();
    const drawerBox = await unknownDrawer.boundingBox();
    expect(drawerBox).not.toBeNull();
    expect(drawerBox!.height).toBeGreaterThanOrEqual((testPage.viewportSize()?.height ?? 0) * 0.8);
    await expect(testPage.getByTestId("background-work-tab-history")).toHaveAttribute(
      "data-state",
      "active",
    );
    for (const shellID of SHELL_IDS) {
      await expect(testPage.getByTestId(`background-workload-card-${shellID}`)).toBeVisible();
      await expect(testPage.getByTestId(`background-work-state-${shellID}`)).toHaveText("Unknown");
    }
    await prCapture.screenshot("unknown-label-history-phone", {
      caption: "Phone: full-height History lists the unknown jobs",
    });
    await testPage.getByTestId("background-work-overview-close").tap();
    await expect(unknownDrawer).toHaveCount(0);
    await expect(editor).toHaveText(UNSENT_DRAFT);
    await expect(unknownLabel).toBeVisible();
    // A focused composer would open the phone keyboard.
    await expect(editor).not.toBeFocused();

    // The independent Panels entry keeps the same History and detail behavior.
    await testPage.getByTestId("mobile-task-views-trigger").tap();
    await testPage.getByTestId("mobile-background-work-open").tap();

    const panel = testPage.getByTestId("background-work-mobile-panel");
    await expect(panel).toBeVisible();
    await expect(testPage.getByTestId("background-work-tab-history")).toHaveAttribute(
      "data-state",
      "active",
    );
    for (const shellID of SHELL_IDS) {
      await expect(testPage.getByTestId(`background-workload-card-${shellID}`)).toBeVisible();
      await expect(testPage.getByTestId(`background-work-state-${shellID}`)).toHaveText("Unknown");
    }

    // Resolve one job as failed with a real exit code and retained output. The
    // legacy OpenCode producer never delivers this, and the phone detail must
    // show the same retained outcome as desktop.
    await apiClient.recordBackgroundWorkload(sessionId, {
      work_id: SHELL_IDS[2],
      run_id: SHELL_IDS[2],
      kind: "shell",
      title: "Local tests",
      state: "failed",
      exit_code: 2,
      output: "checks failed: 2 tests",
      revision: 99,
    });
    await expect(testPage.getByTestId(`background-work-state-${SHELL_IDS[2]}`)).toHaveText(
      "Failed",
    );

    // A job opens a focused full-height surface with one scroll owner.
    await testPage.getByTestId(`open-workload-${SHELL_IDS[2]}`).tap();
    const detail = testPage.getByTestId("background-work-drawer-detail");
    await expect(detail).toBeVisible();
    const viewport = testPage.viewportSize();
    const detailBox = await detail.boundingBox();
    expect(detailBox).not.toBeNull();
    expect(detailBox!.height).toBeGreaterThanOrEqual((viewport?.height ?? 0) * 0.8);

    // Coarse-pointer actions meet the 44px minimum.
    const back = testPage.getByTestId("background-work-drawer-back");
    const backBox = await back.boundingBox();
    expect(backBox).not.toBeNull();
    expect(backBox!.height).toBeGreaterThanOrEqual(44);
    expect(backBox!.width).toBeGreaterThanOrEqual(44);

    // No document-level horizontal overflow while the detail surface is open.
    const horizontalOverflow = await testPage.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(horizontalOverflow).toBeLessThanOrEqual(0);

    // Retained outcome travels to the phone: exit status and output.
    await expect(testPage.getByTestId("background-work-drawer-exit")).toHaveText("Exit 2");
    await expect(detail).toContainText("checks failed: 2 tests");

    // Unsupported controls stay absent after the terminal transition.
    await expect(testPage.getByTestId("stop-workload-button")).toHaveCount(0);
    await expect(testPage.getByTestId("interrupt-workload-button")).toHaveCount(0);

    // Back restores the list context, including its History tab.
    await back.tap();
    await expect(testPage.getByTestId("background-work-tab-history")).toHaveAttribute(
      "data-state",
      "active",
    );
    await expect(testPage.getByTestId(`background-workload-card-${SHELL_IDS[2]}`)).toBeVisible();

    // Dismissal returns focus to the Panels trigger and preserves the draft.
    await testPage.getByTestId("background-work-overview-close").tap();
    await expect(panel).toHaveCount(0);
    await expect(editor).toHaveText(UNSENT_DRAFT);
    await expect(testPage.getByTestId("mobile-task-views-trigger")).toBeFocused();

    // AC-008.2: sending the message removes the recent unknown label.
    await session.tapSubmitWhenReady();
    await expect(session.activeChat()).toContainText(UNSENT_DRAFT);
    await expect(unknownLabel).toHaveCount(0);
  });

  test("nested OpenCode children expand and keep outcomes after reload on a phone", async ({
    apiClient,
    seedData,
    testPage,
    backend,
    prCapture,
  }, testInfo) => {
    test.setTimeout(180_000);
    const signalFile = path.join(
      backend.tmpDir,
      `mobile-opencode-child-${Date.now()}-${testInfo.workerIndex}.signal`,
    );
    fs.rmSync(signalFile, { force: true });
    try {
      const agentProfileId = await createOpenCodeProfile(apiClient, [
        { key: "E2E_MOCK_AGENT_OPENCODE_CHILD_SIGNAL_FILE", value: signalFile },
      ]);
      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "OpenCode phone nested children",
        agentProfileId,
        {
          description: "/opencode-background-fixture nested",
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

      const cards = session.chat.locator('[data-testid="subagent-card"]');
      await expect(cards).toHaveCount(1, { timeout: 30_000 });
      const outerCard = cards.filter({ hasText: "Explore" });
      await expect(outerCard).toHaveCount(1, { timeout: 30_000 });
      await outerCard.getByRole("button").first().click();
      const innerCard = outerCard.getByTestId("subagent-card");
      await expect(innerCard).toHaveCount(1);
      await innerCard.getByRole("button").first().click();

      fs.writeFileSync(signalFile, "complete-outer");
      await expect
        .poll(async () => {
          const { workloads } = await apiClient.listBackgroundWorkloads(sessionId);
          return workloads.map((workload) => `${workload.title}:${workload.state}`).sort();
        })
        .toEqual(["Check:running", "Explore:completed"]);
      await expect(testPage.getByTestId("background-work-chip")).toHaveAccessibleName(
        "1 Background Job",
      );

      await expect(outerCard.getByLabel("Completed", { exact: true })).toHaveCount(1);
      await expect(innerCard).toContainText("Working...");
      await expect(innerCard.getByLabel("Completed", { exact: true })).toHaveCount(0);

      const runningWorkloads = (await apiClient.listBackgroundWorkloads(sessionId)).workloads;
      const runningCheckID = runningWorkloads.find(
        (workload) => workload.title === "Check",
      )?.work_id;
      expect(runningCheckID).toBeTruthy();

      await testPage.getByTestId("background-work-chip").tap();
      await testPage.getByTestId(`background-work-open-button-${runningCheckID}`).tap();
      const mobileDetail = testPage.getByTestId("background-work-drawer-detail");
      await expect(mobileDetail).toBeVisible();
      await expect(mobileDetail).not.toContainText("late-inner-text-marker");
      fs.writeFileSync(signalFile, "late-tool");
      await expect(mobileDetail).toContainText("late-inner-text-marker", { timeout: 30_000 });
      await expect(
        mobileDetail
          .getByTestId("background-work-detail-scroll")
          .getByTestId("background-work-activity"),
      ).toContainText("late-inner-marker");
      await waitForFiniteAnimations(testPage.getByTestId("background-work-drawer-content"));
      const backBox = await testPage.getByTestId("background-work-drawer-back").boundingBox();
      const closeBox = await testPage.getByTestId("background-work-drawer-close").boundingBox();
      expect(backBox!.height).toBeGreaterThanOrEqual(44);
      expect(backBox!.width).toBeGreaterThanOrEqual(44);
      expect(closeBox!.height).toBeGreaterThanOrEqual(44);
      expect(closeBox!.width).toBeGreaterThanOrEqual(44);
      const phoneOverflow = await testPage.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth,
      );
      expect(phoneOverflow).toBe(false);
      await prCapture.screenshot("nested-phone-running", {
        caption:
          "Phone: running Check job detail shows tool activity and streamed text with 44px controls",
      });

      fs.writeFileSync(signalFile, "interrupt-inner");
      await expect
        .poll(async () => {
          const { workloads } = await apiClient.listBackgroundWorkloads(sessionId);
          return workloads.map((workload) => `${workload.title}:${workload.state}`).sort();
        })
        .toEqual(["Check:interrupted", "Explore:completed"]);
      await expect(mobileDetail).toContainText("late-inner-text-marker");
      await expect(mobileDetail.getByTestId("background-work-activity")).toContainText(
        "late-inner-marker",
      );
      await testPage.getByTestId("background-work-drawer-close").tap();
      await expect(testPage.getByTestId("background-work-chip")).toHaveCount(0);

      const { workloads } = await apiClient.listBackgroundWorkloads(sessionId);
      const exploreID = workloads.find((workload) => workload.title === "Explore")?.work_id ?? "";
      const checkID = workloads.find((workload) => workload.title === "Check")?.work_id ?? "";
      expect(exploreID).not.toBe("");
      expect(checkID).not.toBe("");

      await testPage.reload();
      await session.waitForLoad();
      await session.waitForChatIdle({ timeout: 30_000 });
      await session.waitForDirectInput(30_000);
      await expectPersistedNestedOutcomes(apiClient, sessionId);
      const reloadedCards = session.chat.locator('[data-testid="subagent-card"]');
      await expect(reloadedCards).toHaveCount(1, { timeout: 30_000 });
      const reloadedOuter = reloadedCards.filter({ hasText: "Explore" });
      await expect(reloadedOuter).toHaveCount(1, { timeout: 30_000 });
      await reloadedOuter.getByRole("button").first().click();
      const reloadedInner = reloadedOuter.getByTestId("subagent-card");
      await expect(reloadedInner).toHaveCount(1);
      await reloadedInner.getByRole("button").first().click();
      await expect(reloadedInner).toContainText("late-inner-marker");
      await expect(reloadedOuter.getByLabel("Completed", { exact: true })).toHaveCount(1);
      await expect(reloadedInner.getByLabel("Cancelled", { exact: true })).toHaveCount(1);
      await prCapture.screenshot("nested-phone-reloaded", {
        caption:
          "Phone after reload: expanded nested cards retain completed and cancelled outcomes with the late tool",
      });

      await testPage.getByTestId("mobile-task-views-trigger").tap();
      await testPage.getByTestId("mobile-background-work-open").tap();
      const panel = testPage.getByTestId("background-work-mobile-panel");
      await expect(panel).toBeVisible();
      await expect(testPage.getByTestId("background-work-tab-history")).toHaveAttribute(
        "data-state",
        "active",
      );
      await expect(testPage.getByTestId(`background-work-state-${exploreID}`)).toHaveText(
        "Completed",
      );
      await expect(testPage.getByTestId(`background-work-state-${checkID}`)).toHaveText(
        "Interrupted",
      );
      await testPage.getByTestId(`open-workload-${checkID}`).tap();
      const reloadedDetail = testPage.getByTestId("background-work-drawer-detail");
      await expect(reloadedDetail).toBeVisible();
      await expect(reloadedDetail).toContainText("late-inner-text-marker");
      await expect(reloadedDetail.getByTestId("background-work-activity")).toContainText(
        "late-inner-marker",
      );
      const reloadedOverflow = await testPage.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth,
      );
      expect(reloadedOverflow).toBe(false);
      await prCapture.screenshot("nested-phone-detail-reloaded", {
        caption:
          "Phone after reload: settled Check job detail retains tool activity and streamed text",
      });
    } finally {
      fs.rmSync(signalFile, { force: true });
    }
  });
});
