import { test, expect } from "../../fixtures/test-base";
import {
  createContinuationFixture,
  hasAttestedContinuationRefusal,
  waitForContinuationMessage,
  waitForNativeContinuationPrompt,
  assertNativeContinuationTrace,
  assertNativeNoContinuationTrace,
  assertContinuationSettingRetired,
} from "../../helpers/provider-interruption-continuation";
import { SessionPage } from "../../pages/session-page";
import { watchWs } from "../../helpers/causal-waits";
import fs from "node:fs";
import path from "node:path";
import { useLegacyMockAgent } from "../../helpers/legacy-mock-agent";

useLegacyMockAgent();

test.setTimeout(480_000);

for (const scenario of [
  "read",
  "write",
  "shell",
  "pending-v3",
  "output",
  "read-restore-transient",
  "read-restore-hard",
]) {
  test(`integration: ${scenario} continues in the same live native conversation without original prompt replay`, async ({
    backend,
    apiClient,
    seedData,
  }) => {
    const fixture = await createContinuationFixture(backend, apiClient, seedData, scenario);
    try {
      const result = await waitForContinuationMessage(
        apiClient,
        fixture.sessionId,
        (message) => message.content?.includes("Mock continuation complete:") === true,
      );
      expect(result.content).toContain("original=1 continuation=1");
      assertNativeContinuationTrace(fixture.tracePath, scenario);
      await expect
        .poll(
          async () =>
            (await apiClient.listTaskSessions(fixture.taskId)).sessions.find(
              (session) => session.id === fixture.sessionId,
            )?.state,
          { timeout: 30_000, message: "accepted continuation reaches terminal settlement" },
        )
        .toBe("WAITING_FOR_INPUT");
      const { messages } = await apiClient.listSessionMessages(fixture.sessionId);
      expect(
        messages.some((message) => message.content?.includes("partial history preserved")),
      ).toBe(true);
      expect(messages.filter((message) => message.metadata?.retrying === true)).toHaveLength(0);
      expect(
        messages.filter(
          (message) => message.author_type === "user" && message.content === "continue",
        ),
      ).toHaveLength(0);
      const { turns } = await apiClient.listSessionTurns(fixture.sessionId);
      const agentTurns = turns.filter((turn) => turn.metadata?.lifecycle_only !== true);
      expect(agentTurns).toHaveLength(2);
      expect(agentTurns.every((turn) => turn.completed_at)).toBe(true);
      const interrupted = agentTurns.filter((turn) => turn.metadata?.interrupted === true);
      expect(interrupted).toHaveLength(1);
      expect(interrupted[0].completed_at).toBe(interrupted[0].started_at);
    } catch (error) {
      const logPath = path.join(backend.tmpDir, ".kandev", "logs", "backend-logs.log");
      console.warn(String(error));
      console.warn(
        JSON.stringify(
          (await apiClient.listTaskSessions(fixture.taskId)).sessions.map(({ id, state }) => ({
            id,
            state,
          })),
        ),
      );
      const stacks = await fetch(`${backend.baseUrl}/debug/pprof/goroutine?debug=2`);
      if (stacks.ok) {
        const dump = await stacks.text();
        await test
          .info()
          .attach("continuation-goroutines", { body: dump, contentType: "text/plain" });
        console.warn("Attached continuation goroutine dump to the test result.");
      }
      if (fs.existsSync(logPath)) {
        console.warn(
          fs
            .readFileSync(logPath, "utf8")
            .split("\n")
            .filter((line) =>
              /agent.completed|stale resume|turn complete|continuation|prompt_generation|native conversation|network is unreachable|bootstrap/.test(
                line,
              ),
            )
            .slice(-40)
            .join("\n"),
        );
      }
      throw error;
    } finally {
      await fixture.dispose();
    }
  });
}

