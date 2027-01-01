import { randomUUID } from "node:crypto";
import { writeFile } from "node:fs/promises";
import path from "node:path";
import { type Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { checkPanelReturn } from "./panel-return";
import { waitForSessionDone } from "../../helpers/session";
import { KanbanPage } from "../../pages/kanban-page";
import { SessionPage } from "../../pages/session-page";
import { dwell, watchWs } from "../../helpers/causal-waits";
import { waitForStableActiveSession } from "../../helpers/session-store";
import { routeMainWebSocketWithMessageListResponseHold } from "../../helpers/ws-response-hold";
import {
  HOLD_ROW_STEP_MARKER,
  checkThinkingPosition,
  buildHeldTurnScript,
  expandPreparationStatus,
  multilineHeldPrompt,
  promptRowGeometry,
  seedNestedToolOutputTask,
  seedPreparedHistoryTask,
  stabilizeTranscriptLayout,
  startRowFrameProbe,
  stopRowFrameProbe,
  waitForAgentReply,
  waitForChatMessageAdded,
  waitForTranscriptEnd,
} from "./reading-stability-helpers";

async function holdTranscriptAfterMarker(page: Page, marker: string) {
  let tailHeld = false;
  const releases = new Set<() => void>();
  let released = false;
  await page.routeWebSocket(/\/ws$/, (client) => {
    const server = client.connectToServer();
    let holding = false;
    const frames: Array<string | Buffer> = [];
    releases.add(() => {
      holding = false;
      for (const frame of frames.splice(0)) client.send(frame);
    });
    server.onMessage((message) => {
      for (const part of message.toString().split("\n")) {
        if (!part.trim()) continue;
        const frame = JSON.parse(part) as { type?: string };
        const response = frame.type === "response";
        if (holding && !response) {
          if (part.includes("LIVE-FOLLOW-TAIL")) tailHeld = true;
          frames.push(part);
          continue;
        }
        client.send(part);
        if (
          !released &&
          !response &&
          part.includes(marker) &&
          /"author_type"\s*:\s*"agent"/.test(part)
        ) {
          holding = true;
        }
      }
    });
  });
  return {
    tailIsHeld: () => tailHeld,
    release: () => {
      released = true;
      for (const release of releases) release();
    },
  };
}

type E2EMessageStoreWindow = Window & {
  __KANDEV_E2E_STORE__?: {
    getState: () => {
      messages: { bySession: Record<string, Array<{ content: string }>> };
      transcriptAutoScroll?: { scrollTopBySessionId: Record<string, number> };
    };
  };
};

const INACTIVE_SESSION_MARKER = "INACTIVE-AUTO-SCROLL-CATCH-UP-7M2P";

function overflowScript(prefix: string, messageCount = 30): string {
  return Array.from(
    { length: messageCount },
    (_, i) =>
      `e2e:message("${prefix} ${i + 1} - lorem ipsum dolor sit amet consectetur adipiscing elit sed do eiusmod tempor incididunt ut labore et dolore magna aliqua")`,
  ).join("\n");
}

/**
 * Seed a task whose mock-agent script emits enough distinct messages to
 * overflow the chat list, then open it and wait for the turn to finish.
 */
async function seedOverflowingTask(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  messageCount = 30,
): Promise<SessionPage> {
  const script = overflowScript("Filler message", messageCount);

  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: script,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");

  // This fixture needs persisted history, not a live initial stream. Under CI
  // load, rendering every seed frame can make the turn outlive the UI's idle
  // wait and fail setup while the agent is still legitimately running.
  await waitForSessionDone(
    apiClient,
    task.id,
    task.session_id,
    "overflow seed session should finish before opening the transcript",
  );
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  return session;
}

/** Seeds two real sessions with overflowing persisted histories. */
async function seedTwoSessionOverflowingTask(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
): Promise<{
  session: SessionPage;
  taskId: string;
  firstSessionId: string;
  secondSessionId: string;
}> {
  const firstScript = overflowScript("First session history");
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Inactive session transcript auto-scroll",
    seedData.agentProfileId,
    {
      description: firstScript,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");

  await waitForSessionDone(
    apiClient,
    task.id,
    task.session_id,
    "first overflowing session should finish before opening the task",
  );
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await session.openNewSessionDialog();
  await session.newSessionPromptInput().fill(overflowScript("Second session history"));
  await session.newSessionStartButton().click();
  await expect(session.newSessionDialog()).not.toBeVisible({ timeout: 10_000 });

  let secondSessionId: string | null = null;
  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(task.id);
        const second = sessions.find((candidate) => candidate.id !== task.session_id);
        if (!second) return false;
        secondSessionId = second.id;
        return ["COMPLETED", "WAITING_FOR_INPUT"].includes(second.state);
      },
      { timeout: 120_000, message: "second overflowing session should finish" },
    )
    .toBe(true);
  if (!secondSessionId) throw new Error("second session was not created");

  return {
    session,
    taskId: task.id,
    firstSessionId: task.session_id,
    secondSessionId,
  };
}

async function moveReaderIntoHistory(page: Page): Promise<number> {
  const list = chatList(page);
  await list.hover();
  const initial = await list.evaluate((el) => el.scrollTop);
  await page.mouse.wheel(0, -Math.floor(initial / 2));
  let previous = initial;
  await expect
    .poll(
      async () => {
        const current = await list.evaluate((el) => el.scrollTop);
        const settled = current < initial - 100 && current === previous;
        previous = current;
        return settled;
      },
      { message: "reader wheel should interrupt catch-up and settle in history" },
    )
    .toBe(true);
  return previous;
}

function chatList(testPage: Page) {
  return testPage.locator(".chat-message-list:visible").first();
}

