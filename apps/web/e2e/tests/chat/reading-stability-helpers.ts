import { writeFile } from "node:fs/promises";
import { type Locator, type Page, expect, test } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import type { WsWatcher } from "../../helpers/causal-waits";
import { waitForSessionDone } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

export const HOLD_ROW_STEP_MARKER = "HOLD-HISTORY-STEP-27";
const INITIAL_HISTORY_TARGET = 99;

export async function waitForTranscriptOverflow(list: Locator, minimum = 200) {
  await expect
    .poll(() => list.evaluate((element) => element.scrollHeight - element.clientHeight), {
      timeout: 15_000,
      message: "Waiting for chat to overflow",
    })
    .toBeGreaterThan(minimum);
}

export async function waitForTranscriptEnd(list: Locator, tolerance = 3) {
  await expect
    .poll(
      () =>
        list.evaluate((element) => element.scrollHeight - element.scrollTop - element.clientHeight),
      { timeout: 10_000, message: "Waiting for transcript bottom" },
    )
    .toBeLessThan(tolerance);
}

function escapeRegExp(value: string) {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

export function agentReply(chat: Locator, text: string) {
  return chat
    .locator("[data-agent-message-body]")
    .filter({ hasText: new RegExp(escapeRegExp(text)) });
}

export async function waitForAgentReply(chat: Locator, text: string, timeout = 15_000) {
  const replies = agentReply(chat, text);
  await expect(replies).toHaveCount(1, { timeout });
  await expect(replies).toBeVisible({ timeout });
}

export function waitForChatMessageAdded(
  ws: WsWatcher,
  sessionId: string,
  authorType: "user" | "agent",
  marker: string,
  exact = false,
) {
  return ws.waitForEvent("session.message.added", {
    where: (payload) =>
      payload.session_id === sessionId &&
      payload.author_type === authorType &&
      typeof payload.content === "string" &&
      (exact ? payload.content === marker : payload.content.includes(marker)),
  });
}

export async function waitForTwoFrames(page: Page) {
  await page.evaluate(
    () =>
      new Promise<void>((resolve) => {
        requestAnimationFrame(() => requestAnimationFrame(() => resolve()));
      }),
  );
}

export async function stabilizeTranscriptLayout(page: Page, list: Locator, quietWindowMs = 0) {
  await list.evaluate(async (element, quietWindowMs) => {
    const read = () => {
      const bounds = element.getBoundingClientRect();
      const responses = element.querySelectorAll<HTMLElement>(
        "[data-agent-message-body][data-message-id]",
      );
      const response = responses[responses.length - 1];
      const responseBounds = response?.getBoundingClientRect();
      return [
        element.scrollTop,
        element.scrollHeight,
        element.clientHeight,
        bounds.top,
        bounds.bottom,
        responseBounds?.top,
        responseBounds?.bottom,
      ]
        .map((value) => (typeof value === "number" ? value.toFixed(2) : ""))
        .join(":");
    };
    let previous = read();
    const startedAt = performance.now();
    let lastChangeAt = startedAt;
    let stableFrames = 0;
    for (let frame = 0; frame < 120; frame += 1) {
      await new Promise<void>((resolve) => requestAnimationFrame(() => resolve()));
      const now = performance.now();
      const current = read();
      if (current === previous) {
        stableFrames += 1;
      } else {
        stableFrames = 0;
        lastChangeAt = now;
      }
      previous = current;
      if (
        stableFrames >= 3 &&
        now - startedAt >= quietWindowMs &&
        now - lastChangeAt >= quietWindowMs
      ) {
        return;
      }
    }
  }, quietWindowMs);
  await waitForTwoFrames(page);
}

export async function touchDrag(
  page: Page,
  start: { x: number; y: number },
  end: { x: number; y: number },
  steps = 4,
) {
  const client = await page.context().newCDPSession(page);
  try {
    await client.send("Input.dispatchTouchEvent", {
      type: "touchStart",
      touchPoints: [start],
    });
    for (let step = 1; step <= steps; step += 1) {
      const ratio = step / steps;
      await client.send("Input.dispatchTouchEvent", {
        type: "touchMove",
        touchPoints: [
          {
            x: start.x + (end.x - start.x) * ratio,
            y: start.y + (end.y - start.y) * ratio,
          },
        ],
      });
    }
    await client.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
  } finally {
    await client.detach();
  }
}

export function buildHeldTurnScript(releaseFile: string) {
  const lines = ['e2e:message("HOLD-ROW-START")', `e2e:await_file(${JSON.stringify(releaseFile)})`];
  for (let index = 1; index <= 24; index += 1) {
    const content =
      index === 8
        ? "```ts\nconst heldRow = true;\n```"
        : `HOLD-LIVE-${index} streamed output lorem ipsum dolor sit amet consectetur adipiscing elit.`;
    lines.push(`e2e:message(${JSON.stringify(content)})`);
  }
  lines.push(
    'e2e:tool_use("Terminal", {"command":"echo hold-row"})',
    'e2e:tool_result("hold-row tool output")',
    'e2e:message("HOLD-ROW-REPLY")',
  );
  return lines.join("\n");
}

export async function seedPreparedHistoryTask(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
): Promise<{
  session: SessionPage;
  chat: ReturnType<SessionPage["activeChat"]>;
  list: Locator;
  sessionId: string;
  taskId: string;
}> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");
  const sessionId = task.session_id;
  await waitForSessionDone(apiClient, task.id, sessionId, "prepared history task should finish");
  const initial = await apiClient.listSessionMessages(sessionId);
  const needed = Math.max(1, INITIAL_HISTORY_TARGET - initial.messages.length);
  for (let index = 1; index <= needed; index += 1) {
    const marker = index === 27 ? HOLD_ROW_STEP_MARKER : `HOLD-HISTORY-ROW-${index}`;
    await apiClient.seedSessionMessage(sessionId, {
      type: "message",
      content: `${marker} history row ${index} for reading stability.  \nThis note is part of the earlier conversation.`,
    });
  }
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  const chat = session.activeChat();
  const list = chat.locator(".chat-message-list");
  await waitForTranscriptOverflow(list);
  // The first window is bounded; the preparation row anchors once the start is loaded.
  await expect(async () => {
    await list.evaluate((element) => {
      element.scrollTop = 0;
      element.dispatchEvent(new Event("scroll", { bubbles: true }));
    });
    await expect(chat.locator("[id^='msg-prepare-progress-']")).toHaveCount(1, {
      timeout: 1_000,
    });
  }).toPass({ timeout: 45_000 });
  await list.evaluate((element) => {
    element.scrollTop = element.scrollHeight;
    element.dispatchEvent(new Event("scroll", { bubbles: true }));
  });
  return { session, chat, list, sessionId, taskId: task.id };
}

