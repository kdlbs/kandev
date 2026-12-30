import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import type { Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import { routeSessionEntryRecovery } from "../../helpers/session-entry-recovery";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import {
  installConversationFrameProbe,
  stopConversationFrameProbe,
} from "./conversation-first-helpers";

type Seeded = { taskId: string; sessionId: string; title: string };

async function seedTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  state: "IDLE" | "RUNNING" = "IDLE",
): Promise<Seeded> {
  const task = await apiClient.createTask(seedData.workspaceId, title, {
    repository_ids: [seedData.repositoryId],
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    agent_profile_id: seedData.agentProfileId,
  });
  const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
    state,
    repositoryId: seedData.repositoryId,
    agentProfileId: seedData.agentProfileId,
  });
  return { taskId: task.id, sessionId, title };
}

async function say(apiClient: ApiClient, sessionId: string, content: string) {
  return apiClient.seedSessionMessage(sessionId, { type: "message", content });
}

async function prompt(apiClient: ApiClient, sessionId: string, content: string) {
  return apiClient.seedSessionMessage(sessionId, {
    type: "message",
    authorType: "user",
    content,
    newTurn: true,
  });
}

async function switchTask(page: Page, phone: boolean, title: string) {
  if (!phone) {
    await new SessionPage(page).clickTaskInSidebar(title);
    return;
  }
  await openPhoneTaskSwitcher(page);
  const sheet = page.getByRole("dialog", { name: "Tasks" });
  await sheet.getByTestId("sidebar-task-item").filter({ hasText: title }).click();
  await expect(sheet).not.toBeVisible();
}

async function capture(page: Page, name: string) {
  await page.screenshot({ path: test.info().outputPath(`${name}.png`) });
}

/** Passive updates must not move the row the reader is looking at. */
async function rowTop(page: Page, text: string): Promise<number> {
  const box = await new SessionPage(page)
    .activeChat()
    .getByText(text, { exact: true })
    .boundingBox();
  if (!box) throw new Error(`Row "${text}" is not rendered`);
  return box.y;
}

export function conversationFirstJourneys(phone: boolean) {
  runningReload(phone);
  inspectAndRecover(phone);
  readerParity(phone);
}

