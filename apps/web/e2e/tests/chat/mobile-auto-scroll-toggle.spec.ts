import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import { randomUUID } from "node:crypto";
import { writeFile } from "node:fs/promises";
import path from "node:path";
import { type Locator, type Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { dwell, watchWs } from "../../helpers/causal-waits";
import { checkTouchReturn } from "./panel-return";
import { waitForSessionDone } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";
import { waitForStableActiveSession } from "../../helpers/session-store";
import { routeMainWebSocketWithMessageListResponseHold } from "../../helpers/ws-response-hold";
import { watchOlderMessageRequests } from "./message-pagination-helpers";
import { mockTurnGate } from "../../helpers/mock-turn-gate";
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
  touchDrag,
  waitForAgentReply,
  waitForChatMessageAdded,
  waitForTranscriptEnd,
} from "./reading-stability-helpers";

const MOBILE_END_TOLERANCE_PX = 10;

function mobileOverflowScript(prefix: string): string {
  return Array.from(
    { length: 30 },
    (_, index) =>
      `e2e:message("${prefix} ${index + 1} - lorem ipsum dolor sit amet consectetur adipiscing elit sed do eiusmod tempor incididunt ut labore et dolore magna aliqua")`,
  ).join("\n");
}

async function switchMobileTask(testPage: Page, title: string): Promise<void> {
  await openPhoneTaskSwitcher(testPage);
  const sheet = testPage.getByRole("dialog", { name: "Tasks" });
  const taskRow = sheet.getByTestId("sidebar-task-item").filter({ hasText: title });
  await expect(taskRow).toBeVisible({ timeout: 15_000 });
  // This test covers task-switch transcript continuity, not touch activation.
  // Use a click so the row's long-press drag sensor cannot consume the gesture
  // while the mobile drawer is under CI load.
  await taskRow.click();
  await expect(sheet).not.toBeVisible({ timeout: 10_000 });
}

type ReaderGestureElement = HTMLElement & {
  readerGestureProbe?: { events: string[]; controller: AbortController };
};

async function scrollMobileReaderIntoHistory(page: Page, list: Locator): Promise<number> {
  const client = await page.context().newCDPSession(page);
  let touching = false;
  let events: string[] = [];
  try {
    await list.evaluate((element: ReaderGestureElement) => {
      const probe = { events: [] as string[], controller: new AbortController() };
      element.readerGestureProbe = probe;
      for (const type of ["touchstart", "touchmove", "touchend"]) {
        element.addEventListener(
          type,
          (event) => {
            if (event.isTrusted) probe.events.push(type);
          },
          { capture: true, signal: probe.controller.signal },
        );
      }
    });
    const box = await list.boundingBox();
    if (!box) throw new Error("Mobile transcript has no reading viewport");
    const point = { x: box.x + box.width / 2, y: box.y + box.height / 4 };
    touching = true;
    await client.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [point] });
    await client.send("Input.dispatchTouchEvent", {
      type: "touchMove",
      touchPoints: [{ ...point, y: point.y + box.height / 2 }],
    });
    await client.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
    touching = false;
  } finally {
    try {
      if (touching)
        await client.send("Input.dispatchTouchEvent", { type: "touchCancel", touchPoints: [] });
    } finally {
      try {
        events = await list.evaluate((element: ReaderGestureElement) => {
          const probe = element.readerGestureProbe;
          probe?.controller.abort();
          delete element.readerGestureProbe;
          return probe?.events ?? [];
        });
      } finally {
        await client.detach();
      }
    }
  }
  expect(events).toEqual(["touchstart", "touchmove", "touchend"]);
  await expect
    .poll(() => list.evaluate((el) => el.scrollHeight - el.clientHeight - el.scrollTop))
    .toBeGreaterThan(100);
  let previousGeometry = "";
  let stableReads = 0;
  let settledGeometry = [-1, 0, 0];
  await expect
    .poll(
      async () => {
        const geometry = await list.evaluate((el) => [
          el.scrollTop,
          el.scrollHeight,
          el.clientHeight,
        ]);
        const key = geometry.join(":");
        stableReads = key === previousGeometry ? stableReads + 1 : 0;
        previousGeometry = key;
        settledGeometry = geometry;
        return stableReads;
      },
      { intervals: [100], message: "Mobile reading position and geometry should settle" },
    )
    .toBeGreaterThanOrEqual(3);
  const [top, height, viewportHeight] = settledGeometry;
  expect(top).toBeGreaterThan(100);
  expect(height - viewportHeight - top).toBeGreaterThan(100);
  return top;
}