export async function expandPreparationStatus(chat: Locator, list: Locator) {
  await list.evaluate((element) => {
    element.scrollTop = 0;
  });
  const panel = chat.getByTestId("prepare-progress-panel");
  await expect(panel).toBeVisible({ timeout: 15_000 });
  const expand = panel.getByRole("button", { name: /preparation details/i });
  if ((await expand.count()) > 0 && (await expand.isVisible())) {
    await expand.click();
    await expect(panel).toHaveAttribute("data-expanded", "true");
  }
  return panel;
}

export async function startRowFrameProbe(list: Locator, rowId: string) {
  await list.evaluate((element, targetId) => {
    const row = element.querySelector<HTMLElement>(`[id="${CSS.escape(targetId)}"]`);
    if (!row) throw new Error(`Row ${targetId} is not rendered`);
    const probe = {
      samples: [row.getBoundingClientRect().top],
      running: true,
    };
    const tick = () => {
      probe.samples.push(row.getBoundingClientRect().top);
      if (probe.running) requestAnimationFrame(tick);
    };
    requestAnimationFrame(tick);
    (
      window as unknown as {
        __rowFrameProbe?: typeof probe;
      }
    ).__rowFrameProbe = probe;
  }, rowId);
}

export async function stopRowFrameProbe(page: Page) {
  await waitForTwoFrames(page);
  return page.evaluate(() => {
    const probe = (
      window as unknown as {
        __rowFrameProbe?: { samples: number[]; running: boolean };
      }
    ).__rowFrameProbe;
    if (!probe) throw new Error("Row frame probe was not started");
    probe.running = false;
    const first = probe.samples[0] ?? 0;
    const maxDisplacement = probe.samples.reduce(
      (maximum, top) => Math.max(maximum, Math.abs(top - first)),
      0,
    );
    return {
      samples: probe.samples,
      sampleCount: probe.samples.length,
      first,
      final: probe.samples[probe.samples.length - 1] ?? 0,
      maxDisplacement,
    };
  });
}

export async function seedNestedToolOutputTask(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
): Promise<{
  session: SessionPage;
  chat: ReturnType<SessionPage["activeChat"]>;
  list: Locator;
  sessionId: string;
}> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");
  const sessionId = task.session_id;
  await waitForSessionDone(apiClient, task.id, sessionId, "nested tool output task should finish");
  await apiClient.seedAgentMessages(sessionId, 30, "NESTED-TOOL-HISTORY");
  const stdout = Array.from(
    { length: 40 },
    (_, index) =>
      `nested-output-line-${index + 1} lorem ipsum dolor sit amet consectetur adipiscing elit`,
  ).join("\n");
  await apiClient.seedSessionMessage(sessionId, {
    type: "tool_execute",
    content: "printf nested-output",
    metadata: {
      status: "complete",
      tool_call_id: "tool-nested-scroll-output",
      normalized: {
        shell_exec: {
          command: "printf nested-output",
          work_dir: "/workspace",
          output: { exit_code: 0, stdout },
        },
      },
    },
  });
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  const chat = session.activeChat();
  const list = chat.locator(".chat-message-list");
  await waitForTranscriptOverflow(list);
  await waitForTranscriptEnd(list);
  return { session, chat, list, sessionId };
}

