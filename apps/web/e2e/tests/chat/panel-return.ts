import { writeFile } from "node:fs/promises";
import type { Page, Locator } from "@playwright/test";
import { test, expect, type SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { watchWs } from "../../helpers/causal-waits";
import { SessionPage } from "../../pages/session-page";
import {
  stabilizeTranscriptLayout,
  waitForTranscriptEnd,
  waitForTwoFrames,
  touchDrag,
} from "./reading-stability-helpers";

async function capture(page: Page, name: string) {
  await page.screenshot({ path: test.info().outputPath(name + ".png") });
}

async function openHistory(page: Page, api: ApiClient, seed: SeedData) {
  const task = await api.createTask(seed.workspaceId, "Return to Chat", {
    repository_ids: [seed.repositoryId],
    workflow_id: seed.workflowId,
    workflow_step_id: seed.startStepId,
  });
  const { session_id: id } = await api.seedTaskSession(task.id, {
    state: "IDLE",
    repositoryId: seed.repositoryId,
  });
  await api.seedSessionMessage(id, {
    type: "message",
    authorType: "user",
    newTurn: true,
    content: "Review recent changes",
  });
  await api.seedAgentMessages(id, 65, "Review note");
  await api.seedSessionMessage(id, {
    type: "tool_call",
    content: "Review the changes",
    metadata: {
      status: "complete",
      tool_call_id: "review",
      normalized: {
        kind: "subagent_task",
        subagent_task: {
          subagent_type: "Reviewer",
          description: "Review the changes",
          status: "completed",
        },
      },
    },
  });
  await api.seedSessionMessage(id, {
    type: "message",
    content: "Review complete",
    metadata: { parent_tool_call_id: "review" },
  });
  await api.seedToolCallMessages(id, 6, { status: "complete" });
  const ws = watchWs(page);
  const reads: string[] = [];
  page.on("request", (r) => {
    const url = new URL(r.url());
    if (!url.pathname.includes(id)) return;
    if (url.searchParams.has("before")) reads.push("older");
    if (!url.searchParams.has("summary_only")) {
      if (url.pathname.includes("/activity-groups/")) reads.push("activity");
      if (url.pathname.includes("/subagents/")) reads.push("children");
    }
  });
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto("/t/" + task.id);
  const session = new SessionPage(page);
  await session.waitForLoad();
  const list = page.locator(".chat-message-list:visible").first();
  const group = list.getByTestId("activity-toggle").last();
  await expect(group).toBeVisible();
  await waitForTranscriptEnd(list);
  const append = async (content: string) => {
    const added = ws.waitForEvent("session.message.added", {
      where: (payload) => payload.session_id === id && payload.content === content,
    });
    await api.seedSessionMessage(id, { type: "message", content });
    await added;
    await expect(list.getByText(content, { exact: true })).toBeVisible();
  };
  return { session, list, group, id, ws, reads, append };
}

async function startProbe(list: Locator) {
  const element = await list.elementHandle();
  if (!element) throw new Error("Missing Chat");
  return element.evaluateHandle((el) => {
    const samples: { gap: number; last: string | undefined }[] = [];
    let frame = 0;
    const sample = () => {
      if (el.clientHeight > 0) {
        const bounds = el.getBoundingClientRect();
        const rows = Array.from(el.querySelectorAll<HTMLElement>('[id^="msg-"]'));
        const last = rows.findLast((row) => row.getBoundingClientRect().top < bounds.bottom)?.id;
        samples.push({ gap: el.scrollHeight - el.scrollTop - el.clientHeight, last });
      }
    };
    // Animation callbacks precede layout. Sample every frame after the chat's
    // resize handlers have placed the transcript, still before paint.
    let observer: ResizeObserver | undefined;
    const requestSample = () => {
      observer?.disconnect();
      observer = new ResizeObserver(sample);
      observer.observe(el);
      frame = requestAnimationFrame(requestSample);
    };
    frame = requestAnimationFrame(requestSample);
    return {
      snapshot: () => samples.slice(),
      stop: () => {
        cancelAnimationFrame(frame);
        observer?.disconnect();
        return samples.slice();
      },
    };
  });
}

export async function checkPanelReturn(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  expanded: boolean,
) {
  await page.setViewportSize({ width: 1440, height: 900 });
  const { session, list, group, id, ws, reads, append } = await openHistory(page, api, seed);
  const job = async (revision: number) => {
    const pending = ws.waitForEvent("session.background_work.updated");
    await api.recordBackgroundWorkload(id, {
      work_id: "build",
      run_id: "build",
      kind: "shell",
      title: "Build",
      command: "make",
      state: "running",
      revision,
      output: "building\n".repeat(200 * revision),
    });
    await pending;
  };
  await job(1);
  if (expanded) {
    await list.getByTestId("subagent-card").getByRole("button").first().click();
    await expect(list.getByText("Review complete", { exact: true })).toBeVisible();
    const members = page.waitForResponse(
      (r) => r.url().includes("/activity-groups/") && !r.url().includes("summary_only"),
    );
    await group.click();
    await members;
    await expect(group).toHaveAttribute("aria-expanded", "true");
    await expect.poll(() => reads).toEqual(expect.arrayContaining(["children", "activity"]));
    await stabilizeTranscriptLayout(page, list);
    await list.evaluate((el) => {
      el.scrollTop = el.scrollHeight;
    });
    await waitForTranscriptEnd(list);
    await stabilizeTranscriptLayout(page, list);
    await capture(page, "nested");
  }
  const leave = async () => {
    await page.getByTestId("background-work-chip").click();
    await page.getByTestId("background-work-open-button-build").click();
    await expect(page.getByTestId("background-work-detail-build")).toBeVisible();
    await expect(list).toHaveCount(0);
  };
  const root = await list.elementHandle();
  if (!root) throw new Error("Missing transcript");
  await leave();
  reads.length = 0;
  await job(2);
  if (!expanded) await api.seedSessionMessage(id, { type: "message", content: "Missed message" });
  const gate = Promise.withResolvers<void>();
  if (expanded)
    await page.route(
      "**/task-sessions/" + id + "/activity-groups/**",
      async (route) => {
        await gate.promise;
        await route.continue();
      },
      { times: 1 },
    );
  const activityLoaded = expanded
    ? page.waitForResponse(
        (r) => r.url().includes("/activity-groups/") && !r.url().includes("summary_only"),
      )
    : Promise.resolve(null);
  const probe = await startProbe(page.locator(".chat-message-list").first());
  try {
    await session.clickSessionChatTab();
    await waitForTwoFrames(page);
  } finally {
    gate.resolve();
  }
  if (expanded) {
    await activityLoaded;
    await expect(list.locator("[data-activity-entry]").first()).toBeVisible();
    await expect.poll(() => reads).toEqual(expect.arrayContaining(["children", "activity"]));
    await expect(list.getByText("Review complete", { exact: true })).toBeVisible();
  } else await expect(list.getByText("Missed message", { exact: true })).toBeVisible();
  await waitForTwoFrames(page);
  // Every measurable frame before the first append must sit at the bottom.
  const placed = await probe.evaluate((p) => p.snapshot());
  expect(placed.length, "measurable frames before append").toBeGreaterThan(0);
  expect(
    placed.every((s) => s.gap <= 1),
    JSON.stringify(placed.slice(0, 12)),
  ).toBe(true);
  await capture(page, expanded ? "reloaded" : "return");
  for (let i = 1; i <= 3; i++) {
    await append("New reply " + i);
    await waitForTranscriptEnd(list, 2);
  }
  const samples = await probe.evaluate((p) => p.stop());
  await writeFile(test.info().outputPath("activation.json"), JSON.stringify({ samples, reads }));
  expect(reads).not.toContain("older");
  if (expanded) return;
  for (const disabled of [false, true]) {
    const toggle = session.chatStatusBar().getByTestId("auto-scroll-toggle-button");
    if (disabled) await toggle.click();
    else {
      await list.hover();
      await page.mouse.wheel(0, -30);
    }
    const jump = page.getByTestId("jump-to-latest-button");
    if (!disabled) await expect(jump).toBeVisible();
    await waitForTwoFrames(page);
    const top = await root.evaluate((el) => el.scrollTop);
    const line = list.getByText("New reply 2", { exact: true });
    const before = await line.evaluate((el) => el.getBoundingClientRect().top);
    await leave();
    await root.evaluate((el) => {
      el.scrollTop = 0;
    });
    await api.seedSessionMessage(id, { type: "message", content: "Later " + disabled });
    await session.clickSessionChatTab();
    await expect(list.getByText("Later " + disabled, { exact: true })).toBeVisible();
    await waitForTwoFrames(page);
    expect(await root.evaluate((el) => el.scrollTop)).toBeCloseTo(top, 0);
    expect(await line.evaluate((el) => el.getBoundingClientRect().top)).toBeCloseTo(before, 0);
    expect(reads).not.toContain("older");
    if (disabled) await toggle.click();
    else {
      await capture(page, "reading");
      await jump.click();
    }
    await waitForTranscriptEnd(list);
  }
  await capture(page, "resumed");
  await list.hover();
  await page.mouse.wheel(0, -10000);
  await expect.poll(() => reads).toContain("older");
}

export async function checkTouchReturn(page: Page, api: ApiClient, seed: SeedData) {
  await page.setViewportSize({ width: 390, height: 844 });
  const { list, group, append } = await openHistory(page, api, seed);
  const members = page.waitForResponse(
    (r) => r.url().includes("/activity-groups/") && !r.url().includes("summary_only"),
  );
  await group.tap();
  await members;
  await expect(group).toHaveAttribute("aria-expanded", "true");
  await waitForTwoFrames(page);
  const box = await list.boundingBox();
  if (!box) throw new Error("Missing Chat viewport");
  const x = box.x + box.width / 2,
    y = box.y + box.height / 2;
  await touchDrag(page, { x, y }, { x, y: y + 100 });
  const jump = page.getByTestId("jump-to-latest-button");
  await expect(jump).toBeVisible();
  await stabilizeTranscriptLayout(page, list);
  const top = await list.evaluate((el) => el.scrollTop);
  await append("Output during reading");
  await waitForTwoFrames(page);
  expect(await list.evaluate((el) => el.scrollTop)).toBeCloseTo(top, 0);
  await capture(page, "reading");
  await jump.tap();
  await waitForTranscriptEnd(list);
  await append("Output after resume");
  await waitForTranscriptEnd(list);
  await capture(page, "resumed");
}
