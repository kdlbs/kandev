import type { ApiClient } from "../../helpers/api-client";
import type { Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { waitForWebSocketConnected } from "../../helpers/session-store";
import { selectAgentIfNeeded } from "../chat/quick-chat-helpers";
import { waitForAgentSessionInput } from "../chat/agent-message-comments-helpers";

const homeUrl = (workspaceId: string) => `/?workspaceId=${encodeURIComponent(workspaceId)}`;
const agentList = /\/api\/v1\/agents$/;
const creationStatus = /\/api\/v1\/workspaces\/[^/]+\/quick-chat\/creations\/[^/]+$/;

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

async function switchWorkspace(page: Page, workspaceId: string, mobile: boolean) {
  if (mobile) await page.getByTestId("app-nav-trigger").tap();
  const prefix = mobile ? "mobile" : "sidebar";
  await page.getByTestId(`${prefix}-workspace-trigger`).click();
  const option = page.getByTestId(`${prefix}-workspace-item-${workspaceId}`);
  await option.click();
  await expect(option).toHaveCount(0);
  await expect(page).toHaveURL((url) => url.searchParams.get("workspaceId") === workspaceId);
}

async function captureHome(page: Page, state: string) {
  await page.screenshot({
    path: test.info().outputPath(`home-${state}.png`),
    animations: "disabled",
    scale: "css",
  });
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
      if (!send) return false;
      const gap = keyboardTop - send.y - send.height;
      return gap >= 0 && gap <= 24;
    })
    .toBe(true);
  await captureHome(page, "keyboard");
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
    await setKanban(testPage, workspaceId);
    await setKanban(testPage, second.id);
    await testPage.goto(homeUrl(workspaceId));
    const home = testPage.getByTestId("workspace-home");
    const editor = home.getByTestId("task-description-input");
    await expect(editor).toBeVisible();
    if (mobile) {
      await expect(editor).not.toBeFocused();
      await expectComposerAboveKeyboard(testPage);
    } else {
      await expect(editor).toBeFocused();
      await captureHome(testPage, "keyboard");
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
    await home.getByTestId("quick-chat-send").dblclick();
    await expect(home.getByTestId("quick-chat-creation-retry")).toBeEnabled();
    await expect(editor).toHaveValue(prompt);
    expect(starts).toHaveLength(1);
    await testPage.reload();
    await waitForWebSocketConnected(testPage);
    await expect(editor).toHaveValue(prompt);
    await expect(home.getByTestId("quick-chat-creation-retry")).toBeEnabled();
    expect(starts).toHaveLength(1);
    await captureHome(testPage, "retry");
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
    await captureHome(testPage, "session");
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

async function holdHomeStart(page: Page) {
  const url = "**/api/v1/workspaces/*/quick-chat";
  let release!: () => void;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  let starts = 0;
  await page.route(url, async (route) => {
    if (route.request().method() === "POST") {
      starts++;
      await gate;
    }
    await route.continue();
  });
  const request = page.waitForRequest(url);
  return {
    request,
    count: () => starts,
    release: async (): Promise<string> => {
      release();
      const response = await (await request).response();
      expect(response?.ok()).toBe(true);
      return (await response!.json()).session_id;
    },
  };
}

async function expectOpeningMessage(apiClient: ApiClient, sessionId: string, prompt: string) {
  await expect
    .poll(
      async () => {
        const { messages } = await apiClient.listSessionMessages(sessionId);
        return messages
          .filter((message) => message.author_type === "user")
          .map((message) => message.content);
      },
      { timeout: 30_000 },
    )
    .toEqual([prompt]);
}

function registerHomeNavigation(mobile: boolean) {
  // @covers AC-UI-WORKSPACE-APPS-004.1
  test("send: keeps a pending upload and delivers once after opening another chat", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { workspaceId, agentProfileId } = seedData;
    await setKanban(testPage, workspaceId);
    const earlier = await apiClient.startQuickChat(
      workspaceId,
      agentProfileId,
      "Earlier conversation",
    );
    await testPage.goto(homeUrl(workspaceId));
    const home = testPage.getByTestId("workspace-home");
    const editor = home.getByTestId("task-description-input");
    const recent = home
      .getByTestId("workspace-home-recent-chat")
      .filter({ hasText: "Earlier conversation" });
    const modal = testPage.getByRole("dialog", { name: "Quick Chat" });
    const prompt = "Keep the first message while I check another chat.";
    await editor.fill(prompt);
    let releaseUpload!: () => void;
    const upload = new Promise<void>((resolve) => {
      releaseUpload = resolve;
    });
    await testPage.route("**/api/v1/attachments", async (route) => {
      await upload;
      await route.continue();
    });
    const chooser = testPage.waitForEvent("filechooser");
    await home.getByRole("button", { name: "Attach files" }).click();
    await (
      await chooser
    ).setFiles({ name: "pending.txt", mimeType: "text/plain", buffer: Buffer.from("pending") });
    const file = home.getByText("pending.txt", { exact: true });
    await expect(file).toBeVisible();
    await recent.click();
    await expect(modal).toBeVisible();
    const uploaded = testPage.waitForResponse("**/api/v1/attachments");
    if (mobile) {
      releaseUpload();
      expect((await uploaded).ok()).toBe(true);
      await modal.getByTestId("quick-chat-close").tap();
    } else {
      await testPage.keyboard.press("Escape");
      await expect(editor).toHaveValue(prompt);
      releaseUpload();
      expect((await uploaded).ok()).toBe(true);
    }
    await expect(file).toBeVisible();
    await expect(editor).toHaveValue(prompt);
    await selectAgentIfNeeded(home, testPage);
    const start = await holdHomeStart(testPage);
    await home.getByTestId("quick-chat-send").click();
    const request = await start.request;
    expect(request.postDataJSON()).toMatchObject({
      prompt,
      attachments: [{ name: "pending.txt" }],
    });
    await recent.click();
    await expect(modal).toBeVisible();
    const sessionId = await start.release();
    await expectOpeningMessage(apiClient, sessionId, prompt);
    expect(start.count()).toBe(1);
    await expect(
      modal.locator(`[data-tab-reference="conversation:${earlier.session_id}"]`),
    ).toHaveAttribute("data-quick-chat-active", "");
    if (mobile) await modal.getByTestId("quick-chat-close").tap();
    else await testPage.keyboard.press("Escape");
    await expect(editor).toHaveValue("");
    await expect(file).toHaveCount(0);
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
    await setKanban(testPage, workspaceId);
    test.setTimeout(120_000);
    const second = await apiClient.createWorkspace("Unrelated Home chats");
    await setKanban(testPage, second.id);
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
    await captureHome(testPage, "recent");
    await recent.filter({ hasText: "Recent three" }).click();
    const modal = testPage.getByRole("dialog", { name: "Quick Chat" });
    await expect(
      modal.locator(`[data-tab-reference="conversation:${chats[3]!.session_id}"]`),
    ).toHaveAttribute("data-quick-chat-active", "");
    const older = modal.locator(`[data-tab-reference="conversation:${chats[0]!.session_id}"]`);
    await older.getByTestId("quick-chat-tab-name").click();
    await expect(older).toHaveAttribute("data-quick-chat-active", "");
    if (mobile) await modal.getByTestId("quick-chat-close").tap();
    else await testPage.keyboard.press("Escape");
    await expect(modal).toBeHidden();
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
    await setKanban(testPage, workspaceId);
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
    await captureHome(testPage, "loading");
    releaseFirstRead();
    await expect(home.getByRole("heading", { name: "Couldn't load your agents" })).toBeVisible();
    await captureHome(testPage, "error");
    agentListState = "empty";
    await home.getByRole("button", { name: "Try again" }).click();
    await expect(
      home.getByRole("heading", { name: "Connect an agent to get started" }),
    ).toBeVisible();
    await expect(home.getByTestId("quick-chat-send")).toHaveCount(0);
    await captureHome(testPage, "connect");
    await home.getByRole("link", { name: "Connect an agent" }).click();
    await expect(testPage).toHaveURL(/\/settings\/agents\/browse/);
    agentListState = "ready";
    await testPage.goBack();
    await expect(home.getByTestId("task-description-input")).toBeVisible();
    await captureHome(testPage, "ready");
  });
}

