import { verifyQueuedHandoffRecovery } from "../../helpers/queued-handoff-recovery";
import { revealTurnRow } from "../../helpers/chat-activity";
import { type Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { waitForLatestSessionDone, waitForSessionState } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";
import {
  cleanupDelayedResumeFixture,
  countResumeBootMessages,
  createFailOnResumeProfile,
  readSessionMessageIdsContaining,
  readSessionRuntimeIdentity,
  seedDelayedResumeFixture,
  waitForNewSessionMessage,
  waitForSessionReady,
  waitForQueuedCount,
} from "../../helpers/session-resume-prompt-queue";

type ContextWindowStoreWindow = Window & {
  __KANDEV_E2E_STORE__?: {
    getState: () => {
      tasks: { activeSessionId: string | null };
      setContextWindow: (
        sessionId: string,
        contextWindow: {
          size: number;
          used: number;
          remaining: number;
          efficiency: number;
          compactionCount: number;
          source: "acp" | "api";
        },
      ) => void;
    };
  };
};

/**
 * Seed a task + session via the API and navigate directly to the session page.
 * Waits for the mock agent to complete its turn (idle input visible).
 */
async function seedTaskWithSession(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  opts: { description?: string; agentProfileId?: string } = {},
): Promise<SessionPage> {
  const description = opts.description ?? "/e2e:simple-message";
  const agentProfileId = opts.agentProfileId ?? seedData.agentProfileId;
  const task = await apiClient.createTaskWithAgent(seedData.workspaceId, title, agentProfileId, {
    description,
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    repository_ids: [seedData.repositoryId],
  });

  if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");

  await waitForLatestSessionDone(
    apiClient,
    task.id,
    1,
    `wait for ${title} initial turn to finish`,
    60_000,
  );

  await testPage.goto(`/t/${task.id}`);

  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });

  return session;
}

/** Seed a high-usage reading that represents the stale value from before reset. */
async function seedStaleContextWindow(testPage: Page): Promise<void> {
  await testPage.evaluate(() => {
    const store = (window as ContextWindowStoreWindow).__KANDEV_E2E_STORE__;
    if (!store) throw new Error("E2E store bridge is unavailable");

    const sessionId = store.getState().tasks.activeSessionId;
    if (!sessionId) throw new Error("No active session is available");

    store.getState().setContextWindow(sessionId, {
      size: 200_000,
      used: 190_000,
      remaining: 10_000,
      efficiency: 95,
      compactionCount: 0,
      source: "acp",
    });
  });
}

// Worst-case wait for the manual-recovery banner after `/crash`. The mock
// agent's crash is a real subprocess exit, which surfaces as a local
// peer-disconnect error rather than a remote error response. It therefore
// takes the terminal recovery path immediately instead of the retained-turn
// or transient-retry paths. Keep a generous timeout for slow CI shards.
const CRASH_RECOVERY_TIMEOUT = 170_000;

