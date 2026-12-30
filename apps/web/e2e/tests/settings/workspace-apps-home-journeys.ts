import type { Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { waitForWebSocketConnected } from "../../helpers/session-store";
import { selectAgentIfNeeded } from "../chat/quick-chat-helpers";
import { waitForAgentSessionInput } from "../chat/agent-message-comments-helpers";

const homeUrl = (workspaceId: string) => `/?workspaceId=${encodeURIComponent(workspaceId)}`;
const agentList = /\/api\/v1\/agents$/;
const creationStatus = /\/api\/v1\/workspaces\/[^/]+\/quick-chat\/creations\/[^/]+$/;

async function disableKanban(page: Page, workspaceId: string) {
  const url = `/api/v1/workspaces/${workspaceId}`;
  const current = await page.request.get(url);
  expect(current.ok()).toBe(true);
  const { updated_at } = await current.json();
  const response = await page.request.patch(url, {
    data: { expected_updated_at: updated_at, app_preferences: { enabled: { kanban: false } } },
  });
  expect(response.ok()).toBe(true);
}

async function switchWorkspace(page: Page, workspaceId: string, mobile: boolean) {
  if (mobile) await page.getByTestId("app-nav-trigger").tap();
  const prefix = mobile ? "mobile" : "sidebar";
  await page.getByTestId(`${prefix}-workspace-trigger`).click();
  await page.getByTestId(`${prefix}-workspace-item-${workspaceId}`).click();
  await expect(page).toHaveURL((url) => url.searchParams.get("workspaceId") === workspaceId);
}

async function expectComposerAboveKeyboard(page: Page) {
  const home = page.getByTestId("workspace-home");
  const editor = home.getByTestId("task-description-input");
  await editor.tap();
  const keyboardTop = await page.evaluate(() => {
    const viewport = window.visualViewport!;
    const height = Math.floor(window.innerHeight * 0.6);
    Object.defineProperty(viewport, "height", { configurable: true, value: height });
    viewport.dispatchEvent(new Event("resize"));
    return viewport.offsetTop + height;
  });
  await expect
    .poll(async () => {
      const send = await home.getByTestId("quick-chat-send").boundingBox();
      return send !== null && send.y + send.height <= keyboardTop;
    })
    .toBe(true);
  await page.evaluate(() => {
    const viewport = window.visualViewport!;
    Reflect.deleteProperty(viewport, "height");
    viewport.dispatchEvent(new Event("resize"));
  });
}

function registerHomeSend(mobile: boolean) {
  // @covers AC-UI-WORKSPACE-APPS-004.1
  test("send: restores a workspace draft and retries a lost reply with the same chat and message", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const workspaceId = seedData.workspaceId;
    const second = await apiClient.createWorkspace("Second Home workspace");
    await disableKanban(testPage, workspaceId);
    await disableKanban(testPage, second.id);
    await testPage.goto(homeUrl(workspaceId));
    const home = testPage.getByTestId("workspace-home");
    const editor = home.getByTestId("task-description-input");
    await expect(editor).toBeVisible();
    if (mobile) {
      await expect(editor).not.toBeFocused();
      await expectComposerAboveKeyboard(testPage);
    } else {
      await expect(editor).toBeFocused();
    }

    const prompt = "Keep this opening message through retry.";
    await editor.fill(prompt);
    await switchWorkspace(testPage, second.id, mobile);
    await expect(editor).toHaveValue("");
    await editor.fill("Another workspace draft");
    await switchWorkspace(testPage, workspaceId, mobile);
    await expect(editor).toHaveValue(prompt);

    const starts: Array<{ creation_id: string; session_id: string }> = [];
    await testPage.route(creationStatus, (route) =>
      route.fulfill({ status: 503, json: { error: "Status temporarily unavailable" } }),
    );
    await testPage.route("**/api/v1/workspaces/*/quick-chat", async (route) => {
      if (route.request().method() !== "POST") return route.continue();
      const upstream = await route.fetch();
      expect(upstream.ok()).toBe(true);
      starts.push(await upstream.json());
      if (starts.length === 1) return route.abort("connectionreset");
      await route.fulfill({ response: upstream });
    });

    await selectAgentIfNeeded(home, testPage);
    await home.getByTestId("quick-chat-send").click();
    await expect(home.getByTestId("quick-chat-creation-retry")).toBeEnabled();
    await expect(editor).toHaveValue(prompt);
    expect(starts).toHaveLength(1);
    await testPage.reload();
    await waitForWebSocketConnected(testPage);
    await expect(editor).toHaveValue(prompt);
    await expect(home.getByTestId("quick-chat-creation-retry")).toBeEnabled();
    expect(starts).toHaveLength(1);
    await home.getByTestId("quick-chat-creation-retry").click();

    const dialog = testPage.getByRole("dialog", { name: "Quick Chat" });
    await expect(dialog.getByTestId("user-message-bubble").filter({ hasText: prompt })).toHaveCount(
      1,
      {
        timeout: 30_000,
      },
    );
    expect(starts).toHaveLength(2);
    expect(starts[1]).toMatchObject({
      creation_id: starts[0]!.creation_id,
      session_id: starts[0]!.session_id,
    });
    const sessionId = starts[0]!.session_id;
    await expect
      .poll(async () => {
        const { messages } = await apiClient.listSessionMessages(sessionId);
        return messages.filter(
          (message) => message.author_type === "user" && message.content === prompt,
        ).length;
      })
      .toBe(1);

    const history = await testPage.request.get(`/api/v1/workspaces/${workspaceId}/quick-chats`);
    expect(history.ok()).toBe(true);
    const { sessions } = await history.json();
    expect(sessions.map((session: { session_id: string }) => session.session_id)).toEqual([
      sessionId,
    ]);
  });
}