export function multilineHeldPrompt(releaseFile: string, lineCount: number, marker: string) {
  const lines = [
    `e2e:await_file(${JSON.stringify(releaseFile)})`,
    `e2e:message(${JSON.stringify(marker)})`,
  ];
  for (let index = 3; index <= lineCount; index += 1) {
    lines.push(
      index === lineCount
        ? `${marker.toLowerCase()}-last-line`
        : `${marker.toLowerCase()}-line-${index} content`,
    );
  }
  return lines.join("\n");
}

export async function promptRowGeometry(list: Locator, promptMarker: string, lastLineText: string) {
  return list.evaluate(
    (element, { marker, lastLine }) => {
      const rows = Array.from(element.querySelectorAll<HTMLElement>("[id^='msg-']"));
      const row = rows.find((candidate) => candidate.textContent?.includes(marker));
      if (!row) throw new Error(`Prompt row ${marker} was not rendered`);
      const listRect = element.getBoundingClientRect();
      const rowRect = row.getBoundingClientRect();
      const walker = document.createTreeWalker(row, NodeFilter.SHOW_TEXT);
      let matchNode: Text | null = null;
      let matchIndex = -1;
      for (let node = walker.nextNode(); node; node = walker.nextNode()) {
        const index = node.textContent?.indexOf(lastLine) ?? -1;
        if (index >= 0) {
          matchNode = node as Text;
          matchIndex = index;
          break;
        }
      }
      let lastRect: DOMRect | null = null;
      if (matchNode) {
        const range = document.createRange();
        range.setStart(matchNode, matchIndex);
        range.setEnd(matchNode, matchIndex + lastLine.length);
        lastRect = range.getBoundingClientRect();
      }
      return {
        listTop: listRect.top,
        listBottom: listRect.bottom,
        listHeight: listRect.height,
        rowTop: rowRect.top,
        rowBottom: rowRect.bottom,
        rowHeight: rowRect.height,
        lastLineTop: lastRect?.top ?? null,
        lastLineBottom: lastRect?.bottom ?? null,
        gap: element.scrollHeight - element.scrollTop - element.clientHeight,
        scrollTop: element.scrollTop,
      };
    },
    { marker: promptMarker, lastLine: lastLineText },
  );
}

async function seedThinkingTask(page: Page, api: ApiClient, seed: SeedData) {
  const task = await api.createTaskWithAgent(
    seed.workspaceId,
    "Thinking position",
    seed.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
      repository_ids: [seed.repositoryId],
    },
  );
  const id = task.session_id;
  if (!id) throw new Error("Missing session");
  await waitForSessionDone(api, task.id, id, "Thinking session should finish");
  await api.seedAgentMessages(id, 30, "History");
  const steps = Array.from({ length: 40 }, (_, i) => "Reasoning step " + (i + 1));
  steps[1] = [
    "```ts",
    "function verify() {",
    '  return "' + "x".repeat(150) + '";',
    "}",
    "```",
  ].join("\n");
  const content = steps.join("\n\n");
  await api.seedSessionMessage(id, { type: "thinking", content });
  await api.seedSessionMessage(id, { type: "message", content: "Short reply" });
  await page.goto("/t/" + task.id);
  const session = new SessionPage(page);
  await session.waitForLoad();
  const chat = session.activeChat();
  const list = chat.locator(".chat-message-list");
  const append = async (text: string) => {
    await api.seedSessionMessage(id, { type: "message", content: text });
    await expect(chat.getByText(text, { exact: true })).toBeVisible();
  };
  return { chat, list, session, append };
}

async function expandWithCode(
  chat: Locator,
  header: Locator,
  activate: (target: Locator) => Promise<void>,
) {
  const probe = await header.evaluateHandle((element) => {
    const row = element.closest('[id^="msg-"]')!;
    const positions: number[] = [];
    let sawPlainCode = false;
    const sample = () => {
      const after = Array.from(row.querySelectorAll("p")).find(
        (p) => p.textContent === "Reasoning step 3",
      );
      if (!after) return;
      if (!row.querySelector("pre.shiki")) sawPlainCode = true;
      positions.push(after.getBoundingClientRect().top);
    };
    const observer = new MutationObserver(sample);
    observer.observe(row, { childList: true, subtree: true });
    return { observer, positions, sample, sawPlainCode: () => sawPlainCode };
  });
  await activate(header);
  await expect(chat.locator("pre.shiki .line").first()).toBeVisible();
  const { positions, sawPlainCode } = await probe.evaluate(async (state) => {
    await document.fonts.ready;
    state.observer.disconnect();
    state.sample();
    return { positions: state.positions, sawPlainCode: state.sawPlainCode() };
  });
  await probe.dispose();
  expect(sawPlainCode).toBe(true);
  expect(
    Math.max(...positions) - Math.min(...positions),
    JSON.stringify(positions),
  ).toBeLessThanOrEqual(1);
}