test("desktop: confirmed continuation dismisses recovery feedback", async ({
  testPage,
  backend,
  apiClient,
  seedData,
  prCapture,
}) => {
  const fixture = await createContinuationFixture(backend, apiClient, seedData, "read-hold");
  const gateway = watchWs(testPage);
  try {
    await testPage.goto(`/t/${fixture.taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await waitForContinuationMessage(
      apiClient,
      fixture.sessionId,
      (message) => message.content?.includes("Mock continuation accepted:") === true,
    );
    const notice = await waitForContinuationMessage(
      apiClient,
      fixture.sessionId,
      (message) => message.metadata?.recovery_activity_confirmed === true,
    );
    await expect(session.activeChat()).toContainText("Mock continuation accepted:");
    await expect(session.agentStatus()).toBeVisible();
    await expect(session.transientRetryCard()).toHaveCount(0);
    await expect(session.recoveryCancelRetryButton()).toHaveCount(0);
    await expect(session.cancelAgentButton()).toBeVisible();
    await expect(session.activeChat().getByText("continue", { exact: true })).toHaveCount(0);
    assertNativeContinuationTrace(fixture.tracePath, "read-hold");
    const screenshot = path.join(backend.tmpDir, "provider-interruption-continuation-desktop.png");
    await testPage.screenshot({ path: screenshot });
    await test.info().attach("desktop continuation running", {
      path: screenshot,
      contentType: "image/png",
    });
    await prCapture.screenshot("desktop-confirmed-continuation-dismissed", {
      caption: "Desktop Task Chat after the confirmed continuation notice is dismissed.",
    });
    await testPage.reload();
    await session.waitForLoad();
    await expect(session.activeChat()).toContainText("Mock continuation accepted:");
    await expect(session.agentStatus()).toBeVisible();
    await expect(session.transientRetryCard()).toHaveCount(0);
    await expect(session.recoveryCancelRetryButton()).toHaveCount(0);
    await expect(session.cancelAgentButton()).toBeVisible();
    const after = await waitForContinuationMessage(
      apiClient,
      fixture.sessionId,
      (message) => message.metadata?.recovery_activity_confirmed === true,
    );
    expect(after.id).toBe(notice.id);
    await expect(session.activeChat().getByText("continue", { exact: true })).toHaveCount(0);
    const { messages: reloadedMessages } = await apiClient.listSessionMessages(fixture.sessionId);
    expect(
      reloadedMessages.some((message) => message.metadata?.recovery_activity_confirmed === true),
    ).toBe(true);
    expect(
      reloadedMessages.filter(
        (message) => message.author_type === "user" && message.content === "continue",
      ),
    ).toHaveLength(0);
    const viewer = await testPage.context().newPage();
    try {
      await viewer.goto(`/t/${fixture.taskId}`);
      const second = new SessionPage(viewer);
      await second.waitForLoad();
      await expect(second.activeChat()).toContainText("Mock continuation accepted:");
      await expect(second.agentStatus()).toBeVisible();
      await expect(second.transientRetryCard()).toHaveCount(0);
      await expect(second.recoveryCancelRetryButton()).toHaveCount(0);
      await expect(second.cancelAgentButton()).toBeVisible();
      await expect(second.activeChat().getByText("continue", { exact: true })).toHaveCount(0);
      assertNativeContinuationTrace(fixture.tracePath, "read-hold");
    } finally {
      await viewer.close();
    }
    const cancelResponse = gateway.waitForResponse("agent.cancel", {
      timeout: 35_000,
      requestWhere: (payload) => payload.session_id === fixture.sessionId,
    });
    await session.cancelAgentButton().click();
    await cancelResponse;
    await expect
      .poll(
        async () =>
          (await apiClient.listTaskSessions(fixture.taskId)).sessions.find(
            (candidate) => candidate.id === fixture.sessionId,
          )?.state,
      )
      .toBe("WAITING_FOR_INPUT");
    await session.waitForDirectInput();
    await expect(session.transientRetryCard()).toHaveCount(0);
    await expect(session.agentStatus()).not.toBeVisible();
    assertNativeContinuationTrace(fixture.tracePath, "read-hold");
    await session.sendMessage("continue");
    await waitForContinuationMessage(
      apiClient,
      fixture.sessionId,
      (message) => message.author_type === "user" && message.content === "continue",
    );
    await expect(
      session
        .activeChat()
        .getByTestId("user-message-bubble")
        .getByText("continue", { exact: true }),
    ).toBeVisible();
    await waitForContinuationMessage(
      apiClient,
      fixture.sessionId,
      (message) =>
        message.author_type === "agent" &&
        message.content?.includes('completed the analysis of your request: "continue"') === true,
    );
    await session.sendMessageViaButton("/continuation-output");
    await waitForContinuationMessage(
      apiClient,
      fixture.sessionId,
      (message) =>
        message.metadata?.retrying === true &&
        message.metadata?.recovery_phase === "waiting" &&
        message.metadata?.recovery_activity_confirmed !== true,
    );
    await expect(session.transientRetryCard()).toContainText("Continuing in", { timeout: 30_000 });
    await expect(session.transientRetryCard()).not.toContainText("Agent resumed");
    await expect(session.recoveryCancelRetryButton()).toBeVisible();
  } catch (error) {
    console.warn(
      JSON.stringify(
        (await apiClient.listTaskSessions(fixture.taskId)).sessions.map(({ id, state }) => ({
          id,
          state,
        })),
      ),
    );
    console.warn(JSON.stringify(await apiClient.listSessionMessages(fixture.sessionId)));
    console.warn(await testPage.locator("body").innerText());
    throw error;
  } finally {
    await fixture.dispose();
  }
});

for (const scenario of ["pending", "unknown"]) {
  test(`desktop: ${scenario} refuses replay and keeps the live runtime`, async ({
    testPage,
    backend,
    apiClient,
    seedData,
  }) => {
    const fixture = await createContinuationFixture(backend, apiClient, seedData, scenario);
    try {
      await testPage.goto(`/t/${fixture.taskId}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      const failure = await waitForContinuationMessage(
        apiClient,
        fixture.sessionId,
        (message) => message.metadata?.runtime_retained === true,
      );
      expect(hasAttestedContinuationRefusal(failure, "unsafe_work", 0)).toBe(true);
      await expect(session.activeChat()).toContainText(
        "Kandev cannot continue automatically because a tool is pending or its outcome is uncertain.",
      );
      await expect(session.recoveryResumeButton()).toHaveCount(0);
      await expect(session.recoveryFreshButton()).toHaveCount(0);
      await expect(session.transientRetryCard()).toBeHidden();
      await expect(testPage.getByTestId("session-recovery-card")).toHaveCount(0);
      await expect
        .poll(
          async () =>
            (await apiClient.listTaskSessions(fixture.taskId)).sessions.find(
              (candidate) => candidate.id === fixture.sessionId,
            )?.state,
        )
        .toBe("WAITING_FOR_INPUT");
      assertNativeNoContinuationTrace(fixture.tracePath, scenario);
    } catch (error) {
      console.warn(
        JSON.stringify(
          (await apiClient.listTaskSessions(fixture.taskId)).sessions.map(({ id, state }) => ({
            id,
            state,
          })),
        ),
      );
      console.warn(JSON.stringify(await apiClient.listSessionMessages(fixture.sessionId)));
      console.warn(await testPage.locator("body").innerText());
      throw error;
    } finally {
      await fixture.dispose();
    }
  });
}