function registerHomeRecent(mobile: boolean) {
  // @covers AC-UI-WORKSPACE-APPS-004.1
  test("recent: opens the matching session and keeps older chats in history", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workspaceId = seedData.workspaceId;
    await disableKanban(testPage, workspaceId);
    test.setTimeout(120_000);
    const second = await apiClient.createWorkspace("Unrelated Home chats");
    await disableKanban(testPage, second.id);
    const chats = [];
    for (const title of ["Older chat", "Recent one", "Recent two", "Recent three"]) {
      const chat = await apiClient.startQuickChat(workspaceId, seedData.agentProfileId, title);
      await waitForAgentSessionInput(apiClient, chat.task_id, chat.session_id);
      chats.push(chat);
    }
    await apiClient.startQuickChat(second.id, seedData.agentProfileId, "Other workspace chat");
    await testPage.goto(homeUrl(workspaceId));
    const recent = testPage.getByTestId("workspace-home-recent-chat");
    await expect(recent).toHaveCount(3);
    await expect(recent.filter({ hasText: "Older chat" })).toHaveCount(0);
    await expect(recent.filter({ hasText: "Other workspace chat" })).toHaveCount(0);
    await recent.filter({ hasText: "Recent three" }).click();
    const modal = testPage.getByRole("dialog", { name: "Quick Chat" });
    await expect(
      modal.locator(`[data-tab-reference="conversation:${chats[3]!.session_id}"]`),
    ).toHaveAttribute("data-quick-chat-active", "");
    const older = modal.locator(`[data-tab-reference="conversation:${chats[0]!.session_id}"]`);
    await older.getByTestId("quick-chat-tab-name").click();
    await expect(older).toHaveAttribute("data-quick-chat-active", "");
    await modal.getByTestId("quick-chat-close").click();
    await switchWorkspace(testPage, second.id, mobile);
    await expect(recent).toHaveCount(1);
    await expect(recent).toHaveText(/Other workspace chat/);
  });
}

function registerHomeConnect() {
  // @covers AC-UI-WORKSPACE-APPS-004.2
  test("connect: displays loading, recovers a failed catalogue and refreshes after setup", async ({
    testPage,
    seedData,
  }) => {
    const workspaceId = seedData.workspaceId;
    await disableKanban(testPage, workspaceId);
    let agentListState: "fail" | "empty" | "ready" = "fail";
    let releaseFirstRead!: () => void;
    const firstRead = new Promise<void>((resolve) => {
      releaseFirstRead = resolve;
    });
    await testPage.route(agentList, async (route) => {
      if (route.request().method() !== "GET") return route.continue();
      await firstRead;
      if (agentListState === "ready") return route.continue();
      if (agentListState === "empty") return route.fulfill({ json: { agents: [] } });
      await route.fulfill({ status: 503, json: { error: "Agent catalogue unavailable" } });
    });
    await testPage.goto(homeUrl(workspaceId));
    const home = testPage.getByTestId("workspace-home");
    await expect(home.getByTestId("workspace-home-agents-loading")).toBeVisible();
    await expect(home.getByTestId("quick-chat-send")).toHaveCount(0);
    releaseFirstRead();
    await expect(home.getByRole("heading", { name: "Couldn't load your agents" })).toBeVisible();
    agentListState = "empty";
    await home.getByRole("button", { name: "Try again" }).click();
    await expect(
      home.getByRole("heading", { name: "Connect an agent to get started" }),
    ).toBeVisible();
    await expect(home.getByTestId("quick-chat-send")).toHaveCount(0);
    await home.getByRole("link", { name: "Connect an agent" }).click();
    await expect(testPage).toHaveURL(/\/settings\/agents\/browse/);
    agentListState = "ready";
    await testPage.goBack();
    await expect(home.getByTestId("task-description-input")).toBeVisible();
  });
}

export function workspaceAppsHomeJourneys(mobile: boolean) {
  registerHomeSend(mobile);
  registerHomeRecent(mobile);
  registerHomeConnect();
}