function runningReload(phone: boolean) {
  test("running reload keeps the reader, the pending action and the retry path", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(150_000);
    const run = await seedTask(apiClient, seedData, "Running conversation", "RUNNING");
    const id = run.sessionId;
    const { turnId } = await prompt(apiClient, id, "Review the running work");
    for (let i = 1; i <= 24; i++) await say(apiClient, id, `Progress note ${i}`);
    await apiClient.seedToolCallMessages(id, 60, { status: "complete" });
    await say(apiClient, id, "Newest progress note");
    await apiClient.seedSessionMessage(id, {
      type: "permission_request",
      content: "Run git status",
      metadata: {
        status: "pending",
        request_id: "gate-request",
        tool_call_id: "gate",
        options: [
          { option_id: "allow", name: "Allow", kind: "allow_once" },
          { option_id: "reject", name: "Reject", kind: "reject_once" },
        ],
      },
    });
    const sibling = await seedTask(apiClient, seedData, "Failing sibling");
    await prompt(apiClient, sibling.sessionId, "Sibling prompt");
    for (let i = 1; i <= 60; i++) await say(apiClient, sibling.sessionId, `Sibling note ${i}`);
    const empty = await seedTask(apiClient, seedData, "Empty sibling");

    const proxy = await routeSessionEntryRecovery(testPage);
    const members: string[] = [];
    testPage.on("request", (request) => {
      const { pathname } = new URL(request.url());
      if (
        /\/(activity-groups|subagents)\//.test(pathname) &&
        !request.url().includes("summary_only")
      )
        members.push(pathname);
    });
    await installConversationFrameProbe(testPage.context(), "Newest progress note", id);
    await testPage.goto(`/t/${run.taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const chat = session.activeChat();
    const newest = chat.getByText("Newest progress note", { exact: true });
    const actions = chat.getByTestId("permission-action-row");
    await expect(newest).toBeInViewport();
    await expect(actions).toHaveCount(1);

    proxy.holdResponses("session.subscribe", { sessionId: id });
    try {
      await testPage.reload();
      await expect.poll(() => proxy.heldResponseCount("session.subscribe")).toBeGreaterThan(0);
      await expect(newest).toBeInViewport();
      await expect(actions).toHaveCount(1);
      await capture(testPage, "cold");
      await dwell(testPage, 600, "negative-assertion", "catch movement of the booted transcript");
      const report = await stopConversationFrameProbe(testPage);
      expect(report.firstCorrectMs).not.toBeNull();
      expect(report.maxDisplacement).toBeLessThanOrEqual(1);
      await say(apiClient, id, "Live note before subscription");
    } finally {
      proxy.releaseHeldResponses("session.subscribe");
    }
    const early = chat.getByText("Live note before subscription", { exact: true });
    await expect(early).toHaveCount(1);
    await expect(newest).toHaveCount(1);
    await expect(actions).toHaveCount(1);
    await say(apiClient, id, "Live note after subscription");
    await expect(chat.getByText("Live note after subscription", { exact: true })).toHaveCount(1, {
      timeout: 1_000,
    });
    expect(members).toEqual([]);
    await capture(testPage, "live");

    await proxy.disconnect();
    await say(apiClient, id, "Note sent while disconnected");
    const missed = chat.getByText("Note sent while disconnected", { exact: true });
    await expect(missed).toHaveCount(1, { timeout: 15_000 });
    await expect(early).toHaveCount(1);
    await expect(actions).toHaveCount(1);

    await switchTask(testPage, phone, "Empty sibling");
    await expect(testPage).toHaveURL(new RegExp(empty.taskId));
    await expect(chat.getByText(/No messages yet/)).toBeVisible();
    await capture(testPage, "empty");

    proxy.failResponses("message.list", "history offline");
    await switchTask(testPage, phone, "Failing sibling");
    const retry = chat.getByTestId("session-history-retry");
    await expect(chat.getByTestId("session-history-unavailable")).toBeVisible();
    await capture(testPage, "retry");
    proxy.allowResponses("message.list");
    if (await retry.isVisible()) await retry.click();
    await expect(chat.getByText("Sibling note 60", { exact: true })).toBeInViewport();

    await switchTask(testPage, phone, "Running conversation");
    await expect(missed).toBeInViewport();
    await expect(actions).toHaveCount(1);
    await capture(testPage, "switched");

    const list = chat.locator(".chat-message-list");
    await list.hover();
    await testPage.mouse.wheel(0, -500);
    await dwell(testPage, 500, "negative-assertion", "let the reader's scroll settle");
    const anchor = "Progress note 20";
    await expect(chat.getByText(anchor, { exact: true })).toBeInViewport();
    const before = await rowTop(testPage, anchor);
    await apiClient.seedToolCallMessages(id, 5, { status: "complete" });
    await say(apiClient, id, "Note while reading earlier work");
    await expect(chat.getByText("Note while reading earlier work", { exact: true })).toHaveCount(
      1,
      { timeout: 2_000 },
    );
    await dwell(testPage, 600, "negative-assertion", "catch a delayed refresh moving the reader");
    expect(Math.abs((await rowTop(testPage, anchor)) - before)).toBeLessThanOrEqual(1);
    await capture(testPage, "reader");

    if (!turnId) throw new Error("Missing running turn");
    await apiClient.completeSessionTurn(turnId);
    await dwell(testPage, 600, "negative-assertion", "catch settlement moving the reader");
    expect(Math.abs((await rowTop(testPage, anchor)) - before)).toBeLessThanOrEqual(1);
    await expect(newest).toHaveCount(1);
    await expect(actions).toHaveCount(1);
  });
}

function inspectAndRecover(phone: boolean) {
  test("inspects nested subagent work and navigates to a hidden result", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(150_000);
    await apiClient.saveUserSettings({ show_scroll_to_start: true });
    const run = await seedTask(apiClient, seedData, "Nested work");
    const id = run.sessionId;
    await prompt(apiClient, id, "First prompt of the nested work");
    const subagent = (toolCallId: string, description: string, parent?: string) =>
      apiClient.seedSessionMessage(id, {
        type: "tool_call",
        content: description,
        metadata: {
          status: "complete",
          tool_call_id: toolCallId,
          ...(parent ? { parent_tool_call_id: parent } : {}),
          normalized: {
            kind: "subagent_task",
            subagent_task: { subagent_type: "Reviewer", description, status: "completed" },
          },
        },
      });
    await subagent("parent", "Audit the workspace");
    await apiClient.seedToolCallMessages(id, 60, {
      status: "complete",
      parent_tool_call_id: "parent",
    });
    await subagent("nested", "Audit the nested folder", "parent");
    await apiClient.seedSessionMessage(id, {
      type: "message",
      content: "NEEDLE nested finding",
      metadata: { parent_tool_call_id: "nested" },
    });
    for (let i = 1; i <= 30; i++) await say(apiClient, id, `Follow-up note ${i}`);
    await apiClient.seedToolCallMessages(id, 4, { status: "complete" });
    await say(apiClient, id, "Nested work finished");

    const members: string[] = [];
    testPage.on("request", (request) => {
      const { pathname } = new URL(request.url());
      if (/\/(activity-groups|subagents)\//.test(pathname)) members.push(pathname);
    });
    await testPage.goto(`/t/${run.taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const chat = session.activeChat();
    await expect(chat.getByText("Nested work finished", { exact: true })).toBeInViewport();
    expect(members).toEqual([]);

    await chat.getByText("Follow-up note 30", { exact: true }).click();
    await testPage.keyboard.press("ControlOrMeta+f");
    await testPage.locator("[data-panel-search-bar] input").fill("NEEDLE");
    await testPage.getByRole("button", { name: /NEEDLE nested finding/ }).click();
    const finding = chat
      .locator(".chat-message-list")
      .getByText("NEEDLE nested finding", { exact: true });
    await expect(finding).toBeInViewport();
    // Centred, so the search overlay cannot cover the result.
    await expect(chat.locator(".search-flash")).toContainText("NEEDLE nested finding");
    expect(members.every((path) => path.includes("/subagents/"))).toBe(true);
    await capture(testPage, "target");
    await capture(testPage, "nested");
    await testPage.keyboard.press("Escape");
    await expect(finding).toBeInViewport();

    const card = chat.getByTestId("subagent-card").first();
    await expect(card).toContainText("Audit the workspace");
    await capture(testPage, "expanded");

    const toStart = testPage.getByTestId("scroll-to-start-button");
    if (phone) await toStart.tap();
    else await toStart.click();
    await expect(
      chat.getByText("First prompt of the nested work", { exact: true }),
    ).toBeInViewport();
  });
}

function readerParity(phone: boolean) {
  test("keeps progress, setup, recall and fold facts outside the loaded window", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(150_000);
    await apiClient.saveUserSettings({ show_scroll_to_start: true });
    const run = await seedTask(apiClient, seedData, "Reader facts");
    const id = run.sessionId;
    await prompt(apiClient, id, "Repeat this request");
    await apiClient.seedSessionMessage(id, {
      type: "todo",
      content: "Plan",
      metadata: {
        todos: [
          { text: "Write the parity check", done: true, status: "completed" },
          { text: "Review the parity check", done: false, status: "in_progress" },
        ],
      },
    });
    await apiClient.seedSessionMessage(id, {
      type: "script_execution",
      content: "Dependencies installed",
      metadata: { script_type: "setup", command: "make deps", status: "exited", exit_code: 0 },
    });
    await apiClient.seedSessionMessage(id, {
      type: "tool_execute",
      content: "pnpm test",
      metadata: {
        status: "failed",
        tool_call_id: "failing",
        normalized: {
          shell_exec: { command: "pnpm test", output: { exit_code: 1, stderr: "failed" } },
        },
      },
    });
    for (let i = 1; i <= 30; i++) await say(apiClient, id, `Earlier note ${i}`);
    const second = await prompt(apiClient, id, "Repeat this request");
    await apiClient.seedToolCallMessages(id, 3, { status: "complete" });
    for (let i = 1; i <= 25; i++) await say(apiClient, id, `Later note ${i}`);
    await say(apiClient, id, "Reader facts finished");
    if (second.turnId) await apiClient.completeSessionTurn(second.turnId);

    await testPage.goto(`/t/${run.taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const chat = session.activeChat();
    await expect(chat.getByText("Reader facts finished", { exact: true })).toBeInViewport();

    const todo = chat.getByTestId("todo-indicator");
    await expect(todo).toBeVisible();
    if (phone) await todo.tap();
    else await todo.click();
    await expect(testPage.getByText("Review the parity check").first()).toBeVisible();
    await capture(testPage, "progress");
    await testPage.keyboard.press("Escape");

    const editor = chat.locator(".tiptap.ProseMirror").first();
    await editor.click();
    await testPage.keyboard.press("ArrowUp");
    await expect(editor).toHaveText("Repeat this request");
    await testPage.keyboard.press("ArrowUp");
    await expect(editor).toHaveText("Repeat this request");
    await capture(testPage, "prompts");
    await testPage.keyboard.press("ArrowDown");
    await testPage.keyboard.press("ArrowDown");
    await expect(editor).toHaveText("");

    const toStart = testPage.getByTestId("scroll-to-start-button");
    if (phone) await toStart.tap();
    else await toStart.click();
    await expect(chat.getByText("Repeat this request", { exact: true }).first()).toBeInViewport();
    await expect(chat.getByText("Earlier note 1", { exact: true })).toBeVisible();
    const preparation = chat.getByTestId("prepare-progress-panel");
    await expect(preparation).toBeVisible();
    await preparation.getByRole("button", { name: "Show preparation details" }).click();
    await expect(preparation).toContainText("make deps");
    await capture(testPage, "fold");

    // Reload so the dialog reads the prompt from a partial window again.
    await testPage.reload();
    await session.waitForLoad();
    await expect(chat.getByText("Reader facts finished", { exact: true })).toBeInViewport();
    if (phone) await session.openMobileNewSessionDialog();
    else await session.openNewSessionDialog();
    const dialog = session.sessionLaunchDialog();
    await dialog.getByRole("combobox").filter({ hasText: /blank/i }).click();
    await testPage.getByRole("option", { name: "Copy initial prompt" }).click();
    await expect(session.newSessionPromptInput()).toHaveValue("Repeat this request");
  });
}
