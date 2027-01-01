import { useWorkbenchMode } from "../../helpers/workbench-mode";
import type { Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { selectAgentIfNeeded } from "../chat/quick-chat-helpers";

const homeUrl = (workspaceId: string) => `/?workspaceId=${encodeURIComponent(workspaceId)}`;
const quickChatStarts = "**/api/v1/workspaces/*/quick-chat";

async function setKanban(page: Page, workspaceId: string, kanban = false) {
  const url = `/api/v1/workspaces/${workspaceId}`;
  const current = await page.request.get(url);
  expect(current.ok()).toBe(true);
  const { updated_at } = await current.json();
  const response = await page.request.patch(url, {
    data: { expected_updated_at: updated_at, app_preferences: { enabled: { kanban } } },
  });
  expect(response.ok()).toBe(true);
}

async function openHome(page: Page, workspaceId: string) {
  await setKanban(page, workspaceId);
  await page.goto(homeUrl(workspaceId));
  const home = page.getByTestId("workspace-home");
  const editor = home.getByTestId("task-description-input");
  await expect(editor).toBeVisible();
  return { home, editor };
}

async function leaveHome(page: Page, mobile: boolean) {
  if (mobile) {
    await page.getByTestId("app-nav-trigger").tap();
    await page
      .getByRole("dialog", { name: "Menu" })
      .getByRole("link", { name: "Settings", exact: true })
      .tap();
  } else {
    await page.getByTestId("sidebar-settings-gear").click();
  }
  await expect(page).toHaveURL(/\/settings(?:\/|$)/);
}

async function returnHome(page: Page, mobile: boolean) {
  const home = page.getByRole("link", { name: "Home", exact: true });
  if (mobile) await home.tap();
  else await home.click();
  await expect(page.getByTestId("workspace-home")).toBeVisible();
}

async function expectSingleUserMessage(apiClient: ApiClient, sessionId: string, prompt: string) {
  await expect
    .poll(async () => {
      const { messages } = await apiClient.listSessionMessages(sessionId);
      return messages.filter(
        (message) => message.author_type === "user" && message.content === prompt,
      ).length;
    })
    .toBe(1);
}

export function workspaceAppsHomeLostReplyJourneys(mobile: boolean) {
  useWorkbenchMode(test);
  test.afterEach(async ({ testPage, seedData }) => {
    await setKanban(testPage, seedData.workspaceId, true);
  });

  // @covers AC-UI-WORKSPACE-APPS-004.1
  test("send: a lost reply after leaving Home keeps the chat closed and puts it in Recent", async ({
    testPage: page,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const workspaceId = seedData.workspaceId;
    const { home, editor } = await openHome(page, workspaceId);
    const prompt = "Keep the lost reply in Recent.";
    await editor.fill(prompt);
    await selectAgentIfNeeded(home, page);
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    let replySettled!: () => void;
    const settled = new Promise<void>((resolve) => {
      replySettled = resolve;
    });
    const starts: Array<{ creation_id: string; session_id: string }> = [];
    await page.route(quickChatStarts, async (route) => {
      if (route.request().method() !== "POST") return route.continue();
      const upstream = await route.fetch();
      expect(upstream.ok()).toBe(true);
      starts.push(await upstream.json());
      await gate;
      await route.abort("connectionreset");
      replySettled();
    });

    await home.getByTestId("quick-chat-send").click();
    await expect.poll(() => starts.length).toBe(1);
    await leaveHome(page, mobile);
    release();
    await settled;
    await returnHome(page, mobile);

    const dialog = page.getByRole("dialog", { name: "Quick Chat" });
    const recent = home.getByTestId("workspace-home-recent-chat");
    await expect(recent).toHaveCount(1, { timeout: 30_000 });
    await expect(editor).toHaveValue("");
    await expect(dialog).toHaveCount(0);
    expect(starts).toHaveLength(1);
    await expectSingleUserMessage(apiClient, starts[0]!.session_id, prompt);
    await expect(dialog).toHaveCount(0);
  });

  // @covers AC-UI-WORKSPACE-APPS-004.1
  test("send: a never-answered reply times out, keeps the draft and opens once on Retry", async ({
    testPage: page,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const workspaceId = seedData.workspaceId;
    await setKanban(page, workspaceId);
    await page.clock.install();
    await page.goto(homeUrl(workspaceId));
    const home = page.getByTestId("workspace-home");
    const editor = home.getByTestId("task-description-input");
    await expect(editor).toBeVisible();
    const prompt = "Deliver the late reply after the timeout.";
    await editor.fill(prompt);
    await selectAgentIfNeeded(home, page);
    let releaseReply!: () => void;
    const replyGate = new Promise<void>((resolve) => {
      releaseReply = resolve;
    });
    let replyDelivered!: () => void;
    const delivered = new Promise<void>((resolve) => {
      replyDelivered = resolve;
    });
    const starts: Array<{ creation_id: string; session_id: string }> = [];
    await page.route(quickChatStarts, async (route) => {
      if (route.request().method() !== "POST") return route.continue();
      const upstream = await route.fetch();
      expect(upstream.ok()).toBe(true);
      starts.push(await upstream.json());
      await replyGate;
      await route.fulfill({ response: upstream });
      replyDelivered();
    });

    await home.getByTestId("quick-chat-send").click();
    await expect.poll(() => starts.length).toBe(1);
    await page.clock.fastForward(46_000);

    const retry = home.getByTestId("quick-chat-creation-retry");
    await expect(retry).toBeEnabled();
    await expect(retry).toHaveText("Try again");
    await expect(home.getByTestId("quick-chat-creation-status")).toContainText(
      "We couldn't confirm that your message was sent. Your draft is saved.",
    );
    await expect(home.getByTestId("quick-chat-creation-check")).toHaveCount(0);
    const retryBox = await retry.boundingBox();
    expect(retryBox).not.toBeNull();
    if (mobile) expect(retryBox!.height).toBeGreaterThanOrEqual(44);
    else expect(retryBox!.height).toBeLessThan(44);
    await expect(editor).toHaveValue(prompt);

    releaseReply();
    await delivered;
    await retry.click();

    const dialog = page.getByRole("dialog", { name: "Quick Chat" });
    await expect(dialog.getByTestId("user-message-bubble").filter({ hasText: prompt })).toHaveCount(
      1,
      { timeout: 30_000 },
    );
    expect(starts).toHaveLength(1);
    expect(starts[0]!.creation_id).toBeTruthy();
    await expectSingleUserMessage(apiClient, starts[0]!.session_id, prompt);
  });
}