export function workspaceAppsHomeJourneys(mobile: boolean) {
  test.afterEach(async ({ testPage, seedData }) => {
    await setKanban(testPage, seedData.workspaceId, true);
  });
  test("profile picker keeps a long name pill inside its row", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const seedProfile = await apiClient.getAgentProfile(seedData.agentProfileId);
    const { agents } = await apiClient.listAgents();
    const owner = agents.find((agent) =>
      agent.profiles?.some((candidate) => candidate.id === seedProfile.id),
    );
    if (!owner) throw new Error("Seed profile owner was not found");
    const longName = "Picker profile with a deliberately long name that needs an ellipsis on phone";
    const profile = await apiClient.createAgentProfile(owner.id, longName, {
      model: seedProfile.model,
    });
    try {
      await setKanban(testPage, seedData.workspaceId);
      await testPage.goto(homeUrl(seedData.workspaceId));
      const selector = testPage.getByTestId("workspace-home").getByTestId("agent-profile-selector");
      if (mobile) await selector.tap();
      else await selector.click();
      const picker = mobile
        ? testPage.getByTestId("quick-chat-agent-picker-content")
        : testPage.getByRole("listbox");
      const row = picker.getByRole("option").filter({ hasText: longName });
      await expect(row).toBeVisible();
      const pill = row.locator("span.rounded-full.border.border-border");
      await expect(pill).toHaveCount(1);
      const rowBox = await row.boundingBox();
      const pillBox = await pill.boundingBox();
      expect(rowBox).not.toBeNull();
      expect(pillBox).not.toBeNull();
      const rowBounds = rowBox!;
      const pillBounds = pillBox!;
      expect(pillBounds.x).toBeGreaterThanOrEqual(rowBounds.x - 0.5);
      expect(pillBounds.x + pillBounds.width).toBeLessThanOrEqual(
        rowBounds.x + rowBounds.width + 0.5,
      );
      if (!mobile) {
        await pill.hover();
        const inner = pill.locator(":scope > span");
        await expect(pill).toHaveText(longName);
        await expect
          .poll(async () => {
            const innerBox = await inner.boundingBox();
            const hoveredPillBox = await pill.boundingBox();
            return Boolean(innerBox && hoveredPillBox && innerBox.width > hoveredPillBox.width);
          })
          .toBe(true);
      }
    } finally {
      await apiClient.deleteAgentProfile(profile.id, true).catch(() => undefined);
    }
  });
  // @covers AC-UI-WORKSPACE-APPS-004.1
  test("send: a rejected start keeps the file and text for a corrected submission", async ({
    testPage,
    seedData,
  }) => {
    await setKanban(testPage, seedData.workspaceId);
    await testPage.goto(homeUrl(seedData.workspaceId));
    const home = testPage.getByTestId("workspace-home");
    await selectAgentIfNeeded(home, testPage);
    const editor = home.getByTestId("task-description-input");
    const prompt = "Review these notes";
    await editor.fill(prompt);
    const chooser = testPage.waitForEvent("filechooser");
    await home.getByRole("button", { name: "Attach files" }).click();
    await (
      await chooser
    ).setFiles({
      name: "review.txt",
      mimeType: "text/plain",
      buffer: Buffer.from("Home attachment"),
    });
    const file = home.getByText("review.txt", { exact: true });
    await expect(file).toBeVisible();
    await testPage.route(
      "**/api/v1/workspaces/*/quick-chat",
      (route) =>
        route.fulfill({
          status: 422,
          json: {
            error: "Repository unavailable",
            error_code: "quick_chat_creation_rejected",
          },
        }),
      { times: 1 },
    );
    const send = home.getByTestId("quick-chat-send");
    const initial = await editor.boundingBox();
    await send.click();
    await expect(home.getByRole("alert")).toContainText("Repository unavailable");
    if (mobile) await expect(editor).not.toBeFocused();
    else await expect(editor).toBeFocused();
    await expect.poll(async () => (await editor.boundingBox())?.y).toBe(initial?.y);
    await expect(editor).toHaveValue(prompt);
    await expect(file).toBeVisible();
    await expect(send).toBeEnabled();
    await send.click();
    const chat = testPage.getByRole("dialog", { name: "Quick Chat" });
    await expect(chat.getByTestId("user-message-bubble").filter({ hasText: prompt })).toHaveCount(
      1,
      { timeout: 30_000 },
    );
    if (mobile) await chat.getByTestId("quick-chat-close").tap();
    else await testPage.keyboard.press("Escape");
    await expect(chat).toBeHidden();
    await expect(editor).toHaveValue("");
    await expect(file).toHaveCount(0);
  });
  if (!mobile) registerBackgroundStarts();
  registerHomeNavigation(mobile);
  registerHomeSend(mobile);
  registerHomeRecent(mobile);
  registerHomeConnect();
}