/**
 * Seed a task whose mock-agent script emits enough distinct messages to
 * overflow the chat list, then open it and wait for the turn to finish.
 * Mirrors `auto-scroll-toggle.spec.ts`'s desktop fixture — kept as a
 * separate local copy rather than a shared import so this mobile-only file
 * stays self-contained (mobile specs live in their own Playwright project).
 */
async function seedOverflowingTask(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  messageCount = 30,
): Promise<SessionPage> {
  const script = Array.from(
    { length: messageCount },
    (_, i) =>
      `e2e:message("Filler message ${i + 1} - lorem ipsum dolor sit amet consectetur adipiscing elit sed do eiusmod tempor incididunt ut labore et dolore magna aliqua")`,
  ).join("\n");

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

  await waitForSessionDone(
    apiClient,
    task.id,
    task.session_id,
    "mobile overflow seed session should finish before opening the transcript",
  );
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  return session;
}

test.describe("Mobile transcript auto-scroll toggle", () => {
  test.describe.configure({ timeout: 120_000 });

  test("can be hidden without changing the mobile transcript auto-scroll default", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await apiClient.saveUserSettings({ show_transcript_auto_scroll_control: false });
    const session = await seedOverflowingTask(
      testPage,
      apiClient,
      seedData,
      "Mobile Auto-scroll Toggle Hidden",
    );
    const list = session.activeChat().locator(".chat-message-list");
    await expect
      .poll(async () => list.evaluate((el) => el.scrollHeight - el.clientHeight), {
        timeout: 15_000,
        message: "Waiting for chat to overflow",
      })
      .toBeGreaterThan(200);

    await expect(session.chatStatusBar().getByTestId("auto-scroll-toggle-button")).toHaveCount(0);
    await expect
      .poll(async () => list.evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight))
      .toBeLessThan(25);
  });

  test("task switch places cached history before its refresh settles", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(240_000);
    const taskA = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Mobile cached transcript A",
      seedData.agentProfileId,
      {
        description: mobileOverflowScript("Mobile environment A history"),
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    const taskB = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Mobile cached transcript B",
      seedData.agentProfileId,
      {
        description: mobileOverflowScript("Mobile environment B history"),
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!taskA.session_id || !taskB.session_id) {
      throw new Error("createTaskWithAgent did not return both session ids");
    }
    await waitForSessionDone(apiClient, taskA.id, taskA.session_id, "mobile task A should finish");
    await waitForSessionDone(apiClient, taskB.id, taskB.session_id, "mobile task B should finish");

    const refreshHold = await routeMainWebSocketWithMessageListResponseHold(testPage);
    const olderRequests = watchOlderMessageRequests(testPage, taskA.session_id);
    await testPage.goto(`/t/${taskA.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await waitForStableActiveSession(testPage, taskA.session_id);
    const list = session.activeChat().locator(".chat-message-list");
    await expect
      .poll(async () => list.evaluate((element) => element.scrollHeight - element.clientHeight), {
        timeout: 15_000,
        message: "mobile task A transcript should overflow",
      })
      .toBeGreaterThan(200);

    await switchMobileTask(testPage, "Mobile cached transcript B");
    await waitForStableActiveSession(testPage, taskB.session_id);
    refreshHold.holdNextLatestWindow(taskA.session_id);
    await switchMobileTask(testPage, "Mobile cached transcript A");
    await waitForStableActiveSession(testPage, taskA.session_id);
    await expect.poll(refreshHold.heldCount, { timeout: 5_000 }).toBe(1);
    await expect
      .poll(
        async () =>
          list.evaluate(
            (element) => element.scrollHeight - element.scrollTop - element.clientHeight,
          ),
        {
          timeout: 2_000,
          message: "mobile cached transcript should be at the bottom before refresh release",
        },
      )
      .toBeLessThan(MOBILE_END_TOLERANCE_PX);
    refreshHold.releaseHeldResponse();
    await expect
      .poll(async () =>
        list.evaluate((element) => element.scrollHeight - element.scrollTop - element.clientHeight),
      )
      .toBeLessThan(MOBILE_END_TOLERANCE_PX);
    await dwell(
      testPage,
      500,
      "negative-assertion",
      "observe mobile pagination after first refresh release",
    );
    expect(olderRequests).toHaveLength(0);

    const targetScrollTop = await scrollMobileReaderIntoHistory(testPage, list);
    const toggle = session.chatStatusBar().getByTestId("auto-scroll-toggle-button");
    await toggle.tap();
    await expect(toggle).toHaveAttribute("aria-pressed", "false");

    await switchMobileTask(testPage, "Mobile cached transcript B");
    await waitForStableActiveSession(testPage, taskB.session_id);
    refreshHold.holdNextLatestWindow(taskA.session_id);
    await switchMobileTask(testPage, "Mobile cached transcript A");
    await waitForStableActiveSession(testPage, taskA.session_id);
    await expect.poll(refreshHold.heldCount, { timeout: 5_000 }).toBe(1);
    await expect
      .poll(
        async () =>
          Math.abs((await list.evaluate((element) => element.scrollTop)) - targetScrollTop),
        {
          timeout: 2_000,
          message:
            "mobile cached transcript should restore its saved position before refresh release",
        },
      )
      .toBeLessThanOrEqual(20);
    refreshHold.releaseHeldResponse();
    await expect
      .poll(async () =>
        Math.abs((await list.evaluate((element) => element.scrollTop)) - targetScrollTop),
      )
      .toBeLessThanOrEqual(20);
    await dwell(
      testPage,
      500,
      "negative-assertion",
      "observe mobile pagination after second refresh release",
    );
    expect(olderRequests).toHaveLength(0);

    const documentWidth = await testPage.evaluate(() => ({
      clientWidth: document.documentElement.clientWidth,
      scrollWidth: document.documentElement.scrollWidth,
    }));
    expect(documentWidth.scrollWidth).toBeLessThanOrEqual(documentWidth.clientWidth);
  });

  test("is reachable and toggles by touch", async ({ testPage, apiClient, seedData }) => {
    const session = await seedOverflowingTask(
      testPage,
      apiClient,
      seedData,
      "Mobile Auto-scroll Toggle Reachable",
      2,
    );

    const toggle = session.chatStatusBar().getByTestId("auto-scroll-toggle-button");
    await expect(toggle).toBeVisible({ timeout: 10_000 });
    await expect(toggle).toBeInViewport();
    await expect(toggle).toBeEnabled();
    await expect(toggle).toHaveAttribute("aria-pressed", "true");

    await toggle.tap();
    await expect(toggle).toHaveAttribute("aria-pressed", "false");

    await toggle.tap();
    await expect(toggle).toHaveAttribute("aria-pressed", "true");
  });

  test("disabling freezes the position and suppresses auto-scroll for new messages in the mobile chat layout", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const session = await seedOverflowingTask(
      testPage,
      apiClient,
      seedData,
      "Mobile Auto-scroll Toggle Freeze",
    );

    const activeChat = session.activeChat();
    const list = activeChat.locator(".chat-message-list");
    await expect(list).toHaveCount(1);
    await expect
      .poll(async () => list.evaluate((el) => el.scrollHeight - el.clientHeight), {
        timeout: 15_000,
        message: "Waiting for chat to overflow",
      })
      .toBeGreaterThan(200);

    const targetScrollTop = await scrollMobileReaderIntoHistory(testPage, list);
    expect(targetScrollTop).toBeGreaterThan(100);

    const toggle = session.chatStatusBar().getByTestId("auto-scroll-toggle-button");
    await toggle.tap();
    await expect(toggle).toHaveAttribute("aria-pressed", "false");

    expect(Math.abs((await list.evaluate((el) => el.scrollTop)) - targetScrollTop)).toBeLessThan(
      10,
    );

    // A brand-new message arrives while scrolled away from the bottom and
    // disabled — the view must not jump.
    const marker = "New content while disabled on mobile";
    await session.sendMessageViaButton(`e2e:message("${marker}")`);
    await expect(activeChat.getByText(marker, { exact: true }).last()).toBeVisible({
      timeout: 15_000,
    });
    await expect
      .poll(async () => list.evaluate((el) => el.scrollTop), { timeout: 2_000 })
      .toBeLessThan(targetScrollTop + 10);
    expect(await list.evaluate((el) => el.scrollTop)).toBeGreaterThan(targetScrollTop - 10);
  });

  test("enabled auto-scroll stays at the bottom for live messages on mobile", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const session = await seedOverflowingTask(
      testPage,
      apiClient,
      seedData,
      "Mobile Auto-scroll Toggle Enabled Live Message",
    );
    const activeChat = session.activeChat();
    const list = activeChat.locator(".chat-message-list");
    await expect
      .poll(async () => list.evaluate((el) => el.scrollHeight - el.clientHeight), {
        timeout: 15_000,
        message: "Waiting for chat to overflow",
      })
      .toBeGreaterThan(200);

    const toggle = session.chatStatusBar().getByTestId("auto-scroll-toggle-button");
    await expect(toggle).toHaveAttribute("aria-pressed", "true");

    const marker = "New content while enabled on mobile";
    await session.sendMessageViaButton(`e2e:message("${marker}")`);
    await waitForAgentReply(activeChat, marker, 15_000);
    await expect
      .poll(async () => list.evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight), {
        timeout: 5_000,
        message: "enabled mobile auto-scroll should stay at the bottom after live content",
      })
      .toBeLessThan(10);
  });

  test("disabling from the bottom freezes the view when new content arrives", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    const session = await seedOverflowingTask(
      testPage,
      apiClient,
      seedData,
      "Mobile Auto-scroll Toggle Bottom Anchor",
    );
    const activeChat = session.activeChat();
    const list = activeChat.locator(".chat-message-list");
    // Establish the true-bottom precondition after the mobile sticky prompt
    // bar has joined the scroll layout.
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

    const toggle = session.chatStatusBar().getByTestId("auto-scroll-toggle-button");
    await toggle.tap();
    await expect(toggle).toHaveAttribute("aria-pressed", "false");

    const frozenScrollTop = await list.evaluate((el) => el.scrollTop);
    const marker = "New content while disabled at bottom on mobile";
    const gate = mockTurnGate(backend.tmpDir, marker);
    try {
      await session.sendMessageViaButton(gate.prompt);
      await expect(
        activeChat.getByText("Queue blocking turn started", { exact: true }),
      ).toBeVisible();
      // Hold the response until the submitted prompt's scroll position settles.
      await list.evaluate(async (el) => {
        let previous = el.scrollTop;
        let stableFrames = 0;
        for (let frame = 0; frame < 30; frame++) {
          await new Promise<void>((resolve) => requestAnimationFrame(() => resolve()));
          const current = el.scrollTop;
          stableFrames = Math.abs(current - previous) <= 0.5 ? stableFrames + 1 : 0;
          previous = current;
          if (stableFrames === 3) return current;
        }
        throw new Error("transcript scroll position did not settle after prompt submission");
      });
      const markerMessages = activeChat.getByText(marker, { exact: false });
      await expect(markerMessages).toHaveCount(1);
      await gate.release();
      await expect(markerMessages).toHaveCount(2, { timeout: 15_000 });
      await waitForAgentReply(activeChat, marker, 15_000);
      // The disabled transcript re-applies its frozen offset on every message and
      // working-state render, so the turn ending is the render to await first.
      // Wait without reloading: a reload would restore the offset being checked.
      await expect(session.anyIdleInput()).toBeVisible({ timeout: 30_000 });

      await expect
        .poll(
          async () =>
            list.evaluate(
              (el, expectedScrollTop) => Math.abs(el.scrollTop - expectedScrollTop),
              frozenScrollTop,
            ),
          { timeout: 2_000 },
        )
        .toBeLessThanOrEqual(2);
    } finally {
      await gate.release();
    }
  });

  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.21
  test("inner-input: nested mobile tool output consumes touch without pausing follow until its chaining edge", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const { chat, list, sessionId } = await seedNestedToolOutputTask(
      testPage,
      apiClient,
      seedData,
      "Mobile nested tool output follow",
    );
    await chat.getByTestId("activity-toggle").tap();
    await chat.getByRole("button", { name: "Show command output" }).tap();
    const output = chat.getByTestId("tool-execute-output").locator("pre");
    await expect(output).toHaveCount(1);
    await expect(output).toBeVisible();
    await chat.getByTestId("jump-to-latest-button").tap();
    await expect
      .poll(() => output.evaluate((element) => element.scrollHeight - element.clientHeight))
      .toBeGreaterThan(40);
    await waitForTranscriptEnd(list, 10);
    await stabilizeTranscriptLayout(testPage, list);
    await output.evaluate((element) => {
      element.scrollTop = 180;
    });
    const box = await output.boundingBox();
    expect(box).not.toBeNull();
    const centerX = box!.x + box!.width / 2;
    const innerBefore = await output.evaluate((element) => element.scrollTop);
    await touchDrag(
      testPage,
      { x: centerX, y: box!.y + box!.height / 2 - 20 },
      { x: centerX, y: box!.y + box!.height / 2 + 30 },
    );
    await expect
      .poll(() => output.evaluate((element) => element.scrollTop))
      .toBeLessThan(innerBefore - 5);
    expect(await list.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);

    await apiClient.seedSessionMessage(sessionId, {
      type: "message",
      content: "NESTED-TOOL-MOBILE-TAIL",
    });
    await expect(chat.getByText("NESTED-TOOL-MOBILE-TAIL", { exact: true })).toBeVisible({
      timeout: 15_000,
    });
    await waitForTranscriptEnd(list);
    await output.scrollIntoViewIfNeeded();
    await output.evaluate((element) => {
      element.scrollTop = 0;
    });
    await stabilizeTranscriptLayout(testPage, list);
    const boxAtTop = await output.boundingBox();
    expect(boxAtTop).not.toBeNull();
    const outerBefore = await list.evaluate((element) => element.scrollTop);
    for (let attempt = 0; attempt < 2; attempt += 1) {
      await touchDrag(
        testPage,
        { x: boxAtTop!.x + boxAtTop!.width / 2, y: boxAtTop!.y + boxAtTop!.height / 2 - 20 },
        { x: boxAtTop!.x + boxAtTop!.width / 2, y: boxAtTop!.y + boxAtTop!.height / 2 + 80 },
      );
      await stabilizeTranscriptLayout(testPage, list);
      if ((await list.evaluate((element) => element.scrollTop)) < outerBefore - 5) break;
    }
    await expect
      .poll(() => list.evaluate((element) => element.scrollTop))
      .toBeLessThan(outerBefore - 5);
    await expect(chat.getByTestId("jump-to-latest-button")).toBeVisible({ timeout: 10_000 });
    const chainedTop = await list.evaluate((element) => element.scrollTop);
    await apiClient.seedSessionMessage(sessionId, {
      type: "message",
      content: "NESTED-TOOL-EDGE-TAIL",
    });
    await expect(chat.getByText("NESTED-TOOL-EDGE-TAIL", { exact: true })).toBeVisible({
      timeout: 15_000,
    });
    await expect(chat.getByTestId("jump-to-latest-button")).toBeVisible({ timeout: 10_000 });
    const afterEdge = await list.evaluate((element) => element.scrollTop);
    expect(afterEdge).toBeLessThanOrEqual(chainedTop + 1);
  });

  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.19, AC-UI-TRANSCRIPT-AUTO-SCROLL-001.22
  test("send-lines: mobile multiline prompts stay visible and followed until a delayed reply", async ({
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
      "Mobile send lines multiline prompt",
    );
    const chat = session.activeChat();
    const list = chat.locator(".chat-message-list");
    const sessionId = await chat.getAttribute("data-session-id");
    if (!sessionId) throw new Error("active chat is missing data-session-id");
    await waitForTranscriptEnd(list, 10);
    for (const lineCount of [4, 9, 16]) {
      const marker = `MOBILE-SEND-LINES-${lineCount}`;
      const releaseFile = path.join(
        backend.tmpDir,
        `mobile-send-lines-${lineCount}-${randomUUID()}.release`,
      );
      const promptAdded = waitForChatMessageAdded(ws, sessionId, "user", marker);
      await session.sendMessageViaButton(multilineHeldPrompt(releaseFile, lineCount, marker));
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
    await toggle.tap();
    await expect(toggle).toHaveAttribute("aria-pressed", "false");
    const frozenTop = await list.evaluate((element) => element.scrollTop);
    const disabledMarker = "MOBILE-SEND-LINES-DISABLED";
    const releaseFile = path.join(
      backend.tmpDir,
      `mobile-send-lines-disabled-${randomUUID()}.release`,
    );
    const disabledPromptAdded = waitForChatMessageAdded(ws, sessionId, "user", disabledMarker);
    await session.sendMessageViaButton(multilineHeldPrompt(releaseFile, 9, disabledMarker));
    await disabledPromptAdded;
    const disabledLastLine = `${disabledMarker.toLowerCase()}-last-line`;
    await expect(chat.locator("[id^='msg-']").filter({ hasText: disabledLastLine })).toBeVisible({
      timeout: 15_000,
    });
    await stabilizeTranscriptLayout(testPage, list);
    expect(
      Math.abs((await list.evaluate((element) => element.scrollTop)) - frozenTop),
    ).toBeLessThanOrEqual(2);
    const disabledReplyAdded = waitForChatMessageAdded(
      ws,
      sessionId,
      "agent",
      disabledMarker,
      true,
    );
    await writeFile(releaseFile, "release");
    await disabledReplyAdded;
    await waitForAgentReply(chat, disabledMarker, 15_000);
    await session.waitForChatIdle({ timeout: 30_000 });
    expect(
      Math.abs((await list.evaluate((element) => element.scrollTop)) - frozenTop),
    ).toBeLessThanOrEqual(2);
  });

  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.23
  test("hold-row: mobile keeps a visible history row stable through turn completion", async ({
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
      "Mobile hold reading row through completion",
    );
    const sessionId = await chat.getAttribute("data-session-id");
    if (!sessionId) throw new Error("active chat is missing data-session-id");
    await expandPreparationStatus(chat, list);
    const releaseFile = path.join(backend.tmpDir, `mobile-hold-row-${randomUUID()}.release`);
    const promptAdded = waitForChatMessageAdded(ws, sessionId, "user", "HOLD-ROW-START");
    const startAdded = waitForChatMessageAdded(ws, sessionId, "agent", "HOLD-ROW-START", true);
    await session.sendMessageViaButton(buildHeldTurnScript(releaseFile));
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
        row.getBoundingClientRect().top - element.getBoundingClientRect().top - 100;
    }, rowId);
    const listBox = await list.boundingBox();
    expect(listBox).not.toBeNull();
    await touchDrag(
      testPage,
      { x: listBox!.x + listBox!.width - 20, y: listBox!.y + listBox!.height / 2 },
      { x: listBox!.x + listBox!.width - 20, y: listBox!.y + listBox!.height / 2 + 50 },
    );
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
    const [rowBox, afterListBox] = await Promise.all([targetRow.boundingBox(), list.boundingBox()]);
    expect(rowBox).not.toBeNull();
    expect(afterListBox).not.toBeNull();
    expect(rowBox!.y).toBeGreaterThanOrEqual(afterListBox!.y - 1);
    expect(rowBox!.y + rowBox!.height).toBeLessThanOrEqual(
      afterListBox!.y + afterListBox!.height + 1,
    );
  });

  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.20
  test("follows a live turn from the bottom, then pauses after a small upward touch", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
    backend,
  }) => {
    await testPage.emulateMedia({ reducedMotion: "reduce" });
    const session = await seedOverflowingTask(
      testPage,
      apiClient,
      seedData,
      "Mobile transcript live follow intent",
    );
    const activeChat = session.activeChat();
    const list = activeChat.locator(".chat-message-list");
    await expect
      .poll(async () =>
        list.evaluate((element) => element.scrollHeight - element.scrollTop - element.clientHeight),
      )
      .toBeLessThan(5);

    const liveTail = mockTurnGate(backend.tmpDir, "MOBILE-LIVE-FOLLOW-TAIL", {
      announceStart: false,
    });
    const finish = mockTurnGate(backend.tmpDir, "MOBILE-LIVE-FOLLOW-FINAL", {
      announceStart: false,
    });
    try {
      await session.sendMessageViaButton(
        ['e2e:message("MOBILE-LIVE-FOLLOW-START")', liveTail.prompt, finish.prompt].join("\n"),
      );
      const agentMessages = activeChat.getByTestId("agent-message-highlight");
      await expect(
        agentMessages.getByText("MOBILE-LIVE-FOLLOW-START", { exact: false }),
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

      const startTop = await list.evaluate((element) => element.scrollTop);
      const box = await list.boundingBox();
      expect(box).not.toBeNull();
      await list.evaluate((element) => {
        const events = ((
          window as Window & { __transcriptTouchEvents?: { start: number; move: number } }
        ).__transcriptTouchEvents = { start: 0, move: 0 });
        element.addEventListener("touchstart", () => events.start++, { capture: true });
        element.addEventListener("touchmove", () => events.move++, { capture: true });
      });
      const scrollEnded = list.evaluate(
        (element) =>
          new Promise<void>((resolve) => {
            element.addEventListener("scrollend", () => resolve(), { once: true });
          }),
      );
      const client = await testPage.context().newCDPSession(testPage);
      const point = { x: box!.x + box!.width / 2, y: box!.y + box!.height / 2 };
      await client.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [point] });
      await client.send("Input.dispatchTouchEvent", {
        type: "touchMove",
        touchPoints: [{ ...point, y: point.y + 30 }],
      });
      await client.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
      await client.detach();
      await scrollEnded;
      const touchEvents = await testPage.evaluate(
        () =>
          (
            window as Window & {
              __transcriptTouchEvents?: { start: number; move: number };
            }
          ).__transcriptTouchEvents,
      );
      expect(touchEvents?.start).toBeGreaterThan(0);
      expect(touchEvents?.move).toBeGreaterThan(0);
      await expect
        .poll(async () => startTop - (await list.evaluate((element) => element.scrollTop)))
        .toBeGreaterThan(5);
      await stabilizeTranscriptLayout(testPage, list);
      const readerTop = await list.evaluate((element) => element.scrollTop);
      await liveTail.release();

      await expect(
        agentMessages.getByText("MOBILE-LIVE-FOLLOW-TAIL", { exact: false }),
      ).toBeVisible({
        timeout: 10_000,
      });
      await stabilizeTranscriptLayout(testPage, list);
      const afterTail = await list.evaluate((element) => element.scrollTop);
      expect(
        Math.abs(afterTail - readerTop),
        "new live output must not pull a phone reader back to the latest message",
      ).toBeLessThanOrEqual(3);
      await expect(runningStatus).toBeVisible();
      await prCapture.screenshot("held-reading-phone", {
        caption: "Phone transcript retains the reading position after upward touch and new output.",
      });
    } finally {
      await liveTail.release();
      await finish.release();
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
    await checkThinkingPosition(testPage, apiClient, seedData, true, mode);
  });
}

test("panel return touch recovery", async ({ testPage, apiClient, seedData }) => {
  await checkTouchReturn(testPage, apiClient, seedData);
});