test("desktop: retired continuation setting cannot disable recovery", async ({
  testPage,
  backend,
  apiClient,
  seedData,
  prCapture,
}) => {
  const fixture = await createContinuationFixture(backend, apiClient, seedData, "read", {
    env: { KANDEV_FEATURES_PROVIDER_INTERRUPTION_CONTINUATION: "false" },
  });
  try {
    await testPage.goto(`/t/${fixture.taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const completion = await waitForContinuationMessage(
      apiClient,
      fixture.sessionId,
      (message) => message.content?.includes("Mock continuation complete:") === true,
    );
    expect(completion.content).toContain("original=1 continuation=1");
    expect(completion.content).toContain("native=");
    assertNativeContinuationTrace(fixture.tracePath, "read");
    const { messages } = await apiClient.listSessionMessages(fixture.sessionId);
    expect(
      messages.filter(
        (message) => message.author_type === "user" && message.content === "continue",
      ),
    ).toHaveLength(0);
    await expect(session.activeChat()).toContainText("Mock continuation complete:");
    await assertContinuationSettingRetired(testPage, backend);
    if (prCapture.capturing) {
      await prCapture.screenshot("retired-continuation-toggle-desktop", {
        caption: "Feature Toggles no longer exposes interruption continuation.",
        fullPage: true,
      });
    }
  } finally {
    await fixture.dispose();
  }
});

test("desktop: Cancel while waiting prevents native restore", async ({
  testPage,
  backend,
  apiClient,
  seedData,
}) => {
  const fixture = await createContinuationFixture(backend, apiClient, seedData, "read-hold", {
    prepareOnly: true,
    deferInterruption: true,
  });
  try {
    await testPage.goto(`/t/${fixture.taskId}?sessionId=${fixture.sessionId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.sendMessageViaButton("/continuation-read-hold");
    fixture.releaseInterruption();
    await expect(session.transientRetryCard()).toContainText("Continuing in", { timeout: 30_000 });
    await session.recoveryCancelRetryButton().click();
    const cancelled = await waitForContinuationMessage(
      apiClient,
      fixture.sessionId,
      (message) => message.metadata?.recovery_disposition === "cancelled",
    );
    expect(cancelled.metadata?.attempts_started).toBe(0);
    expect(cancelled.metadata?.runtime_retained).toBe(true);
    await expect(session.recoveryResumeButton()).toHaveCount(0);
    await expect(session.recoveryFreshButton()).toHaveCount(0);
    await expect(session.transientRetryCard()).toBeHidden();
    await expect
      .poll(
        async () =>
          (await apiClient.listTaskSessions(fixture.taskId)).sessions.find(
            (candidate) => candidate.id === fixture.sessionId,
          )?.state,
      )
      .toBe("WAITING_FOR_INPUT");
    await expect(
      session.activeChat().locator('.tiptap.ProseMirror[contenteditable="true"]'),
    ).toBeVisible();
    assertNativeNoContinuationTrace(fixture.tracePath, "read-hold");
  } finally {
    await fixture.dispose();
  }
});

for (const scenario of ["read-ambiguous"]) {
  test(`desktop: ${scenario} stops automatic recovery without replay`, async ({
    testPage,
    backend,
    apiClient,
    seedData,
  }) => {
    const fixture = await createContinuationFixture(backend, apiClient, seedData, scenario);
    try {
      await testPage.goto(`/t/${fixture.taskId}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      const recovery = await waitForContinuationMessage(
        apiClient,
        fixture.sessionId,
        (message) =>
          message.metadata?.recovery_mode === "continue" &&
          message.metadata?.recovery_actions === true,
      );
      expect(recovery.metadata?.attempts_started).toBe(1);
      expect(recovery.metadata?.recovery_disposition).toBe("manual");
      await expect(session.recoveryResumeButton()).toBeVisible();
      await expect(session.transientRetryCard()).toBeHidden();
      if (scenario === "read-ambiguous") {
        assertNativeContinuationTrace(fixture.tracePath, scenario);
      } else {
        const trace = fs.readFileSync(fixture.tracePath, "utf8");
        expect(trace).not.toContain(
          "Your previous turn was interrupted by a temporary connection failure.",
        );
        expect(trace.match(/"event":"session_new"/g)).toHaveLength(1);
      }
    } finally {
      await fixture.dispose();
    }
  });
}

test("desktop: queued human work takes priority over automatic continuation", async ({
  testPage,
  backend,
  apiClient,
  seedData,
}) => {
  const fixture = await createContinuationFixture(backend, apiClient, seedData, "read-hold");
  try {
    await waitForContinuationMessage(
      apiClient,
      fixture.sessionId,
      (message) => message.metadata?.recovery_phase === "waiting",
    );
    const identity = await apiClient.getQueueSessionIdentity(fixture.taskId, fixture.sessionId);
    await apiClient.setQueueAutoRun(identity, false);
    await apiClient.queueMessage(identity, "new human request awaiting explicit dispatch");
    await waitForContinuationMessage(
      apiClient,
      fixture.sessionId,
      (message) => message.metadata?.runtime_retained === true,
    );
    const queue = await apiClient.getQueueStatus(identity);
    expect(queue.count).toBe(1);
    expect(queue.entries[0].content).toBe("new human request awaiting explicit dispatch");
    assertNativeNoContinuationTrace(fixture.tracePath, "read-hold");
    await testPage.goto(`/t/${fixture.taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await expect(session.recoveryResumeButton()).toHaveCount(0);
    await expect(session.recoveryFreshButton()).toHaveCount(0);
    await expect(session.transientRetryCard()).toBeHidden();
    await expect
      .poll(
        async () =>
          (await apiClient.listTaskSessions(fixture.taskId)).sessions.find(
            (candidate) => candidate.id === fixture.sessionId,
          )?.state,
      )
      .toBe("WAITING_FOR_INPUT");
  } finally {
    await fixture.dispose();
  }
});

for (const survives of [false, true]) {
  test(`desktop: backend restart, agent survival=${survives} never redispatches continuation`, async ({
    testPage,
    backend,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(480_000);
    const overrides = {
      KANDEV_FEATURES_AGENT_SURVIVAL: String(survives),
    };
    const fixture = await createContinuationFixture(backend, apiClient, seedData, "read-hold", {
      env: overrides,
      executorProfileId: seedData.worktreeExecutorProfileId,
    });
    try {
      await waitForContinuationMessage(
        apiClient,
        fixture.sessionId,
        (message) => message.metadata?.recovery_phase === "continuing",
      );
      await waitForNativeContinuationPrompt(fixture.tracePath);
      assertNativeContinuationTrace(fixture.tracePath, "read-hold");
      await backend.restart(overrides);
      await testPage.goto(`/t/${fixture.taskId}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      await expect(session.transientRetryCard()).toBeHidden();
      if (survives) {
        await expect(session.cancelAgentButton()).toBeVisible();
        await expect(session.recoveryResumeButton()).toBeHidden();
        const { sessions } = await apiClient.listTaskSessions(fixture.taskId);
        expect(sessions.find((candidate) => candidate.id === fixture.sessionId)?.state).toBe(
          "RUNNING",
        );
      } else {
        const recovery = await waitForContinuationMessage(
          apiClient,
          fixture.sessionId,
          (message) => message.metadata?.recovery_disposition === "restart_interrupted",
        );
        expect(recovery.metadata?.attempts_started).toBe(1);
        await expect
          .poll(
            async () => {
              const restored = (await apiClient.getTaskSession(fixture.sessionId)).session;
              const delivery = restored.metadata?.agent_delivery_recovery as
                | { phase?: string }
                | undefined;
              return { state: restored.state, phase: delivery?.phase };
            },
            { timeout: 90_000 },
          )
          .toEqual({ state: "WAITING_FOR_INPUT", phase: "restored" });
        await session.composerReady();
      }
      assertNativeContinuationTrace(fixture.tracePath, "read-hold", survives ? 0 : 1);
      await expect(session.activeChat()).toContainText("partial history preserved");
    } finally {
      await fixture.dispose();
    }
  });
}