test.describe("Session recovery", () => {
  test.describe.configure({ retries: 0 });

  test.describe("unaccepted startup cancellation", () => {
    test.describe.configure({ retries: 0 });

    test("cancelling delayed resume fences the old work before a retry", async ({
      testPage,
      apiClient,
      seedData,
      backend,
    }) => {
      test.setTimeout(150_000);

      // The cancelled startup and the retry both load this session. Keep each
      // injected delay short enough for the response assertion after cleanup.
      const fixture = await seedDelayedResumeFixture(testPage, apiClient, seedData, backend, {
        title: "Session cancel and retry recovery",
        resumeDelay: "15s",
      });

      try {
        // Cancel the actual STARTING session while the provider load is held by
        // the delayed mock agent. This is the browser path that used to leave a
        // resume continuation alive after cancellation.
        await expect(fixture.session.cancelAgentButton()).toBeVisible({ timeout: 15_000 });
        await expect(
          fixture.session.activeChat().getByText(/delaying resume for session .* by 15s/),
        ).toBeVisible({ timeout: 15_000 });
        // The running subprocess already captured its delayed-load environment.
        // Remove the delay before cancellation so the retry uses the normal path.
        await apiClient.updateAgentProfile(fixture.delayedProfileId, { env_vars: [] });
        await fixture.session.cancelAgentButton().click();
        await waitForSessionState(apiClient, {
          taskId: fixture.task.id,
          sessionId: fixture.identity.sessionId,
          expectedState: "WAITING_FOR_INPUT",
          message: "Waiting for delayed resume cancellation",
          timeout: 30_000,
        });
        // Retry the same saved conversation through the normal composer. The
        // old delayed callback must not publish a second response or consume
        // this new attempt.
        await waitForSessionReady(
          testPage,
          apiClient,
          fixture.task.id,
          fixture.identity.sessionId,
          90_000,
        );
        await fixture.session.composerReady();
        await fixture.session.sendMessage("/e2e:simple-message");
        await fixture.session.expectChatResponseVisible("simple mock response", 1, {
          timeout: 60_000,
        });
        await expect(fixture.session.activeChat().getByText("simple mock response")).toHaveCount(2);
      } finally {
        await cleanupDelayedResumeFixture(apiClient, fixture);
      }
    });
  });

  test("pausing an accepted lazy resume preserves the runtime for later turns", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(150_000);
    await apiClient.saveUserSettings({ prevent_auto_start_agent_on_open: true });

    try {
      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "Accepted lazy resume pause recovery",
        seedData.agentProfileId,
        {
          description: "/e2e:simple-message",
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          repository_ids: [seedData.repositoryId],
        },
      );
      if (!task.session_id) throw new Error("accepted lazy resume task has no session_id");

      await testPage.goto(`/t/${task.id}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      await expect(session.chat.getByText("simple mock response", { exact: false })).toBeVisible({
        timeout: 30_000,
      });
      await session.waitForChatIdle({ timeout: 30_000 });

      await backend.restart();
      await testPage.reload();
      await session.waitForLoad();
      await expect(testPage.getByTestId("composer-agent-start-hint")).toBeVisible({
        timeout: 60_000,
      });

      const resumeBootsBeforeMessage = await countResumeBootMessages(apiClient, task.session_id);

      // The slow response is the acceptance witness: provider output can only
      // arrive after the resumed prompt crossed the dispatch callback.
      await session.sendMessage(
        'e2e:message("Running slow response (8s total)...")\ne2e:delay(8000)',
      );
      await expect(
        session.chat.getByText("Running slow response (8s total)...", { exact: true }),
      ).toBeVisible({
        timeout: 30_000,
      });
      await expect
        .poll(() => countResumeBootMessages(apiClient, task.session_id!), {
          message: "Waiting for the resumed runtime boot receipt before cancellation",
          timeout: 30_000,
        })
        .toBe(resumeBootsBeforeMessage + 1);
      const initialRuntimeIdentity = await readSessionRuntimeIdentity(
        apiClient,
        task.id,
        task.session_id,
      );
      await session.cancelAgentButton().click();
      await waitForSessionState(apiClient, {
        taskId: task.id,
        sessionId: task.session_id,
        expectedState: "WAITING_FOR_INPUT",
        message: "Waiting for accepted lazy resume cancellation",
        timeout: 30_000,
      });
      await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });

      expect(await readSessionRuntimeIdentity(apiClient, task.id, task.session_id)).toEqual(
        initialRuntimeIdentity,
      );
      const resumeBootsAfterFirstPause = await countResumeBootMessages(apiClient, task.session_id);
      expect(resumeBootsAfterFirstPause).toBe(resumeBootsBeforeMessage + 1);

      // A second accepted pause must use the same process and conversation.
      const slowResponseMessageIdsBeforeSecond = await readSessionMessageIdsContaining(
        apiClient,
        task.session_id,
        "Running slow response",
      );
      expect(slowResponseMessageIdsBeforeSecond.size).toBeGreaterThan(0);
      await session.sendMessage(
        'e2e:message("Running slow response (8s total)...")\ne2e:delay(8000)',
      );
      await waitForNewSessionMessage(
        apiClient,
        task.session_id,
        slowResponseMessageIdsBeforeSecond,
        "Running slow response",
      );
      await session.cancelAgentButton().click();
      await waitForSessionState(apiClient, {
        taskId: task.id,
        sessionId: task.session_id,
        expectedState: "WAITING_FOR_INPUT",
        message: "Waiting for the later accepted pause",
        timeout: 30_000,
      });

      expect(await readSessionRuntimeIdentity(apiClient, task.id, task.session_id)).toEqual(
        initialRuntimeIdentity,
      );
      expect(await countResumeBootMessages(apiClient, task.session_id)).toBe(
        resumeBootsAfterFirstPause,
      );

      await session.sendMessage("/e2e:simple-message");
      await session.expectChatResponseVisible("simple mock response", 1, { timeout: 30_000 });
      expect(await readSessionRuntimeIdentity(apiClient, task.id, task.session_id)).toEqual(
        initialRuntimeIdentity,
      );
      expect(await countResumeBootMessages(apiClient, task.session_id)).toBe(
        resumeBootsAfterFirstPause,
      );
    } finally {
      await apiClient.saveUserSettings({ prevent_auto_start_agent_on_open: false });
    }
  });

  test("session startup keeps the composer editable and queues a submitted prompt", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(120_000);

    const fixture = await seedDelayedResumeFixture(testPage, apiClient, seedData, backend, {
      title: "Session startup composer readiness test",
    });

    try {
      const editor = fixture.session.activeChat().getByTestId("chat-input-editor");
      const submit = fixture.session.submitButton();

      // @covers AC-UI-SESSION-START-COMPOSER-READINESS-001.1
      await expect(editor).toHaveAttribute("contenteditable", "true");
      await editor.fill('e2e:message("startup queue marker")');

      // @covers AC-TASKS-RESUME-PROMPT-QUEUE-001.1
      await expect(submit).toBeEnabled();
      await submit.click();

      // @covers AC-TASKS-RESUME-PROMPT-QUEUE-001.2
      await expect(editor).toHaveText("");
      await waitForQueuedCount(apiClient, fixture.identity, 1);
      await expect(fixture.session.activeChat().getByTestId("queue-chip")).toBeVisible();

      // @covers AC-TASKS-RESUME-PROMPT-QUEUE-001.8
      await testPage.reload();
      await fixture.session.waitForLoad();

      await waitForSessionReady(testPage, apiClient, fixture.task.id, fixture.identity.sessionId);

      // @covers AC-TASKS-RESUME-PROMPT-QUEUE-001.3
      const responses = fixture.session
        .activeChat()
        .locator("[data-agent-message-body][data-message-id]")
        .filter({ hasText: "startup queue marker" });
      await expect(responses).toHaveCount(1, { timeout: 60_000 });
    } finally {
      await cleanupDelayedResumeFixture(apiClient, fixture);
    }
  });

  test("reset context hides stale usage until a fresh report arrives", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const session = await seedTaskWithSession(testPage, apiClient, seedData, "Reset Context Test");

    await seedStaleContextWindow(testPage);
    const contextRing = testPage.getByRole("button", { name: "Context window: 95% used" });
    const contextIndicators = testPage.getByRole("button", { name: /^Context window:/ });
    await expect(contextRing).toBeVisible();

    const resetContext = await session.showResetContextButton();
    await resetContext.click();
    await expect(session.resetContextConfirm()).toBeVisible();

    // Confirm the reset
    await session.resetContextConfirm().click();

    // Divider should appear in chat
    await expect(session.contextResetDivider()).toBeVisible({ timeout: 30_000 });

    // Agent should restart and become idle again
    await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });
    await session.showResetContextButton();
    await expect(contextIndicators).toHaveCount(0, { timeout: 30_000 });

    // The ring should return only after the agent reports fresh usage.
    await session.sendMessage("/background 1ms");
    await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });
    await expect(testPage.getByRole("button", { name: "Context window: 2% used" })).toBeVisible({
      timeout: 30_000,
    });
  });

  test("agent crash — start fresh session recovers", async ({ testPage, apiClient, seedData }) => {
    test.setTimeout(220_000);

    const session = await seedTaskWithSession(
      testPage,
      apiClient,
      seedData,
      "Crash Recovery Fresh Test",
    );

    // Send /crash to make the agent exit with code 1
    await session.sendMessage("/crash");

    // Recovery buttons should appear
    await expect(await session.recoveryAction("recovery-fresh-button")).toBeVisible({
      timeout: CRASH_RECOVERY_TIMEOUT,
    });
    await expect(session.recoveryResumeButton()).toBeVisible();

    // Click "Start fresh session"
    await (await session.recoveryAction("recovery-fresh-button")).click();

    // Native session resume can move directly from recovery into an editable
    // replacement session, so assert stable readiness instead of a transient
    // placeholder that may be skipped.
    await expect(testPage.getByTestId("chat-input-editor")).toHaveAttribute(
      "contenteditable",
      "true",
      {
        timeout: 30_000,
      },
    );

    // Verify agent works after recovery
    await session.sendMessage("/e2e:simple-message");
    await session.expectChatResponseVisible("simple mock response", 1, { timeout: 30_000 });
  });

  test("agent crash — resume session recovers", async ({ testPage, apiClient, seedData }) => {
    test.setTimeout(220_000);

    const session = await seedTaskWithSession(
      testPage,
      apiClient,
      seedData,
      "Crash Recovery Resume Test",
    );

    // Send /crash to make the agent exit with code 1
    await session.sendMessage("/crash");

    // Recovery buttons should appear
    await expect(session.recoveryResumeButton()).toBeVisible({
      timeout: CRASH_RECOVERY_TIMEOUT,
    });

    // Click "Resume session"
    await session.recoveryResumeButton().click();
    const editor = session.activeChat().getByTestId("chat-input-editor");
    // The recovery endpoint waits until the resumed agent is prompt-ready
    // before it resolves. The startup-specific composer gate is exercised by
    // the slow-preparation test above; this flow verifies the recovered
    // composer is usable afterwards.
    await expect(editor).toHaveAttribute("contenteditable", "true", { timeout: 30_000 });
    await expect(session.submitButton()).toBeEnabled({ timeout: 30_000 });

    // The resume settles the session back to WAITING_FOR_INPUT (agent idle).
    // The recovery card must not reappear now that the resume is resolved —
    // before the fix it came back until the next message flipped the session to
    // RUNNING, without the user ever typing anything.
    await expect(session.recoveryResumeButton()).toHaveCount(0);
    await session.expectRecoveryActionAbsent("recovery-fresh-button");

    // Reload: the card is persisted, so a fix that only remembered the click in
    // component state would resurrect it here (this is also what the user hits
    // when a task is reopened and the session auto-resumes on open). The
    // transcript's own agent-boot record is what keeps it hidden.
    await testPage.reload();
    await session.waitForLoad();
    // Gate on the transcript's own boot record rather than the composer becoming
    // editable: the boot row is the signal the card is derived from, so waiting
    // for it removes the race where a fast hydration outruns the WS history.
    // (session.waitForChatIdle is unusable here — it clicks a visible Resume
    // button, which would hide the very regression this asserts.)
    const chat = session.activeChat();
    await revealTurnRow(chat, chat.getByText(/Resumed agent|Started agent/i).first(), false);
    await expect(session.recoveryResumeButton()).toHaveCount(0);
    await session.expectRecoveryActionAbsent("recovery-fresh-button");

    // Verify the resumed agent works after recovery.
    await session.sendMessage("/e2e:simple-message");
    await session.expectChatResponseVisible("simple mock response", 1, { timeout: 30_000 });
  });

  test("agent crash — resume fails again, no stuck button remains", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(220_000);

    // Unique suffix so a swallowed cleanup from a prior run doesn't collide on name.
    const profile = await createFailOnResumeProfile(apiClient, `ACP Fail On Resume ${Date.now()}`);

    try {
      const session = await seedTaskWithSession(
        testPage,
        apiClient,
        seedData,
        "Crash Recovery Resume Fails Test",
        { agentProfileId: profile.id },
      );

      // Crash the agent so the recovery message renders with action buttons.
      await session.sendMessage("/crash");
      await expect(session.recoveryResumeButton()).toBeVisible({
        timeout: CRASH_RECOVERY_TIMEOUT,
      });

      // Click "Resume session". The backend may resolve this through several
      // paths depending on a race (handleAgentStartFailed vs the AgentFailed
      // event from MarkCompleted) — either FAILED session state, a new
      // recovery ActionMessage, or a warning status. We don't pin the
      // downstream behaviour; the fix is purely frontend, so the assertion
      // below focuses on what the fix actually guarantees.
      await session.recoveryResumeButton().click();

      // The user-visible bug was the original button getting permanently
      // re-labelled to "Resume session requested" (disabled forever, only a
      // refresh got out of it). With the fix, the button unmounts as soon as
      // the ws_request completes — so the relabel never renders. Before the
      // fix this assertion fails as soon as the click's WS round-trip
      // resolves; with the fix the text never appears in the DOM.
      await expect(testPage.getByText(/Resume session requested/i)).toHaveCount(0, {
        timeout: 15_000,
      });
    } finally {
      await apiClient.deleteAgentProfile(profile.id, true).catch(() => undefined);
    }
  });
});

test("uncertain queued delivery requires explicit resume", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(150000);
  await verifyQueuedHandoffRecovery(testPage, apiClient, seedData, backend, false);
});