function registerBackgroundStarts() {
  registerReturningStarts();
  for (const action of ["settings", "workspace", "escape", "close tab"] as const) {
    // @covers AC-UI-WORKSPACE-APPS-004.1
    test(`send: delivers once without taking over after ${action}`, async ({
      testPage,
      apiClient,
      seedData,
    }) => {
      const { workspaceId } = seedData;
      await setKanban(testPage, workspaceId);
      const other =
        action === "workspace" ? await apiClient.createWorkspace("Alternate workspace") : null;
      if (other) await setKanban(testPage, other.id);
      // The fixture page owns cleanup even when the sending tab closes.
      const page = action === "close tab" ? await testPage.context().newPage() : testPage;
      if (page !== testPage)
        await page.addInitScript(() => localStorage.setItem("kandev.onboarding.completed", "true"));
      await page.goto(homeUrl(workspaceId));
      const home = page.getByTestId("workspace-home");
      const editor = home.getByTestId("task-description-input");
      const prompt = "Keep the original message after " + action;
      await editor.fill(prompt);
      await selectAgentIfNeeded(home, page);
      const start = await holdHomeStart(page);
      await home.getByTestId("quick-chat-send").click();
      await start.request;
      if (action === "settings") {
        await page.getByTestId("sidebar-settings-gear").click();
        await expect(page).toHaveURL(/\/settings\//);
      } else if (other) {
        await switchWorkspace(page, other.id, false);
        await editor.fill("Another draft");
      } else if (action === "escape") {
        await page.keyboard.press("Escape");
      }
      const destination = page.url();
      const sessionId = await start.release();
      if (action === "close tab") await page.close();
      await expectOpeningMessage(apiClient, sessionId, prompt);
      expect(start.count()).toBe(1);
      if (action === "close tab") return;
      await expect(page).toHaveURL(destination);
      await expect(page.getByRole("dialog", { name: "Quick Chat" })).toHaveCount(0);
      if (other) {
        await expect(editor).toHaveValue("Another draft");
        await expect(editor).toBeFocused();
      }
      if (action === "escape") await expect(editor).toHaveValue("");
    });
  }
}

function registerReturningStarts() {
  for (const hold of ["request", "response"]) {
    // @covers AC-UI-WORKSPACE-APPS-004.1
    test(`send: returns to Home while the ${hold} is pending`, async ({
      testPage: page,
      apiClient,
      seedData,
    }) => {
      const { workspaceId } = seedData;
      await setKanban(page, workspaceId);
      await page.goto(homeUrl(workspaceId));
      const home = page.getByTestId("workspace-home");
      const editor = home.getByTestId("task-description-input");
      const prompt = "Return during " + hold;
      await editor.fill(prompt);
      await selectAgentIfNeeded(home, page);
      let release!: () => void;
      const gate = new Promise<void>((resolve) => {
        release = resolve;
      });
      const sessions: string[] = [];
      let starts = 0;
      await page.route("**/api/v1/workspaces/*/quick-chat", async (route) => {
        if (route.request().method() !== "POST") return route.continue();
        starts++;
        if (hold === "request") await gate;
        const response = await route.fetch();
        sessions.push((await response.json()).session_id);
        if (hold === "response") await gate;
        await route.fulfill({ response });
      });
      await home.getByTestId("quick-chat-send").click();
      await expect.poll(() => (hold === "request" ? starts : sessions.length)).toBe(1);
      await page.getByTestId("sidebar-settings-gear").click();
      await expect(page).toHaveURL(/\/settings\//);
      await page.getByRole("link", { name: "Home", exact: true }).click();
      await expect(editor).toBeVisible();
      release();
      await expect.poll(() => sessions.length).toBe(1);
      await expectOpeningMessage(apiClient, sessions[0]!, prompt);
      await expect(editor).toHaveValue("");
      await expect(editor).toBeEditable();
      await expect(home.getByTestId("quick-chat-creation-retry")).toHaveCount(0);
      await expect(page.getByRole("dialog", { name: "Quick Chat" })).toHaveCount(0);
      expect(starts).toBe(1);
    });
  }
}
