import { openPhoneTaskContext } from "../../helpers/phone-task-navigation";
import type { AppState } from "@/lib/state/store";
import { completedTurnCases } from "./completed-turn-helpers";
import { randomUUID } from "node:crypto";
import path from "node:path";
import { writeFile } from "node:fs/promises";
import type { Locator, Page } from "@playwright/test";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { test, expect } from "../../fixtures/test-base";
import { watchWs, type WsFrame } from "../../helpers/causal-waits";
import { waitForStableActiveSession } from "../../helpers/session-store";
import { SessionPage } from "../../pages/session-page";
import { quickChatFailureInspection } from "./quick-chat-compact-activity-helpers";
import {
  startRowFrameProbe,
  stopRowFrameProbe,
  stabilizeTranscriptLayout,
  waitForTranscriptEnd,
  waitForTranscriptOverflow,
  waitForTwoFrames,
} from "./reading-stability-helpers";

async function runningElapsedSeconds(status: Locator) {
  const duration = await status.getByTestId("turn-elapsed-time").innerText();
  let seconds = 0;
  const multipliers: Record<string, number> = { h: 3600, m: 60, s: 1 };
  for (const [, value, unit] of duration.matchAll(/(\d+)([hms])/g)) {
    seconds += Number(value) * (multipliers[unit] ?? 1);
  }
  return seconds;
}

async function requireMessageId(
  eventPromise: Promise<WsFrame>,
  missingEvent: string,
  missingMessageId: string,
) {
  const event = await eventPromise.catch((cause: unknown) => {
    throw new Error(missingEvent, { cause });
  });
  const messageId = event.payload.message_id;
  if (typeof messageId !== "string") throw new Error(missingMessageId);
  return { event, messageId };
}

async function activateAtViewport(locator: Locator, phone: boolean, desktopKey?: string) {
  if (phone) await locator.tap();
  else if (desktopKey) await locator.press(desktopKey);
  else await locator.click();
}

async function checkHeaderAlignment(group: Locator, state: string) {
  const label = group.getByTestId("activity-description");
  const glyph = group.locator(":scope > span:first-child svg").filter({ visible: true });
  const offset = await glyph.evaluateAll(
    (icons, text) => {
      const visible = icons.find((icon) =>
        [icon, icon.parentElement!].every((node) => getComputedStyle(node).opacity === "1"),
      );
      if (!visible || !text) throw new Error("Missing activity glyph or description");
      const center = (node: Element) => {
        const box = node.getBoundingClientRect();
        return box.y + box.height / 2;
      };
      return center(visible) - center(text);
    },
    await label.elementHandle(),
  );
  await group.screenshot({ path: test.info().outputPath(state + ".png") });
  await writeFile(test.info().outputPath(state + ".json"), JSON.stringify({ offset }));
  expect(Math.abs(offset)).toBeLessThanOrEqual(1);
}