const AUTO_SCROLL_END_TOLERANCE_PX = 50;

async function waitForOverflow(testPage: Page) {
  await expect
    .poll(async () => chatList(testPage).evaluate((el) => el.scrollHeight - el.clientHeight), {
      timeout: 15_000,
      message: "Waiting for chat to overflow",
    })
    .toBeGreaterThan(200);
}

test.describe("Transcript auto-scroll toggle", () => {
  test("environment-changing task switch restores the incoming transcript", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(240_000);

    const taskA = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Env switch transcript A",
      seedData.agentProfileId,
      {
        description: overflowScript("Environment A history"),
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    const taskB = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Env switch transcript B",
      seedData.agentProfileId,
      {
        description: overflowScript("Environment B history"),
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!taskA.session_id || !taskB.session_id) {
      throw new Error("createTaskWithAgent did not return both session ids");
    }
    await waitForSessionDone(apiClient, taskA.id, taskA.session_id, "task A should finish");
    await waitForSessionDone(apiClient, taskB.id, taskB.session_id, "task B should finish");
    const [sessionsA, sessionsB] = await Promise.all([
      apiClient.listTaskSessions(taskA.id),
      apiClient.listTaskSessions(taskB.id),
    ]);
    const envA = sessionsA.sessions.find(
      (session) => session.id === taskA.session_id,
    )?.task_environment_id;
    const envB = sessionsB.sessions.find(
      (session) => session.id === taskB.session_id,
    )?.task_environment_id;
    expect(envA).toBeTruthy();
    expect(envB).toBeTruthy();
    expect(envA).not.toBe(envB);

    const refreshHold = await routeMainWebSocketWithMessageListResponseHold(testPage);
    const olderPageRequests: string[] = [];
    testPage.on("request", (request) => {
      const url = new URL(request.url());
      if (
        url.pathname === `/api/v1/task-sessions/${taskA.session_id}/messages` &&
        url.searchParams.has("before")
      ) {
        olderPageRequests.push(url.toString());
      }
    });

    await testPage.goto(`/t/${taskA.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await waitForStableActiveSession(testPage, taskA.session_id);
    await waitForOverflow(testPage);

    await session.sidebarTaskItem("Env switch transcript B").click();
    await waitForStableActiveSession(testPage, taskB.session_id);
    await session.showSessionContext();
    await waitForOverflow(testPage);
    refreshHold.holdNextLatestWindow(taskA.session_id);
    olderPageRequests.length = 0;
    await session.sidebarTaskItem("Env switch transcript A").click();
    await waitForStableActiveSession(testPage, taskA.session_id);
    await session.showSessionContext();
    const list = chatList(testPage);
    await waitForOverflow(testPage);
    await expect
      .poll(refreshHold.heldCount, {
        timeout: 5_000,
        message: "returning task should issue a latest-window refresh",
      })
      .toBe(1);
    await expect
      .poll(async () => list.evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight), {
        timeout: 2_000,
        message: "cached enabled transcript should be at the bottom before refresh release",
      })
      .toBeLessThan(10);
    expect(olderPageRequests).toHaveLength(0);

    refreshHold.releaseHeldResponse();
    await expect
      .poll(async () => list.evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight), {
        timeout: 15_000,
        message: "enabled transcript should settle at the bottom after an environment switch",
      })
      .toBeLessThan(10);
    await dwell(
      testPage,
      500,
      "negative-assertion",
      "negative assertion window for an unwanted older-page request after placement unlock",
    );
    expect(olderPageRequests).toHaveLength(0);

    const targetScrollTop = await list.evaluate((el) => {
      el.scrollTop = Math.floor((el.scrollHeight - el.clientHeight) / 2);
      el.dispatchEvent(new Event("scroll"));
      return el.scrollTop;
    });
    expect(targetScrollTop).toBeGreaterThan(100);
    const toggle = session.chatStatusBar().getByTestId("auto-scroll-toggle-button");
    await toggle.click();
    await expect(toggle).toHaveAttribute("aria-pressed", "false");

    await session.sidebarTaskItem("Env switch transcript B").click();
    await waitForStableActiveSession(testPage, taskB.session_id);
    refreshHold.holdNextLatestWindow(taskA.session_id);
    olderPageRequests.length = 0;
    await session.sidebarTaskItem("Env switch transcript A").click();
    await waitForStableActiveSession(testPage, taskA.session_id);
    await session.showSessionContext();
    await expect
      .poll(refreshHold.heldCount, {
        timeout: 5_000,
        message: "disabled return should issue a latest-window refresh",
      })
      .toBe(1);
    await expect
      .poll(async () => Math.abs((await list.evaluate((el) => el.scrollTop)) - targetScrollTop), {
        timeout: 2_000,
        message: "cached disabled transcript should restore its position before refresh release",
      })
      .toBeLessThanOrEqual(20);
    expect(olderPageRequests).toHaveLength(0);

    refreshHold.releaseHeldResponse();
    await expect
      .poll(async () => Math.abs((await list.evaluate((el) => el.scrollTop)) - targetScrollTop), {
        timeout: 15_000,
        message: "disabled transcript should restore its own offset after an environment switch",
      })
      .toBeLessThanOrEqual(20);
    await dwell(
      testPage,
      500,
      "negative-assertion",
      "negative assertion window for pagination after disabled position restoration",
    );
    expect(olderPageRequests).toHaveLength(0);
    await expect(toggle).toHaveAttribute("aria-pressed", "false");
  });

  test("inactive session transcript reopens at the bottom after refresh and hidden updates", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(240_000);

    const { session, firstSessionId, secondSessionId } = await seedTwoSessionOverflowingTask(
      testPage,
      apiClient,
      seedData,
    );
    await expect(session.sessionTabBySessionId(firstSessionId)).toBeVisible({ timeout: 15_000 });
    await expect(session.sessionTabBySessionId(secondSessionId)).toBeVisible({ timeout: 15_000 });

    // Leave the first transcript inactive before a refresh. This reproduces
    // Dockview's persistent portal with populated content and zero geometry.
    await session.sessionTabBySessionId(secondSessionId).click();
    await waitForStableActiveSession(testPage, secondSessionId);
    await testPage.reload({ waitUntil: "domcontentloaded" });

    const refreshedSession = new SessionPage(testPage);
    await refreshedSession.waitForLoad();
    await expect(refreshedSession.sessionTabBySessionId(firstSessionId)).toBeVisible({
      timeout: 15_000,
    });
    await expect(refreshedSession.sessionTabBySessionId(secondSessionId)).toBeVisible({
      timeout: 15_000,
    });
    await refreshedSession.sessionTabBySessionId(secondSessionId).click();
    await waitForStableActiveSession(testPage, secondSessionId);

    // Activating the previously inactive, enabled transcript must place it at
    // the newest message after SessionPanelContent restores its old offset.
    await refreshedSession.sessionTabBySessionId(firstSessionId).click();
    await waitForStableActiveSession(testPage, firstSessionId);
    const firstChat = testPage.locator(
      `[data-testid='session-chat'][data-session-id=${JSON.stringify(firstSessionId)}]`,
    );
    const firstList = firstChat.locator(".chat-message-list");
    await expect
      .poll(async () => firstList.evaluate((el) => el.scrollHeight - el.clientHeight), {
        timeout: 15_000,
        message: "first inactive transcript should overflow after activation",
      })
      .toBeGreaterThan(200);
    await expect
      .poll(
        async () => firstList.evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight),
        {
          timeout: 15_000,
          message: "activating an inactive enabled transcript should restore the bottom",
        },
      )
      .toBeLessThan(10);

    // Deliver new content while that bottom-following transcript is hidden.
    // Hidden transcripts release rich demand. Activation must hydrate the
    // persisted message and reconcile auto-follow without a hidden stream.
    await refreshedSession.sessionTabBySessionId(secondSessionId).click();
    await waitForStableActiveSession(testPage, secondSessionId);
    await apiClient.seedSessionMessage(firstSessionId, {
      type: "message",
      content: INACTIVE_SESSION_MARKER,
      authorType: "agent",
    });
    expect(
      (await apiClient.listSessionMessages(firstSessionId)).messages.some(
        (message) => message.content === INACTIVE_SESSION_MARKER,
      ),
    ).toBe(true);
    expect(
      await testPage.evaluate(
        ({ sid, marker }) => {
          const store = (window as E2EMessageStoreWindow).__KANDEV_E2E_STORE__;
          return (
            store
              ?.getState()
              .messages.bySession[sid]?.some((message) => message.content === marker) ?? false
          );
        },
        { sid: firstSessionId, marker: INACTIVE_SESSION_MARKER },
      ),
    ).toBe(false);

    await refreshedSession.sessionTabBySessionId(firstSessionId).click();
    await waitForStableActiveSession(testPage, firstSessionId);
    await expect(
      refreshedSession.activeChat().getByText(INACTIVE_SESSION_MARKER, { exact: true }),
    ).toBeVisible({ timeout: 15_000 });
    await expect
      .poll(
        async () => firstList.evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight),
        {
          timeout: 15_000,
          message: "hidden content should catch up an enabled transcript on activation",
        },
      )
      .toBeLessThan(10);

    // A reader-owned position must survive the same tab round trip. Use a real
    // wheel event so the active auto-follow motion yields to reader intent.
    const initialScrollTop = await firstList.evaluate((el) => el.scrollTop);
    await firstList.hover();
    await testPage.mouse.wheel(0, -1000);
    await expect
      .poll(() => firstList.evaluate((el) => el.scrollTop))
      .toBeLessThan(initialScrollTop - 100);
    const targetScrollTop = await firstList.evaluate((el) => el.scrollTop);
    expect(targetScrollTop).toBeGreaterThan(100);
    await expect
      .poll(
        () =>
          testPage.evaluate(
            (sessionId) =>
              (window as E2EMessageStoreWindow).__KANDEV_E2E_STORE__?.getState()
                .transcriptAutoScroll?.scrollTopBySessionId[sessionId],
            firstSessionId,
          ),
        { message: "reader-owned scroll position should persist before disabling follow mode" },
      )
      .toBe(targetScrollTop);
    const toggle = firstChat.getByTestId("auto-scroll-toggle-button");
    await toggle.click();
    await expect(toggle).toHaveAttribute("aria-pressed", "false");
    await expect
      .poll(
        async () =>
          testPage.evaluate(
            ({ sessionId, expectedScrollTop }) => {
              const saved = (window as E2EMessageStoreWindow).__KANDEV_E2E_STORE__?.getState()
                .transcriptAutoScroll.scrollTopBySessionId[sessionId];
              return saved !== undefined && Math.abs(saved - expectedScrollTop) <= 20;
            },
            { sessionId: firstSessionId, expectedScrollTop: targetScrollTop },
          ),
        {
          timeout: 15_000,
          message: "disabled transcript position should be persisted before switching sessions",
        },
      )
      .toBe(true);

    await refreshedSession.sessionTabBySessionId(secondSessionId).click();
    await waitForStableActiveSession(testPage, secondSessionId);
    await refreshedSession.sessionTabBySessionId(firstSessionId).click();
    await waitForStableActiveSession(testPage, firstSessionId);
    await expect(firstChat).toBeVisible({ timeout: 15_000 });
    await expect(firstList).toBeVisible({ timeout: 15_000 });
    await expect(toggle).toHaveAttribute("aria-pressed", "false");
    await expect
      .poll(
        async () =>
          firstList.evaluate((el, expected) => Math.abs(el.scrollTop - expected), targetScrollTop),
        {
          timeout: 15_000,
          message: "disabled reader position should survive session activation",
        },
      )
      .toBeLessThanOrEqual(20);
    await expect(toggle).toHaveAttribute("aria-pressed", "false");
  });

  test("can be hidden without changing the default auto-scroll state", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await apiClient.saveUserSettings({ show_transcript_auto_scroll_control: false });
    const session = await seedOverflowingTask(
      testPage,
      apiClient,
      seedData,
      "Auto-scroll Toggle Hidden",
    );
    await waitForOverflow(testPage);

    await expect(session.chatStatusBar().getByTestId("auto-scroll-toggle-button")).toHaveCount(0);
    const list = session.activeChat().locator(".chat-message-list");
    await expect
      .poll(async () => {
        return list.evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight);
      })
      .toBeLessThan(AUTO_SCROLL_END_TOLERANCE_PX);
  });

  test("is visible next to Share, enabled by default, and toggles on click", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const session = await seedOverflowingTask(
      testPage,
      apiClient,
      seedData,
      "Auto-scroll Toggle Basic",
      2,
    );

    const statusBar = session.chatStatusBar();
    const toggle = statusBar.getByTestId("auto-scroll-toggle-button");
    await expect(toggle).toBeVisible({ timeout: 10_000 });
    await expect(toggle).toHaveAttribute("aria-pressed", "true");

    const icon = toggle.getByTestId("auto-scroll-toggle-icon");
    await expect(icon).toHaveClass(/text-green-600/);

    // Sits immediately to the left of Share within the same right-aligned cluster.
    const shareButton = statusBar.getByTestId("share-task-button");
    if (await shareButton.isVisible()) {
      const toggleBox = await toggle.boundingBox();
      const shareBox = await shareButton.boundingBox();
      expect(toggleBox).not.toBeNull();
      expect(shareBox).not.toBeNull();
      if (toggleBox && shareBox) {
        expect(toggleBox.x).toBeLessThan(shareBox.x);
      }
    }

    await toggle.click();
    await expect(toggle).toHaveAttribute("aria-pressed", "false");
    await expect(icon).not.toHaveClass(/text-green-600/);

    await toggle.click();
    await expect(toggle).toHaveAttribute("aria-pressed", "true");
    await expect(icon).toHaveClass(/text-green-600/);
  });

  test("re-enabling does not jump to the bottom when nothing progressed while disabled", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const session = await seedOverflowingTask(
      testPage,
      apiClient,
      seedData,
      "Auto-scroll Toggle No Progress",
    );
    await waitForOverflow(testPage);

    const list = chatList(testPage);
    const targetScrollTop = await list.evaluate((el) => {
      el.scrollTop = Math.floor((el.scrollHeight - el.clientHeight) / 2);
      return el.scrollTop;
    });
    expect(targetScrollTop).toBeGreaterThan(100);

    const toggle = session.chatStatusBar().getByTestId("auto-scroll-toggle-button");
    await toggle.click();
    await expect(toggle).toHaveAttribute("aria-pressed", "false");

    // No new message arrives — the user is just reading older history that
    // already existed below their view before they disabled.
    await toggle.click();
    await expect(toggle).toHaveAttribute("aria-pressed", "true");
    await dwell(
      testPage,
      300,
      "negative-assertion",
      'asserts a negative (no jump to bottom); there is no event for "the scroll that must not happen", so a regression needs the smooth-scroll window to elapse before the position is sampled',
    );
    expect(await list.evaluate((el) => el.scrollTop)).toBeGreaterThan(targetScrollTop - 20);
    expect(await list.evaluate((el) => el.scrollTop)).toBeLessThan(targetScrollTop + 20);
    await test.step("re-enabling does not jump when the user scrolls further away themselves while disabled", async () => {
      const list = chatList(testPage);
      await list.evaluate((el) => {
        el.scrollTop = Math.floor((el.scrollHeight - el.clientHeight) / 2);
      });

      const toggle = session.chatStatusBar().getByTestId("auto-scroll-toggle-button");
      await toggle.click();
      await expect(toggle).toHaveAttribute("aria-pressed", "false");

      // The user scrolls further up on their own — no new content arrives.
      const scrolledUpTarget = await list.evaluate((el) => {
        el.scrollTop = 0;
        return el.scrollTop;
      });
      expect(scrolledUpTarget).toBe(0);

      await toggle.click();
      await expect(toggle).toHaveAttribute("aria-pressed", "true");
      await dwell(
        testPage,
        300,
        "negative-assertion",
        'asserts a negative (no jump to bottom); there is no event for "the scroll that must not happen", so a regression needs the smooth-scroll window to elapse before the position is sampled',
      );
      expect(await list.evaluate((el) => el.scrollTop)).toBe(0);
    });
  });

  test("auto-scroll state transitions preserve reader position and live catch-up", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    const session = await seedOverflowingTask(
      testPage,
      apiClient,
      seedData,
      "Auto-scroll Toggle State Transitions",
    );
    await waitForOverflow(testPage);
    await test.step("enabled auto-scroll stays at the bottom for live messages", async () => {
      const list = chatList(testPage);
      const toggle = session.chatStatusBar().getByTestId("auto-scroll-toggle-button");
      await expect(toggle).toHaveAttribute("aria-pressed", "true");

      await session.sendMessage('e2e:message("New content while enabled")');
      await expect(
        session.chat.getByText("New content while enabled", { exact: true }),
      ).toBeVisible({
        timeout: 15_000,
      });
      await expect
        .poll(async () => list.evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight), {
          timeout: 5_000,
          message: "enabled auto-scroll should stay at the bottom after live content",
        })
        .toBeLessThan(10);
      await session.waitForChatIdle({ timeout: 30_000 });
    });
    await test.step("disabling while genuinely at the bottom still freezes the view when new content arrives", async () => {
      const list = chatList(testPage);
      // Establish the scenario's true-bottom precondition explicitly. The
      // sticky prompt bar can settle after the renderer's initial auto-scroll,
      // which is unrelated to the disabled-state behavior under test.
      await expect
        .poll(
          async () =>
            list.evaluate((el) => {
              el.scrollTop = el.scrollHeight;
              return el.scrollHeight - el.scrollTop - el.clientHeight;
            }),
          {
            timeout: 5_000,
            message: "expected to be at the bottom before disabling",
          },
        )
        .toBeLessThan(5);
      const bottomScrollTop = await list.evaluate((el) => el.scrollTop);

      const toggle = session.chatStatusBar().getByTestId("auto-scroll-toggle-button");
      await toggle.click();
      await expect(toggle).toHaveAttribute("aria-pressed", "false");
      await expect(list).toHaveCSS("overflow-anchor", "none");

      // A new message arrives while disabled from the true bottom. The
      // browser's native bottom overflow-anchor must not override the
      // toggle: without disabling it too, the anchor keeps itself pinned to
      // the viewport, dragging scrollTop down to chase the new content.
      await session.sendMessage('e2e:message("New content while disabled at bottom")');
      await expect(
        session.chat.getByText("New content while disabled at bottom", { exact: true }),
      ).toBeVisible({ timeout: 15_000 });

      await expect
        .poll(
          async () =>
            list.evaluate(
              (el, expectedScrollTop) => Math.abs(el.scrollTop - expectedScrollTop),
              bottomScrollTop,
            ),
          { timeout: 2_000 },
        )
        .toBeLessThanOrEqual(2);
      await session.waitForChatIdle({ timeout: 30_000 });
    });
    await session.waitForChatIdle({ timeout: 30_000 });
    await session.chatStatusBar().getByTestId("auto-scroll-toggle-button").click();
    await expect(session.chatStatusBar().getByTestId("auto-scroll-toggle-button")).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    await expect
      .poll(async () =>
        chatList(testPage).evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight),
      )
      .toBeLessThan(10);
    await test.step("disabling freezes the position and suppresses auto-scroll for new messages", async () => {
      const list = chatList(testPage);
      const targetScrollTop = await moveReaderIntoHistory(testPage);
      expect(targetScrollTop).toBeGreaterThan(100);

      const toggle = session.chatStatusBar().getByTestId("auto-scroll-toggle-button");
      await toggle.click();
      await expect(toggle).toHaveAttribute("aria-pressed", "false");
      await stabilizeTranscriptLayout(testPage, list);
      expect(
        await list.evaluate((el, top) => Math.abs(el.scrollTop - top), targetScrollTop),
      ).toBeLessThan(10);

      // A brand-new message arrives (a real follow-up turn over the live WS
      // pipeline) while scrolled away from the bottom and disabled.
      const editor = await session.fillMessage('e2e:message("New content while disabled")');
      await stabilizeTranscriptLayout(testPage, list);
      const beforeSend = await list.evaluate((el) => ({
        top: el.scrollTop,
        distanceFromBottom: el.scrollHeight - el.scrollTop - el.clientHeight,
      }));
      expect(beforeSend.distanceFromBottom).toBeGreaterThan(100);
      await session.submitMessageWithKeyboard(editor);
      await expect(
        session.chat.getByText("New content while disabled", { exact: true }),
      ).toBeVisible({
        timeout: 15_000,
      });

      // The view must not have jumped — scrollTop stays put even though the
      // transcript grew taller.
      await expect
        .poll(() => list.evaluate((el, top) => Math.abs(el.scrollTop - top), beforeSend.top))
        .toBeLessThan(10);
      await session.waitForChatIdle({ timeout: 30_000 });
    });
    await session.waitForChatIdle({ timeout: 30_000 });
    await session.chatStatusBar().getByTestId("auto-scroll-toggle-button").click();
    await expect(session.chatStatusBar().getByTestId("auto-scroll-toggle-button")).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    await expect
      .poll(async () =>
        chatList(testPage).evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight),
      )
      .toBeLessThan(10);
    await test.step("preserves the frozen scroll position across navigating away and back", async () => {
      const targetScrollTop = await moveReaderIntoHistory(testPage);
      expect(targetScrollTop).toBeGreaterThan(100);

      const toggle = session.chatStatusBar().getByTestId("auto-scroll-toggle-button");
      await toggle.click();
      await expect(toggle).toHaveAttribute("aria-pressed", "false");

      // Navigate away to the kanban board, then back into the same task —
      // this remounts the chat panel via dockview's layout rebuild.
      const kanban = new KanbanPage(testPage);
      await kanban.goto();
      const card = kanban.taskCardByTitle("Auto-scroll Toggle State Transitions");
      await expect(card).toBeVisible({ timeout: 15_000 });
      await card.click();
      await expect(testPage).toHaveURL(/\/t\//, { timeout: 15_000 });

      const sessionAfter = new SessionPage(testPage);
      await sessionAfter.waitForLoad();

      const listAfter = chatList(testPage);
      await listAfter.waitFor({ state: "visible", timeout: 10_000 });

      // Position is restored, not reset to the bottom — and the toggle itself
      // still reflects the disabled preference.
      await expect
        .poll(async () => listAfter.evaluate((el) => el.scrollTop), {
          timeout: 5_000,
          message: "scroll position should be restored after navigating back",
        })
        .toBeGreaterThan(targetScrollTop - 20);
      const toggleAfter = sessionAfter.chatStatusBar().getByTestId("auto-scroll-toggle-button");
      await expect(toggleAfter).toHaveAttribute("aria-pressed", "false");

      // Re-enabling must NOT jump to the bottom: nothing new arrived while
      // disabled — the unseen content below is pre-existing history the user
      // was already scrolled away from before disabling, not progression.
      await toggleAfter.click();
      await expect(toggleAfter).toHaveAttribute("aria-pressed", "true");
      await dwell(
        testPage,
        300,
        "negative-assertion",
        'asserts a negative (no jump to bottom); there is no event for "the scroll that must not happen", so a regression needs the smooth-scroll window to elapse before the position is sampled',
      );
      expect(await listAfter.evaluate((el) => el.scrollTop)).toBeGreaterThan(targetScrollTop - 20);
    });
    await test.step("catches up on re-enable when content arrives after remounting while already disabled", async () => {
      const targetScrollTop = await moveReaderIntoHistory(testPage);
      expect(targetScrollTop).toBeGreaterThan(100);

      const toggle = session.chatStatusBar().getByTestId("auto-scroll-toggle-button");
      await toggle.click();
      await expect(toggle).toHaveAttribute("aria-pressed", "false");

      // Navigate away and back — the panel remounts while the persisted
      // preference is still disabled, exercising the mount-time baseline
      // initialization (not a live enabled->disabled transition).
      const kanban = new KanbanPage(testPage);
      await kanban.goto();
      const card = kanban.taskCardByTitle("Auto-scroll Toggle State Transitions");
      await expect(card).toBeVisible({ timeout: 15_000 });
      await card.click();
      await expect(testPage).toHaveURL(/\/t\//, { timeout: 15_000 });

      const sessionAfter = new SessionPage(testPage);
      await sessionAfter.waitForLoad();
      const toggleAfter = sessionAfter.chatStatusBar().getByTestId("auto-scroll-toggle-button");
      await expect(toggleAfter).toHaveAttribute("aria-pressed", "false");

      const listAfterRemount = chatList(testPage);
      await listAfterRemount.waitFor({ state: "visible", timeout: 10_000 });
      await expect
        .poll(async () => listAfterRemount.evaluate((el) => el.scrollTop), {
          timeout: 5_000,
          message: "scroll position should be restored after remounting while disabled",
        })
        .toBeGreaterThan(targetScrollTop - 20);

      // Genuinely new content arrives now, after the remount, while still disabled.
      await sessionAfter.sendMessage('e2e:message("New content after remount while disabled")');
      await expect(
        sessionAfter.chat.getByText("New content after remount while disabled", { exact: true }),
      ).toBeVisible({ timeout: 15_000 });

      await sessionAfter.waitForChatIdle({ timeout: 30_000 });
      const listAfter = chatList(testPage);
      await toggleAfter.click();
      await expect(toggleAfter).toHaveAttribute("aria-pressed", "true");
      await expect
        .poll(
          async () => listAfter.evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight),
          { timeout: 5_000, message: "re-enabling should catch up to the genuinely new content" },
        )
        .toBeLessThan(10);
    });
  });

  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.21
  test("inner-input: nested tool output consumes wheel without pausing follow until its chaining edge", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const { chat, list, sessionId } = await seedNestedToolOutputTask(
      testPage,
      apiClient,
      seedData,
      "Nested tool output follow",
    );
    await chat.getByTestId("activity-toggle").click();
    await chat.getByRole("button", { name: "Show command output" }).click();
    const output = chat.getByTestId("tool-execute-output").locator("pre");
    await expect(output).toHaveCount(1);
    await expect(output).toBeVisible();
    await chat.getByTestId("jump-to-latest-button").click();
    await expect
      .poll(() => output.evaluate((element) => element.scrollHeight - element.clientHeight))
      .toBeGreaterThan(40);
    await output.hover();
    await waitForTranscriptEnd(list);
    await stabilizeTranscriptLayout(testPage, list);
    const baselineTop = await list.evaluate((element) => element.scrollTop);
    await testPage.mouse.wheel(0, 140);
    await expect.poll(() => output.evaluate((element) => element.scrollTop)).toBeGreaterThan(10);
    await testPage.mouse.wheel(0, -60);
    expect(await list.evaluate((element) => element.scrollTop)).toBe(baselineTop);

    await apiClient.seedSessionMessage(sessionId, {
      type: "message",
      content: "NESTED-TOOL-TAIL",
    });
    await expect(chat.getByText("NESTED-TOOL-TAIL", { exact: true })).toBeVisible({
      timeout: 15_000,
    });
    await waitForTranscriptEnd(list);

    await output.evaluate((element) => {
      element.scrollTop = 60;
    });
    await output.hover();
    await stabilizeTranscriptLayout(testPage, list);
    const beforeFinalStep = await list.evaluate((element) => element.scrollTop);
    await testPage.mouse.wheel(0, -60);
    await expect.poll(() => output.evaluate((element) => element.scrollTop)).toBe(0);
    await stabilizeTranscriptLayout(testPage, list);
    expect(await list.evaluate((element) => element.scrollTop)).toBe(beforeFinalStep);
    await apiClient.seedSessionMessage(sessionId, {
      type: "message",
      content: "NESTED-TOOL-FINAL-STEP-TAIL",
    });
    await expect(chat.getByText("NESTED-TOOL-FINAL-STEP-TAIL", { exact: true })).toBeVisible({
      timeout: 15_000,
    });
    await waitForTranscriptEnd(list);
    await stabilizeTranscriptLayout(testPage, list);
    const settledGap = await list.evaluate(
      (element) => element.scrollHeight - element.scrollTop - element.clientHeight,
    );
    expect(settledGap).toBeLessThan(3);

    await output.evaluate((element) => {
      element.scrollTop = 0;
    });
    await output.hover();
    const beforeEdge = await list.evaluate((element) => element.scrollTop);
    await testPage.mouse.wheel(0, -120);
    await expect
      .poll(() => list.evaluate((element) => element.scrollTop))
      .toBeLessThan(beforeEdge - 5);
    await expect(chat.getByTestId("jump-to-latest-button")).toBeVisible();
  });

  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.19, AC-UI-TRANSCRIPT-AUTO-SCROLL-001.22
  test("send-lines: multiline prompts stay visible and followed until a delayed reply; disabled retains position", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(180_000);
    const ws = watchWs(testPage);
    const session = await seedOverflowingTask(
      testPage,
      apiClient,
      seedData,
      "Send lines multiline prompt",
    );
    const chat = session.activeChat();
    const list = chat.locator(".chat-message-list");
    const sessionId = await chat.getAttribute("data-session-id");
    if (!sessionId) throw new Error("active chat is missing data-session-id");
    await waitForTranscriptEnd(list);
    for (const lineCount of [4, 9, 16]) {
      const marker = `SEND-LINES-REPLY-${lineCount}`;
      const releaseFile = path.join(
        backend.tmpDir,
        `send-lines-${lineCount}-${randomUUID()}.release`,
      );
      const promptAdded = waitForChatMessageAdded(ws, sessionId, "user", marker);
      await session.sendMessage(multilineHeldPrompt(releaseFile, lineCount, marker));
      await promptAdded;
      const lastLine = `${marker.toLowerCase()}-last-line`;
      await expect(chat.locator("[id^='msg-']").filter({ hasText: lastLine })).toBeVisible({
        timeout: 15_000,
      });
      await stabilizeTranscriptLayout(testPage, list);
      const geometry = await promptRowGeometry(list, marker, lastLine);
      expect(geometry.lastLineTop).not.toBeNull();
      expect(geometry.lastLineBottom).not.toBeNull();
      expect(geometry.lastLineTop!).toBeGreaterThanOrEqual(geometry.listTop - 1);
      expect(geometry.lastLineBottom!).toBeLessThanOrEqual(geometry.listBottom + 1);
      if (geometry.rowHeight <= geometry.listHeight - 2) {
        expect(geometry.rowTop).toBeGreaterThanOrEqual(geometry.listTop - 1);
        expect(geometry.rowBottom).toBeLessThanOrEqual(geometry.listBottom + 1);
      } else {
        expect(geometry.rowTop).toBeLessThan(geometry.listTop);
      }
      const replyAdded = waitForChatMessageAdded(ws, sessionId, "agent", marker, true);
      await writeFile(releaseFile, "release");
      await replyAdded;
      await waitForAgentReply(chat, marker, 15_000);
      await session.waitForChatIdle({ timeout: 30_000 });
      await waitForTranscriptEnd(list);
    }

    const toggle = session.chatStatusBar().getByTestId("auto-scroll-toggle-button");
    await toggle.click();
    await expect(toggle).toHaveAttribute("aria-pressed", "false");
    const frozenTop = await list.evaluate((element) => element.scrollTop);
    const marker = "SEND-LINES-DISABLED";
    const releaseFile = path.join(backend.tmpDir, `send-lines-disabled-${randomUUID()}.release`);
    const disabledPromptAdded = waitForChatMessageAdded(ws, sessionId, "user", marker);
    await session.sendMessage(multilineHeldPrompt(releaseFile, 9, marker));
    await disabledPromptAdded;
    const lastLine = `${marker.toLowerCase()}-last-line`;
    await expect(chat.locator("[id^='msg-']").filter({ hasText: lastLine })).toBeVisible({
      timeout: 15_000,
    });
    await stabilizeTranscriptLayout(testPage, list);
    expect(
      Math.abs((await list.evaluate((element) => element.scrollTop)) - frozenTop),
    ).toBeLessThanOrEqual(2);
    const disabledReplyAdded = waitForChatMessageAdded(ws, sessionId, "agent", marker, true);
    await writeFile(releaseFile, "release");
    await disabledReplyAdded;
    await waitForAgentReply(chat, marker, 15_000);
    await session.waitForChatIdle({ timeout: 30_000 });
    expect(
      Math.abs((await list.evaluate((element) => element.scrollTop)) - frozenTop),
    ).toBeLessThanOrEqual(2);
  });

  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.23
  test("hold-row: keeps a visible history row stable through turn completion", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(180_000);
    const ws = watchWs(testPage);
    const { session, chat, list } = await seedPreparedHistoryTask(
      testPage,
      apiClient,
      seedData,
      "Hold reading row through completion",
    );
    const sessionId = await chat.getAttribute("data-session-id");
    if (!sessionId) throw new Error("active chat is missing data-session-id");
    await expandPreparationStatus(chat, list);
    const releaseFile = path.join(backend.tmpDir, `hold-row-${randomUUID()}.release`);
    const promptAdded = waitForChatMessageAdded(ws, sessionId, "user", "HOLD-ROW-START");
    const startAdded = waitForChatMessageAdded(ws, sessionId, "agent", "HOLD-ROW-START", true);
    await session.sendMessage(buildHeldTurnScript(releaseFile));
    await promptAdded;
    await startAdded;
    await waitForAgentReply(chat, "HOLD-ROW-START", 15_000);
    const targetRow = chat.locator("[id^='msg-']").filter({ hasText: HOLD_ROW_STEP_MARKER });
    await expect(targetRow).toHaveCount(1);
    await expect(targetRow).toBeVisible({ timeout: 15_000 });
    const rowId = await targetRow.getAttribute("id");
    if (!rowId) throw new Error("history row is missing its id");
    await list.evaluate((element, targetId) => {
      const row = element.querySelector<HTMLElement>(`[id="${CSS.escape(targetId)}"]`);
      if (!row) throw new Error("history row is not rendered");
      element.scrollTop +=
        row.getBoundingClientRect().top - element.getBoundingClientRect().top - 120;
    }, rowId);
    await list.hover();
    await testPage.mouse.wheel(0, -40);
    await expect(chat.getByTestId("jump-to-latest-button")).toBeVisible({ timeout: 10_000 });
    await stabilizeTranscriptLayout(testPage, list);
    const beforeHeight = await list.evaluate((element) => element.scrollHeight);
    await startRowFrameProbe(list, rowId);
    const replyAdded = waitForChatMessageAdded(ws, sessionId, "agent", "HOLD-ROW-REPLY", true);
    await writeFile(releaseFile, "release");
    await replyAdded;
    await waitForAgentReply(chat, "HOLD-ROW-REPLY", 30_000);
    // Loaded history is kept at turn end, so the preparation row stays anchored.
    await expect(chat.locator("[id^='msg-prepare-progress-']")).toHaveCount(1);
    await expect
      .poll(() => list.evaluate((element) => element.scrollHeight))
      .toBeGreaterThan(beforeHeight);
    const probe = await stopRowFrameProbe(testPage);
    expect(probe.sampleCount).toBeGreaterThan(5);
    expect(probe.maxDisplacement).toBeLessThanOrEqual(1);
    const [rowBox, listBox] = await Promise.all([targetRow.boundingBox(), list.boundingBox()]);
    expect(rowBox).not.toBeNull();
    expect(listBox).not.toBeNull();
    expect(rowBox!.y).toBeGreaterThanOrEqual(listBox!.y - 1);
    expect(rowBox!.y + rowBox!.height).toBeLessThanOrEqual(listBox!.y + listBox!.height + 1);
  });

  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.20
  test("follows a live turn from the bottom, then pauses after a small upward wheel", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const output = await holdTranscriptAfterMarker(testPage, "LIVE-FOLLOW-START");
    const releaseOutput = output.release;
    try {
      await testPage.emulateMedia({ reducedMotion: "reduce" });
      const session = await seedOverflowingTask(
        testPage,
        apiClient,
        seedData,
        "Transcript live follow intent",
      );
      const list = chatList(testPage);
      await expect
        .poll(async () =>
          list.evaluate(
            (element) => element.scrollHeight - element.scrollTop - element.clientHeight,
          ),
        )
        .toBeLessThan(5);

      await session.sendMessageViaButton(
        'e2e:message("LIVE-FOLLOW-START")\ne2e:delay(2500)\ne2e:message("LIVE-FOLLOW-TAIL")',
      );
      await expect(
        session.activeChat().locator("[data-agent-message-body]").getByText("LIVE-FOLLOW-START"),
      ).toBeVisible();
      const runningStatus = list.getByRole("status", { name: /Working|Agent is running/ });
      await expect(runningStatus).toBeVisible({ timeout: 10_000 });
      await expect
        .poll(async () =>
          list.evaluate(
            (element) => element.scrollHeight - element.scrollTop - element.clientHeight,
          ),
        )
        .toBeLessThan(5);
      const listBox = await list.boundingBox();
      const statusBox = await runningStatus.boundingBox();
      expect(listBox).not.toBeNull();
      expect(statusBox).not.toBeNull();
      expect(statusBox!.y).toBeGreaterThanOrEqual(listBox!.y - 1);
      expect(statusBox!.y + statusBox!.height).toBeLessThanOrEqual(
        listBox!.y + listBox!.height + 1,
      );

      await list.hover();
      // Hover can scroll an actionable locator into view. Measure the wheel's
      // starting position after that action and the resulting browser layout.
      await list.evaluate(
        () =>
          new Promise<void>((resolve) =>
            requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
          ),
      );
      await expect.poll(output.tailIsHeld).toBe(true);
      const startTop = await list.evaluate((element) => element.scrollTop);
      // Move past the temporary footer so its removal cannot clamp the reader to the bottom.
      await testPage.mouse.wheel(0, -(Math.ceil(statusBox!.height) + 30));
      await expect
        .poll(async () => startTop - (await list.evaluate((element) => element.scrollTop)))
        .toBeGreaterThan(5);
      const readerTop = await list.evaluate((element) => element.scrollTop);
      releaseOutput();

      await expect(
        session.activeChat().locator("[data-agent-message-body]").getByText("LIVE-FOLLOW-TAIL"),
      ).toBeVisible({
        timeout: 10_000,
      });
      await expect
        .poll(
          async () => Math.abs((await list.evaluate((element) => element.scrollTop)) - readerTop),
          {
            timeout: 2_000,
            message: "new live output must not pull a reader back to the latest message",
          },
        )
        .toBeLessThanOrEqual(3);
    } finally {
      releaseOutput();
    }
  });
});

// @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.24
for (const mode of ["animated", "instant", "reduced"] as const) {
  test(`Thinking stays still through expansion and recovery (${mode})`, async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await checkThinkingPosition(testPage, apiClient, seedData, false, mode);
  });
}

for (const expanded of [false, true]) {
  test(
    "panel return with " + (expanded ? "expanded activity" : "hidden output"),
    async ({ testPage, apiClient, seedData }) => {
      await checkPanelReturn(testPage, apiClient, seedData, expanded);
    },
  );
}