export async function checkThinkingPosition(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  mobile: boolean,
  mode: "animated" | "instant" | "reduced",
) {
  await page.emulateMedia({ reducedMotion: mode === "reduced" ? "reduce" : "no-preference" });
  if (mode === "instant") {
    await page.addInitScript(() => localStorage.setItem("kandev.settings.chatAnimations", "false"));
  }
  const { chat, list, session, append } = await seedThinkingTask(page, api, seed);
  const header = chat.getByTestId("thinking-message-preview");
  const toggle = session.chatStatusBar().getByTestId("auto-scroll-toggle-button");
  const latest = chat.getByTestId("jump-to-latest-button");
  const activate = (target: Locator) => (mobile ? target.tap() : target.click());
  await expect(header).toHaveCount(1);
  await waitForTranscriptOverflow(list);
  await waitForTranscriptEnd(list);
  await stabilizeTranscriptLayout(page, list);
  const capture = async (name: string) => {
    if (mode === "animated") await page.screenshot({ path: test.info().outputPath(name + ".png") });
  };
  const checkFrames = async (name: string) => {
    await stabilizeTranscriptLayout(page, list);
    const frames = await stopRowFrameProbe(page);
    await writeFile(test.info().outputPath(name + "-frames.json"), JSON.stringify(frames));
    expect(frames.maxDisplacement, JSON.stringify(frames)).toBeLessThanOrEqual(1);
  };
  const row = await header.evaluate((el) => el.closest('[id^="msg-"]')!.id);
  await startRowFrameProbe(list, row);
  await expandWithCode(chat, header, activate);
  await expect(chat.getByText("Reasoning step 40", { exact: true })).toBeVisible();
  await checkFrames("expand");
  await capture("expanded");
  await startRowFrameProbe(list, row);
  await activate(toggle);
  await expect(toggle).toHaveAttribute("aria-pressed", "false");
  await activate(toggle);
  await expect(toggle).toHaveAttribute("aria-pressed", "true");
  await checkFrames("toggle");
  await startRowFrameProbe(list, row);
  await activate(header);
  await checkFrames("collapse");
  await waitForTranscriptEnd(list);
  await capture("collapsed");
  await append("Follow after collapse");
  await waitForTranscriptEnd(list);
  await stabilizeTranscriptLayout(page, list);
  await startRowFrameProbe(list, row);
  await activate(header);
  await append("More detail");
  await capture("reading");
  await stabilizeTranscriptLayout(page, list);
  await activate(header);
  await expect(chat.getByText("Reasoning step 40", { exact: true })).toHaveCount(0);
  await checkFrames("output");
  await activate(header);
  await activate(latest);
  await waitForTranscriptEnd(list);
  await expect(toggle).toHaveAttribute("aria-pressed", "true");
  await append("Follow again");
  await waitForTranscriptEnd(list);
  await capture("returned");
  // Move the expanded header near the top so collapse must clamp to the new end.
  await header.evaluate((el) => el.scrollIntoView({ block: "start" }));
  await activate(header);
  await waitForTranscriptEnd(list);
  await list.evaluate((el) => {
    el.scrollTop -= 120;
  });
  await stabilizeTranscriptLayout(page, list);
  await startRowFrameProbe(list, row);
  await activate(header);
  await append("Earlier reading");
  await checkFrames("earlier");
  await list.evaluate((el) => {
    el.scrollTop = el.scrollHeight;
  });
  await waitForTranscriptEnd(list);
  await stabilizeTranscriptLayout(page, list);
  await append("Manual return");
  await waitForTranscriptEnd(list);
  await header.scrollIntoViewIfNeeded();
  await stabilizeTranscriptLayout(page, list);
  await activate(toggle);
  await expect(toggle).toHaveAttribute("aria-pressed", "false");
  await startRowFrameProbe(list, row);
  await activate(header);
  await activate(header);
  await append("Disabled detail");
  await checkFrames("disabled");
  await activate(latest);
  await waitForTranscriptEnd(list);
  const frozen = await list.evaluate((el) => el.scrollTop);
  await append("Still disabled");
  await stabilizeTranscriptLayout(page, list);
  expect(await list.evaluate((el) => el.scrollTop)).toBe(frozen);
  await expect(toggle).toHaveAttribute("aria-pressed", "false");
}