async function verifyLiveHeaderStates(
  group: Locator,
  phone: boolean,
  page: Page,
  prCapture: PrAssetCapture,
) {
  const label = group.getByTestId("activity-description");
  const prefix = phone ? "phone" : "desktop";
  await expect(label).toHaveText("Running command");
  await prCapture.screenshot(prefix + "-command-running", {
    locator: group,
    caption: `${prefix === "phone" ? "Phone" : "Desktop"} running command header`,
  });
  if (phone) {
    expect((await group.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await checkHeaderAlignment(group, "phone-running");
    return { label, prefix };
  }

  await checkHeaderAlignment(group, "desktop-rest");
  const before = await label.boundingBox();
  await group.hover();
  await expect(group.locator(".tabler-icon-chevron-right")).toHaveCSS("opacity", "1");
  await checkHeaderAlignment(group, "desktop-hover");
  expect(await label.boundingBox()).toEqual(before);
  await page.mouse.move(0, 0);
  await group.focus();
  await expect(group.locator(".tabler-icon-chevron-right")).toHaveCSS("opacity", "1");
  await checkHeaderAlignment(group, "desktop-focus");
  return { label, prefix };
}

/** Elapsed time sits right after the action text and stays inside the row. */
async function expectTimerBesideAction(group: Locator, state: string) {
  const row = activityHeaderRow(group);
  const timer = row.getByTestId("turn-elapsed-time");
  await expect(timer).toBeVisible();
  const { gap, overflow } = await row.evaluate((element) => {
    const time = element.querySelector('[data-testid="turn-elapsed-time"]')!;
    const action = element.querySelector('[data-testid="activity-toggle"]')!.lastElementChild!;
    const timeBox = time.getBoundingClientRect();
    return {
      gap: timeBox.left - action.getBoundingClientRect().right,
      overflow: timeBox.right - element.getBoundingClientRect().right,
    };
  });
  await row.screenshot({ path: test.info().outputPath(state + ".png") });
  expect(gap).toBeGreaterThanOrEqual(0);
  expect(gap).toBeLessThanOrEqual(12);
  expect(overflow).toBeLessThanOrEqual(0);
}

async function expectFullRowToggles(group: Locator, phone: boolean) {
  const row = activityHeaderRow(group);
  const box = (await row.boundingBox())!;
  const emptyEnd = { position: { x: box.width - 4, y: box.height / 2 } };
  for (const expanded of ["true", "false"]) {
    if (phone) await row.tap(emptyEnd);
    else await row.click(emptyEnd);
    await expect(group).toHaveAttribute("aria-expanded", expanded);
  }
}

const WORKING = "Working...";

function workingRow(chat: Locator) {
  return chat.locator('[role="status"][aria-label]').filter({ hasText: /Working/ });
}

function activityHeaderRow(group: Locator) {
  return group.locator("xpath=..");
}

/** The tool row carries the live status between calls, with no separate Working row. */
async function expectWorkingInHeader(chat: Locator, group: Locator, count: number) {
  const row = activityHeaderRow(group);
  await expect(group.getByTestId("activity-description")).toHaveText(WORKING);
  await expect(group.getByTestId("activity-operation-count")).toHaveText(String(count));
  await expect(group.locator(".spinner-grid")).toBeVisible();
  await expect(row.getByTestId("activity-live-status")).toHaveText(WORKING);
  await expect(group).toHaveAccessibleName("Activity");
  await expect(group).toHaveAccessibleDescription(WORKING);
  await expect(row.getByRole("timer", { name: "duration" })).toHaveText(/\d+s/);
  await expect(workingRow(chat)).toHaveCount(0);
}

export function activityCases(phone: boolean) {
  liveActivity(phone);
  completedTurnCases(phone);
  quickChatFailureInspection(phone);
  // @covers AC-UI-COMPACT-ACTIVITY-001.1 AC-UI-COMPACT-ACTIVITY-001.2 AC-UI-COMPACT-ACTIVITY-001.3 AC-UI-COMPACT-ACTIVITY-001.5 AC-UI-COMPACT-ACTIVITY-002.2
  test("inspect a compact run without moving the reader", async ({
    testPage: page,
    apiClient: api,
    seedData: seed,
    prCapture,
  }) => {
    watchWs(page);
    const task = await api.createTask(seed.workspaceId, "Simplify Quick Chat toolbar controls", {
      description: "Check the toolbar documentation and update the task plan.",
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
      agent_profile_id: seed.agentProfileId,
      repository_ids: [seed.repositoryId],
    });
    const { session_id: id } = await api.seedTaskSession(task.id, {
      state: "IDLE",
      agentProfileId: seed.agentProfileId,
    });
    await api.seedAgentMessages(id, 24, "Context");
    const now = new Date().toISOString();
    const say = (content: string) =>
      api.seedSessionMessage(id, {
        type: "message",
        content,
        turnStartedAt: now,
        turnCompletedAt: now,
      });
    await say(
      "I found two guides that still mention the old toolbar. I’ll update both and check the examples.",
    );
    const commands = [
      "rg toolbar docs/public",
      "cat docs/public/quick-chat.md",
      "git diff --stat",
      "git status --short",
      "rg QuickChat apps/web",
      "ls docs/public",
      "pnpm test",
    ];
    for (const [i, command] of commands.entries()) {
      await api.seedSessionMessage(id, {
        type: "tool_execute",
        content: command,
        metadata: {
          status: "complete",
          tool_call_id: "tool-" + i,
          normalized: {
            shell_exec: {
              command,
              work_dir: "/workspace",
              output: { exit_code: 0, stdout: "Toolbar reference" },
            },
          },
        },
      });
    }
    await api.seedSessionMessage(id, {
      type: "tool_execute",
      content: "pnpm lint",
      metadata: {
        status: "complete",
        tool_call_id: "lint",
        normalized: { shell_exec: { background: true, command: "pnpm lint" } },
      },
    });
    await api.seedSessionMessage(id, {
      type: "tool_call",
      content: "Check both guides",
      metadata: {
        status: "complete",
        tool_call_id: "review",
        normalized: {
          kind: "subagent_task",
          subagent_task: {
            subagent_type: "Reviewer",
            description: "Check both guides",
            status: "completed",
            result_text: "Both guides now use the new toolbar.",
          },
        },
      },
    });
    await say("The guides are updated. The examples still pass.");
    if (phone) await page.setViewportSize({ width: 393, height: 568 });
    await page.goto("/t/" + task.id);
    const session = new SessionPage(page);
    await session.waitForLoad();
    const chat = session.activeChat();
    const list = chat.locator(".chat-message-list");
    const groups = chat.getByTestId("activity-toggle");
    const group = groups.filter({ hasText: "Ran 7 commands" });
    const activate = (row: Locator) => (phone ? row.tap() : row.click());
    await expect(groups).toHaveCount(2);
    await expect(group).toHaveAttribute("aria-expanded", "false");
    await expect(chat.getByTestId("activity-command")).toHaveCount(0);
    await waitForTranscriptOverflow(list);
    await stabilizeTranscriptLayout(page, list);
    await waitForTranscriptEnd(list);
    const autoScroll = session.chatStatusBar().getByTestId("auto-scroll-toggle-button");
    await expect(autoScroll).toHaveAttribute("aria-pressed", "true");
    await (phone ? autoScroll.tap() : autoScroll.click());
    await expect(autoScroll).toHaveAttribute("aria-pressed", "false");
    if (phone) expect((await group.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    const view = phone ? "phone" : "desktop";
    await prCapture.screenshot(view + "-activity", {
      caption: "Collapsed tools, background command and reviewer",
    });
    const row = await group.evaluate((el) => el.closest('[id^="msg-"]')!.id);
    await list.evaluate((element, rowId) => {
      const target = element.querySelector<HTMLElement>(`[id="${CSS.escape(rowId)}"]`);
      if (!target) throw new Error(`Missing older activity row ${rowId}`);
      const targetTop = target.getBoundingClientRect().top;
      const desiredTop = element.getBoundingClientRect().bottom - 72;
      const nextScrollTop = element.scrollTop + targetTop - desiredTop;
      element.scrollTop = Math.min(
        element.scrollHeight - element.clientHeight,
        Math.max(0, nextScrollTop),
      );
    }, row);
    await waitForTwoFrames(page);
    await expect(group).toBeInViewport();
    const before = await list.evaluate((element, rowId) => {
      const target = element.querySelector<HTMLElement>(`[id="${CSS.escape(rowId)}"]`);
      if (!target) throw new Error(`Missing activity row ${rowId}`);
      return {
        scrollTop: element.scrollTop,
        rootTop: element.getBoundingClientRect().top,
        rootBottom: element.getBoundingClientRect().bottom,
        rowTop: target.getBoundingClientRect().top,
        documentScrollY: window.scrollY,
      };
    }, row);
    await startRowFrameProbe(list, row);
    await activate(group);
    const history = chat.getByTestId("activity-command");
    await expect(history).toHaveCount(7);
    await expect(groups.filter({ hasText: "Launched" })).toHaveAttribute("aria-expanded", "false");
    await waitForTwoFrames(page);
    const after = await list.evaluate((element, rowId) => {
      const target = element.querySelector<HTMLElement>(`[id="${CSS.escape(rowId)}"]`);
      if (!target) throw new Error(`Missing expanded activity row ${rowId}`);
      const entries = target.querySelectorAll<HTMLElement>("[data-activity-entry]");
      const first = entries.item(0);
      const last = entries.item(entries.length - 1);
      const header = target.querySelector<HTMLElement>('[data-testid="activity-toggle"]');
      return {
        scrollTop: element.scrollTop,
        maxScrollTop: element.scrollHeight - element.clientHeight,
        rootTop: element.getBoundingClientRect().top,
        rowHeight: target.getBoundingClientRect().height,
        headerTop: header?.getBoundingClientRect().top ?? Number.NaN,
        firstEntryTop: first?.getBoundingClientRect().top ?? Number.NEGATIVE_INFINITY,
        lastEntryBottom: last?.getBoundingClientRect().bottom ?? Number.POSITIVE_INFINITY,
        rootBottom: element.getBoundingClientRect().bottom,
        documentScrollY: window.scrollY,
      };
    }, row);
    const revealOverflow = Math.max(0, after.rowHeight - (before.rootBottom - before.rowTop));
    const availableReveal = Math.max(0, after.maxScrollTop - before.scrollTop);
    const expectedReveal = Math.min(availableReveal, revealOverflow);
    const actualReveal = after.scrollTop - before.scrollTop;
    expect(Math.abs(actualReveal - expectedReveal)).toBeLessThanOrEqual(1);
    expect(after.lastEntryBottom).toBeLessThanOrEqual(after.rootBottom + 1);
    expect(Math.abs(after.documentScrollY - before.documentScrollY)).toBeLessThanOrEqual(1);
    if (after.rowHeight <= after.rootBottom - after.rootTop) {
      expect(after.firstEntryTop).toBeGreaterThanOrEqual(after.rootTop - 1);
    }
    await expect(autoScroll).toHaveAttribute("aria-pressed", "false");
    expect(
      await page.evaluate(
        (sessionId) => sessionStorage.getItem(`kandev.transcript-auto-scroll-enabled.${sessionId}`),
        id,
      ),
    ).toBe("false");
    const frames = await stopRowFrameProbe(page);
    await writeFile(test.info().outputPath("inspect.json"), JSON.stringify(frames));
    expect(Math.abs(frames.maxDisplacement - expectedReveal)).toBeLessThanOrEqual(1);
    const composerBox = await chat.locator(".tiptap.ProseMirror").boundingBox();
    if (!composerBox) throw new Error("Chat composer geometry is unavailable");
    expect(after.rootBottom).toBeLessThanOrEqual(composerBox.y + 1);
    await writeFile(
      test.info().outputPath("reveal-group-end.json"),
      JSON.stringify({
        before,
        after,
        revealOverflow,
        availableReveal,
        expectedReveal,
        actualReveal,
        composerTop: composerBox.y,
        frameProbe: frames,
      }),
    );
    await stabilizeTranscriptLayout(page, list);
    await prCapture.screenshot(view + "-history", {
      caption: "Inspecting command history independently",
    });
    const inspectedCommand = history.filter({ hasText: commands[0] });
    await inspectedCommand.scrollIntoViewIfNeeded();
    await stabilizeTranscriptLayout(page, list, 500);
    const nestedBefore = await list.evaluate((element, rowId) => {
      const target = element.querySelector<HTMLElement>(`[id="${CSS.escape(rowId)}"]`);
      const header = target?.querySelector<HTMLElement>('[data-testid="activity-toggle"]');
      if (!header) throw new Error("Activity header geometry is unavailable");
      return { scrollTop: element.scrollTop, headerTop: header.getBoundingClientRect().top };
    }, row);
    await startRowFrameProbe(list, row);
    await activate(inspectedCommand);
    await expect(chat.getByTestId("tool-execute-command")).toHaveText(commands[0]);
    await activate(chat.getByRole("button", { name: "Show command output" }));
    await expect(chat.getByTestId("tool-execute-output")).toContainText("Toolbar reference");
    await waitForTwoFrames(page);
    const nestedAfter = await list.evaluate((element, rowId) => {
      const target = element.querySelector<HTMLElement>(`[id="${CSS.escape(rowId)}"]`);
      const header = target?.querySelector<HTMLElement>('[data-testid="activity-toggle"]');
      if (!header) throw new Error("Activity header geometry is unavailable");
      return { scrollTop: element.scrollTop, headerTop: header.getBoundingClientRect().top };
    }, row);
    const nestedFrames = await stopRowFrameProbe(page);
    expect(Math.abs(nestedAfter.scrollTop - nestedBefore.scrollTop)).toBeLessThanOrEqual(1);
    expect(Math.abs(nestedAfter.headerTop - nestedBefore.headerTop)).toBeLessThanOrEqual(1);
    expect(nestedFrames.maxDisplacement).toBeLessThanOrEqual(1);
    await writeFile(
      test.info().outputPath("nested-inspection.json"),
      JSON.stringify({ nestedBefore, nestedAfter, frameProbe: nestedFrames }),
    );
    await list.evaluate((element) => {
      element.scrollTop = Math.max(0, element.scrollTop - 200);
    });
    await stabilizeTranscriptLayout(page, list, 500);
    await group.scrollIntoViewIfNeeded();
    await stabilizeTranscriptLayout(page, list, 500);
    await expect(group).toBeInViewport();
    const collapseBefore = await group.boundingBox();
    if (!collapseBefore) throw new Error("Expanded activity header geometry is unavailable");
    await activate(group);
    await expect(group).toHaveAttribute("aria-expanded", "false");
    await waitForTwoFrames(page);
    const collapseAfter = await group.boundingBox();
    if (!collapseAfter) throw new Error("Collapsed activity header geometry is unavailable");
    expect(Math.abs(collapseAfter.y - collapseBefore.y)).toBeLessThanOrEqual(1);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
      true,
    );
  });
}

// @covers AC-UI-COMPACT-ACTIVITY-002.1 AC-UI-COMPACT-ACTIVITY-002.3
function liveActivity(phone: boolean) {
  test("live activity updates the same row and respects manual expansion", async ({
    testPage: page,
    apiClient: api,
    seedData: seed,
    backend,
    prCapture,
  }) => {
    test.setTimeout(90000);
    if (!phone) await page.setViewportSize({ width: 1280, height: 1000 });
    const ws = watchWs(page);
    const start = path.join(backend.tmpDir, randomUUID());
    const secondCall = path.join(backend.tmpDir, randomUUID());
    const baseCalls = path.join(backend.tmpDir, randomUUID());
    const thoughts = path.join(backend.tmpDir, randomUUID());
    const streamedThought = path.join(backend.tmpDir, randomUUID());
    const next = path.join(backend.tmpDir, randomUUID());
    const olderResult = path.join(backend.tmpDir, randomUUID());
    const editFinish = path.join(backend.tmpDir, randomUUID());
    const gap = path.join(backend.tmpDir, randomUUID());
    const finish = path.join(backend.tmpDir, randomUUID());
    const script = [
      'e2e:message("Checking toolbar references")',
      `e2e:await_file(${JSON.stringify(start)})`,
      'e2e:shell_stream({"action":"start","id":"docs","command":"ls docs"})',
      `e2e:await_file(${JSON.stringify(secondCall)})`,
      'e2e:shell_stream({"action":"finish","id":"docs","stdout":"guides","exit_code":0})',
      'e2e:shell_result("ls src","toolbar")',
      `e2e:await_file(${JSON.stringify(baseCalls)})`,
      'e2e:shell_result("git status --short","clean")',
      'e2e:shell_result("rg QuickChat apps/web","matches")',
      'e2e:shell_result("git diff --stat","changed files")',
      'e2e:shell_result("pnpm lint","passed")',
      'e2e:shell_result("pnpm test","passed")',
      `e2e:await_file(${JSON.stringify(thoughts)})`,
      'e2e:thinking("Streaming reasoning starts.\\n")',
      `e2e:await_file(${JSON.stringify(streamedThought)})`,
      'e2e:thinking("Continuation from the same streamed summary.")',
      `e2e:await_file(${JSON.stringify(next)})`,
      'e2e:tool_use("Edit", {"file_path":"README.md"})',
      `e2e:await_file(${JSON.stringify(olderResult)})`,
      `e2e:await_file(${JSON.stringify(editFinish)})`,
      'e2e:tool_result("Updated README.md")',
      `e2e:await_file(${JSON.stringify(gap)})`,
      `e2e:await_file(${JSON.stringify(finish)})`,
      'e2e:message("Both guides checked")',
    ].join("\n");
    const task = await api.createTaskWithAgent(
      seed.workspaceId,
      "Review the toolbar",
      seed.agentProfileId,
      {
        description: script,
        workflow_id: seed.workflowId,
        workflow_step_id: seed.startStepId,
        repository_ids: [seed.repositoryId],
      },
    );
    try {
      await page.goto("/t/" + task.id);
      const session = new SessionPage(page);
      await session.waitForLoad();
      const chat = session.activeChat();
      if (!task.session_id) throw new Error("Missing live activity session");
      const firstCall = ws.waitForEvent("session.message.added", {
        where: (payload) =>
          payload.session_id === task.session_id && payload.type === "tool_execute",
      });
      await writeFile(start, "start first call");
      const { event: firstCallEvent, messageId: firstMessageId } = await requireMessageId(
        firstCall,
        "Missing the first live shell call event",
        "First shell call has no message ID",
      );
      expect(firstCallEvent.payload.content).toBe("ls docs");
      const group = chat.getByTestId("activity-toggle");
      await expect(group).toHaveAttribute("aria-expanded", "false");
      const initial = await group.elementHandle();
      const { prefix } = await verifyLiveHeaderStates(group, phone, page, prCapture);
      await expect(workingRow(chat)).toHaveCount(0);
      // @covers AC-UI-COMPACT-ACTIVITY-004.6
      await expectTimerBesideAction(group, prefix + "-timer");
      await expectFullRowToggles(group, phone);
      const elapsedDuringCall = await runningElapsedSeconds(activityHeaderRow(group));
      await activateAtViewport(group, phone, "Enter");
      await expect(chat.getByTestId("tool-execute-command")).toHaveText("ls docs");
      await checkHeaderAlignment(group, prefix + "-open");
      await activateAtViewport(group, phone, "Enter");
      await writeFile(secondCall, "finish first command");
      await expectWorkingInHeader(chat, group, 2);
      expect(await group.evaluate((node, original) => node === original, initial)).toBe(true);
      expect(await runningElapsedSeconds(activityHeaderRow(group))).toBeGreaterThanOrEqual(
        elapsedDuringCall,
      );
      await prCapture.screenshot(prefix + "-between-calls", {
        locator: chat,
        caption: "The same row shows Working and elapsed time between calls",
      });
      await checkHeaderAlignment(group, prefix + "-between-calls");
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
        true,
      );
      await activateAtViewport(group, phone, "Enter");
      await expect(chat.getByTestId("activity-command")).toHaveCount(2);
      await writeFile(baseCalls, "start remaining calls");
      await expect(chat.getByTestId("activity-command")).toHaveCount(7);
      await expectWorkingInHeader(chat, group, 7);
      expect(await group.evaluate((node, original) => node === original, initial)).toBe(true);
      await activateAtViewport(group, phone);
      await expect(group).toHaveAttribute("aria-expanded", "false");
      await expectWorkingInHeader(chat, group, 7);
      await prCapture.screenshot(phone ? "phone-latest" : "desktop-latest", {
        locator: chat,
        caption: "Collapsed tools show Working between calls",
      });
      const thoughtSequence = ws.waitForEvent("session.message.added", {
        where: (payload) => payload.session_id === task.session_id && payload.type === "thinking",
      });
      await writeFile(thoughts, "start thoughts");
      const { messageId: streamedThoughtId } = await requireMessageId(
        thoughtSequence,
        "Missing live Thinking activity",
        "The streamed Thinking summary has no message ID",
      );
      await writeFile(streamedThought, "continue the same stream");
      await expect
        .poll(async () => {
          const listed = await api.listSessionMessages(task.session_id!);
          return listed.messages
            .filter((item) => item.type === "thinking")
            .filter((item) => {
              const content = String(item.metadata?.thinking ?? item.content ?? "");
              return (
                content.includes("Streaming reasoning starts.") &&
                content.includes("Continuation from the same streamed summary.")
              );
            })
            .map((item) => item.id);
        })
        .toEqual([streamedThoughtId]);
      await expect(group.getByTestId("activity-description")).toHaveText(
        "Streaming reasoning starts.",
      );
      const summaries = Array.from({ length: 10 }, (_, index) =>
        index === 9
          ? "Summary 10: current reasoning remains available while retained terminal records finish."
          : `Summary ${index + 1}: current reasoning`,
      );
      const summaryIds = new Set<string>();
      for (const summary of summaries) {
        const added = ws.waitForEvent("session.message.added", {
          where: (payload) =>
            payload.session_id === task.session_id &&
            payload.type === "thinking" &&
            payload.content === summary,
        });
        await api.seedSessionMessage(task.session_id, { type: "thinking", content: summary });
        const { messageId } = await requireMessageId(
          added,
          `Missing distinct Thinking summary: ${summary}`,
          `Thinking summary has no message ID: ${summary}`,
        );
        summaryIds.add(messageId);
      }
      expect(summaryIds.size).toBe(summaries.length);
      const latestSummary =
        "Summary 10: current reasoning remains available while retained terminal records finish.";
      const currentSummary = group.getByTestId("activity-description");
      await expect(currentSummary).toHaveText(latestSummary);
      await expect(currentSummary).toHaveAttribute("title", latestSummary);
      const collapsedTextMetrics = await currentSummary.evaluate((element) => ({
        text: element.textContent,
        textOverflow: getComputedStyle(element).textOverflow,
        clientWidth: element.clientWidth,
        scrollWidth: element.scrollWidth,
      }));
      expect(collapsedTextMetrics.text).toBe(latestSummary);
      expect(collapsedTextMetrics.textOverflow).toBe("ellipsis");
      await expectTimerBesideAction(group, prefix + "-timer-long");
      if (phone)
        expect(collapsedTextMetrics.scrollWidth).toBeGreaterThan(collapsedTextMetrics.clientWidth);
      await expect(group).toHaveAttribute("aria-expanded", "false");
      await expect(group.getByTestId("activity-operation-count")).toHaveText("7");
      await expect(workingRow(chat)).toHaveCount(0);
      const surface = phone ? "phone" : "desktop";
      await prCapture.screenshot(`${surface}-thinking-collapsed`, {
        caption: "The collapsed activity header starts with the latest distinct Thinking summary",
      });
      const spinner = group.locator(".spinner-grid");
      await expect(spinner).toBeVisible();
      await page.emulateMedia({ reducedMotion: "no-preference" });
      await waitForTwoFrames(page);
      const normalMotion = await spinner
        .locator(".spinner-grid-cube")
        .evaluateAll((cubes) =>
          cubes.map((cube) =>
            cube.getAnimations().some((animation) => animation.playState === "running"),
          ),
        );
      expect(normalMotion).toHaveLength(9);
      expect(normalMotion.every(Boolean)).toBe(true);
      await page.emulateMedia({ reducedMotion: "reduce" });
      await waitForTwoFrames(page);
      const reducedMotion = await spinner
        .locator(".spinner-grid-cube")
        .evaluateAll((cubes) =>
          cubes.map((cube) =>
            cube.getAnimations().some((animation) => animation.playState === "running"),
          ),
        );
      expect(reducedMotion).toEqual(Array(9).fill(false));
      await page.emulateMedia({ reducedMotion: "no-preference" });
      await waitForTwoFrames(page);
      expect(await group.evaluate((node, original) => node === original, initial)).toBe(true);
      await activateAtViewport(group, phone);
      await expect(group).toHaveAttribute("aria-expanded", "true");
      await expect(currentSummary).toHaveText(latestSummary);
      await expect(workingRow(chat)).toHaveCount(0);
      const originalViewport = page.viewportSize();
      if (!originalViewport) throw new Error("Thinking summary viewport is unavailable");
      if (phone) {
        await page.setViewportSize({ ...originalViewport, height: 1200 });
        await waitForTwoFrames(page);
      }
      await expect(currentSummary).toBeInViewport();
      const expandedHeaderGeometry = await currentSummary.evaluate((element) => {
        const box = element.getBoundingClientRect();
        return {
          text: element.textContent,
          textOverflow: getComputedStyle(element).textOverflow,
          x: box.x,
          y: box.y,
          width: box.width,
          height: box.height,
          scrollWidth: element.scrollWidth,
          clientWidth: element.clientWidth,
          viewportWidth: window.innerWidth,
          viewportHeight: window.innerHeight,
        };
      });
      expect(expandedHeaderGeometry.text).toBe(latestSummary);
      expect(expandedHeaderGeometry.textOverflow).toBe("ellipsis");
      expect(expandedHeaderGeometry.y).toBeGreaterThanOrEqual(0);
      expect(expandedHeaderGeometry.y + expandedHeaderGeometry.height).toBeLessThanOrEqual(
        expandedHeaderGeometry.viewportHeight,
      );
      if (phone) {
        expect(expandedHeaderGeometry.scrollWidth).toBeGreaterThan(
          expandedHeaderGeometry.clientWidth,
        );
      }
      await writeFile(
        test.info().outputPath("thinking-header-geometry.json"),
        JSON.stringify(expandedHeaderGeometry),
      );
      await prCapture.screenshot(`${surface}-thinking-expanded`, {
        caption: "The expanded activity header keeps the latest distinct Thinking summary",
      });
      if (phone) {
        await page.setViewportSize(originalViewport);
        await waitForTwoFrames(page);
      }
      const editStarted = ws.waitForEvent("session.message.added", {
        where: (payload) => payload.session_id === task.session_id && payload.type === "tool_call",
      });
      await writeFile(next, "next");
      const editStartEvent = await editStarted.catch((cause: unknown) => {
        throw new Error("Missing live Edit tool activity", { cause });
      });
      expect(editStartEvent.payload.content).toBe("Edit");
      const editMessageId = editStartEvent.payload.message_id;
      await expect(group).toContainText("8");
      await expect(group).toContainText("Edit");
      await expect(group.locator(".spinner-grid")).toBeVisible();
      expect(await group.evaluate((node, original) => node === original, initial)).toBe(true);
      await expect(group).toHaveAttribute("aria-expanded", "true");
      await prCapture.screenshot(`${surface}-editing`, {
        caption: "The same activity row identifies the active edit",
      });
      const listed = await api.listSessionMessages(task.session_id);
      const olderMessage = listed.messages.find((message) => message.id === firstMessageId);
      if (!olderMessage) throw new Error("Missing first shell call history row");
      await api.updateSessionMessage(firstMessageId, {
        metadata: {
          ...olderMessage.metadata,
          status: "complete",
          normalized: {
            shell_exec: {
              command: "ls docs",
              work_dir: "/workspace",
              output: { exit_code: 7, stdout: "guide check failed", stderr: "" },
            },
          },
        },
      });
      await writeFile(olderResult, "complete older command");
      await expect(group).toContainText("Edit");
      await expect(group).toContainText("8");
      await expect(group).not.toContainText("1 failed");
      await expect(chat.getByTestId("tool-execute-exit-code")).toHaveText("Exit code 7");
      const editCompleted = ws.waitForEvent("session.message.updated", {
        where: (payload) =>
          payload.session_id === task.session_id && payload.message_id === editMessageId,
      });
      await writeFile(editFinish, "complete edit");
      await editCompleted;
      await writeFile(gap, "hold completed calls");
      await expectWorkingInHeader(chat, group, 8);
      const elapsedBeforeReconnect = await runningElapsedSeconds(activityHeaderRow(group));
      await prCapture.screenshot(`${surface}-gap`, {
        caption: "Working and elapsed time remain visible during a quiet interval",
      });

      await page.reload();
      const reconnectedSession = new SessionPage(page);
      await reconnectedSession.waitForLoad();
      const reconnectedChat = reconnectedSession.activeChat();
      const reconnectedGroup = reconnectedChat.getByTestId("activity-toggle");
      await expectWorkingInHeader(reconnectedChat, reconnectedGroup, 8);
      await expect(reconnectedGroup).not.toContainText("1 failed");
      expect(
        await runningElapsedSeconds(activityHeaderRow(reconnectedGroup)),
      ).toBeGreaterThanOrEqual(elapsedBeforeReconnect);
      await prCapture.screenshot(`${surface}-reconnected`, {
        caption: "Reconnect retains the gap status and elapsed time",
      });
      await activateAtViewport(reconnectedGroup, phone);
      await expect(reconnectedChat.getByTestId("activity-command")).toHaveCount(7);
      await expect(reconnectedChat.getByTestId("tool-execute-exit-code")).toHaveText("Exit code 7");
      await activateAtViewport(reconnectedGroup, phone, "Enter");
      const completed = ws.waitForEvent("session.turn.completed", {
        where: (payload) => payload.session_id === task.session_id,
      });
      await writeFile(finish, "done");
      await completed;
      await expect(reconnectedChat.getByText("Both guides checked", { exact: true })).toBeVisible();
      await expect(reconnectedGroup).toHaveAttribute("aria-expanded", "false");
      await expect(reconnectedGroup).toContainText("8 tool calls");
      await expect(reconnectedGroup).not.toContainText("Edit");

      const idleSession = await api.seedTaskSession(task.id, {
        state: "IDLE",
        sessionId: `compact-activity-idle-${task.id}`,
        agentProfileId: seed.agentProfileId,
        repositoryId: seed.repositoryId,
      });
      await api.seedSessionMessage(idleSession.session_id, {
        type: "message",
        content: "The new session has no tool activity.",
      });
      const idleTab = phone
        ? page.getByTestId(`mobile-session-row-${idleSession.session_id}`)
        : reconnectedSession.sessionTabBySessionId(idleSession.session_id);
      if (phone) await openPhoneTaskContext(page);
      await expect(idleTab).toBeVisible({ timeout: 15_000 });
      await activateAtViewport(idleTab, phone);
      await waitForStableActiveSession(page, idleSession.session_id);
      const idleChat = page.locator(
        `[data-testid="session-chat"][data-session-id="${idleSession.session_id}"]:visible`,
      );
      await expect(idleChat).toBeVisible();
      await expect(
        idleChat.getByText("The new session has no tool activity.", { exact: true }),
      ).toBeVisible();
      await expect(idleChat.getByTestId("activity-toggle")).toHaveCount(0);
      await expect(workingRow(idleChat)).toHaveCount(0);
    } finally {
      await Promise.all([
        writeFile(start, "start first call"),
        writeFile(secondCall, "finish first command"),
        writeFile(baseCalls, "start remaining calls"),
        writeFile(thoughts, "start thoughts"),
        writeFile(next, "next"),
        writeFile(olderResult, "complete older command"),
        writeFile(editFinish, "complete edit"),
        writeFile(gap, "release gap"),
        writeFile(finish, "done"),
      ]);
    }
  });

  test("keeps a running foreground group as the live owner when later prose follows", async ({
    testPage: page,
    apiClient: api,
    seedData: seed,
    backend,
    prCapture,
  }) => {
    test.setTimeout(60_000);
    const start = path.join(backend.tmpDir, randomUUID());
    const finish = path.join(backend.tmpDir, randomUUID());
    const release = path.join(backend.tmpDir, randomUUID());
    const task = await api.createTaskWithAgent(
      seed.workspaceId,
      "Keep the active command status",
      seed.agentProfileId,
      {
        description: [
          'e2e:message("Waiting for the command.")',
          `e2e:await_file(${JSON.stringify(start)})`,
          'e2e:shell_stream({"action":"start","id":"docs","command":"ls docs"})',
          `e2e:await_file(${JSON.stringify(finish)})`,
          'e2e:shell_stream({"action":"finish","id":"docs","stdout":"guides","exit_code":0})',
          `e2e:await_file(${JSON.stringify(release)})`,
        ].join("\n"),
        workflow_id: seed.workflowId,
        workflow_step_id: seed.startStepId,
        repository_ids: [seed.repositoryId],
      },
    );
    try {
      await page.goto("/t/" + task.id);
      const session = new SessionPage(page);
      await session.waitForLoad();
      const chat = session.activeChat();
      if (!task.session_id) throw new Error("Missing live activity session");
      await expect(chat.getByText("Waiting for the command.", { exact: true })).toBeVisible();

      const group = chat.getByTestId("activity-toggle");
      await writeFile(start, "start command");
      await expect(group).toHaveCount(1);
      await expect(group.getByTestId("activity-description")).toHaveText("Running command");

      const laterProse = "The agent added prose while the command remains active.";
      await api.seedSessionMessage(task.session_id, { type: "message", content: laterProse });
      await expect(chat.getByText(laterProse, { exact: true })).toBeVisible();
      await expect(group.locator("[data-testid=activity-active-indicator]")).toHaveAttribute(
        "aria-hidden",
        "true",
      );
      await expect(group).toHaveAccessibleName("Activity");
      await expect(group).toHaveAccessibleDescription("Running command");
      await expect(activityHeaderRow(group).getByTestId("activity-live-status")).toHaveText(
        "Running command",
      );
      await expect(activityHeaderRow(group).getByRole("timer", { name: "duration" })).toHaveText(
        /\d+s/,
      );
      await expect(workingRow(chat)).toHaveCount(0);
      const surface = phone ? "phone" : "desktop";
      await prCapture.screenshot(`${surface}-running-before-prose`, {
        locator: chat,
        caption: "A running group keeps the sole live cue before newer prose",
      });

      await writeFile(finish, "finish command");
      await expect(group.getByTestId("activity-active-indicator")).toHaveCount(0);
      const working = workingRow(chat);
      await expect(working).toBeVisible();
      await expect(working.getByTestId("turn-elapsed-time")).toHaveText(/\d+s/);
    } finally {
      await Promise.all([
        writeFile(start, "start command"),
        writeFile(finish, "finish command"),
        writeFile(release, "release"),
      ]);
    }
  });

  test("the live status moves between the tool row and its own row at prose", async ({
    testPage: page,
    apiClient: api,
    seedData: seed,
    backend,
    prCapture,
  }) => {
    test.setTimeout(60_000);
    const start = path.join(backend.tmpDir, randomUUID());
    const release = path.join(backend.tmpDir, randomUUID());
    const task = await api.createTaskWithAgent(
      seed.workspaceId,
      "Check Thinking status",
      seed.agentProfileId,
      {
        description: [
          'e2e:message("Waiting for activity")',
          `e2e:await_file(${JSON.stringify(start)})`,
          'e2e:shell_result("ls docs","guides")',
          `e2e:await_file(${JSON.stringify(release)})`,
        ].join("\n"),
        workflow_id: seed.workflowId,
        workflow_step_id: seed.startStepId,
        repository_ids: [seed.repositoryId],
      },
    );
    try {
      await page.goto("/t/" + task.id);
      const session = new SessionPage(page);
      await session.waitForLoad();
      const chat = session.activeChat();
      if (!task.session_id) throw new Error("Missing live activity session");
      await expect(chat.getByText("Waiting for activity", { exact: true })).toBeVisible();
      const working = workingRow(chat);
      await expect(working).toBeVisible();

      await writeFile(start, "start tool");
      const group = chat.getByTestId("activity-toggle");
      await expectWorkingInHeader(chat, group, 1);

      const thinkingText = "Reviewing the completed tool result";
      await api.seedSessionMessage(task.session_id, { type: "thinking", content: thinkingText });
      await expect(group).toContainText(thinkingText);
      await expect(group.locator(".spinner-grid")).toBeVisible();
      await expect(working).toHaveCount(0);

      await activateAtViewport(group, phone);
      await expect(group).toHaveAttribute("aria-expanded", "true");
      await expect(group.locator(".spinner-grid")).toBeVisible();
      await expect(working).toHaveCount(0);

      const laterProse = "The completed tool result is ready for the next step.";
      await api.seedSessionMessage(task.session_id, { type: "message", content: laterProse });
      await expect(chat.getByText(laterProse, { exact: true })).toBeVisible();
      await expect(group.locator(".spinner-grid")).toHaveCount(0);
      await expect(group.getByTestId("turn-elapsed-time")).toHaveCount(0);
      await expect(working).toBeVisible();
      await expect(working.getByTestId("turn-elapsed-time")).toHaveText(/\d+s/);
      const surface = phone ? "phone" : "desktop";
      await working.scrollIntoViewIfNeeded();
      await expect(working).toBeInViewport();
      await prCapture.screenshot(`${surface}-after-message`, {
        locator: chat,
        caption: "A newer message moves Working to its own row",
      });

      // Replay a long interval through the same message update as live chat.
      await page.evaluate((sid) => {
        const store = (window as Window & { __KANDEV_E2E_STORE__: { getState(): AppState } })
          .__KANDEV_E2E_STORE__;
        const state = store.getState();
        const messages = state.messages.bySession[sid];
        const first = messages.find((m) => m.type === "tool_execute")!;
        const last = messages.findLast((m) => m.type === "thinking")!;
        state.updateMessage({
          ...last,
          updated_at: new Date(Date.parse(first.created_at) + 1737000).toISOString(),
        });
      }, task.session_id);
      await expect(group.getByTestId("activity-description")).toHaveText("Ran 1 command · 28m 57s");
      await prCapture.screenshot(`${surface}-command-summary`, {
        locator: group,
        caption: `${phone ? "Phone" : "Desktop"} readable command duration`,
      });
      await checkHeaderAlignment(group, `${surface}-settled`);
    } finally {
      await writeFile(start, "start tool");
      await writeFile(release, "release");
    }
  });

  test("clears the live indicator when the reader interrupts a quiet turn", async ({
    testPage: page,
    apiClient: api,
    seedData: seed,
    backend,
  }) => {
    test.setTimeout(90_000);
    const release = path.join(backend.tmpDir, randomUUID());
    const task = await api.createTaskWithAgent(
      seed.workspaceId,
      "Interrupt compact activity",
      seed.agentProfileId,
      {
        description: [
          'e2e:message("Activity can be interrupted.")',
          'e2e:shell_result("ls docs","guides")',
          `e2e:await_file(${JSON.stringify(release)})`,
        ].join("\n"),
        workflow_id: seed.workflowId,
        workflow_step_id: seed.startStepId,
        repository_ids: [seed.repositoryId],
      },
    );
    try {
      await page.goto("/t/" + task.id);
      const session = new SessionPage(page);
      await session.waitForLoad();
      const chat = session.activeChat();
      const group = chat.getByTestId("activity-toggle");
      await expect(chat.getByText("Activity can be interrupted.", { exact: true })).toBeVisible();
      await expectWorkingInHeader(chat, group, 1);
      const cancel = chat.getByTestId("cancel-agent-button");
      await expect(cancel).toBeVisible();
      if (phone) expect((await cancel.boundingBox())!.height).toBeGreaterThanOrEqual(44);
      await (phone ? cancel.tap() : cancel.click());
      await session.waitForChatIdle({ timeout: 30_000 });
      await expect(group.locator(".spinner-grid")).toHaveCount(0);
      await expect(workingRow(chat)).toHaveCount(0);
      await expect(group).toContainText("Ran 1 command");
    } finally {
      await writeFile(release, "release");
    }
  });
}
