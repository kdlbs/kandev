import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import fs from "node:fs";
import path from "node:path";
import {
  expect,
  type Browser,
  type BrowserContext,
  type Locator,
  type Page,
} from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import type { BackendContext } from "../../fixtures/backend";
import {
  applyDraft,
  applyDraftForApproval,
  createSoloChat,
  createSoloWorkspace,
  getCardState,
  openSoloHome,
  sendAgentCommand,
  seedSoloTasks,
  setupSoloAdmin,
  type SoloChat,
} from "../../helpers/chat-plugin-solo";
import { setPageFromChat } from "../../helpers/chat-plugin-card-pages";

const ADMIN = {
  email: "card-kit-browser@demo.dev",
  password: "adminpass123",
  displayName: "Card Kit Owner",
};

type CardKitState = {
  backend: BackendContext;
  desktopContext: BrowserContext;
  phoneContext: BrowserContext;
  desktopPage: Page;
  phonePage: Page;
  workspaceId: string;
  profileId: string;
  board: SoloChat;
  todo?: SoloChat;
  notes?: SoloChat;
  summary?: SoloChat;
};

type Theme = "light" | "dark";
type DeviceName = "desktop" | "phone";
type CaptureOptions = { title?: string; live?: boolean };

const AFFECTED_PHONE_SCREENSHOT_STATES = new Set([
  "board-adding",
  "board-tasks",
  "board-move-error",
]);

let shared: CardKitState | undefined;

function shouldWriteScreenshot(device: DeviceName, name: string): boolean {
  if (process.env.KANDEV_E2E_SCREENSHOT_AFFECTED_PHONE_ONLY !== "1") return true;
  return device === "phone" && AFFECTED_PHONE_SCREENSHOT_STATES.has(name);
}

function screenshotDirectory(): string {
  const configured = process.env.KANDEV_E2E_SCREENSHOT_DIR;
  const directory = path.resolve(configured ?? test.info().outputPath());
  fs.mkdirSync(directory, { recursive: true });
  return directory;
}

function deferred(): { promise: Promise<void>; resolve: () => void; isResolved: () => boolean } {
  let resolved = false;
  let resolve!: () => void;
  const promise = new Promise<void>((complete) => {
    resolve = () => {
      resolved = true;
      complete();
    };
  });
  return { promise, resolve, isResolved: () => resolved };
}

function requiredState(): CardKitState {
  if (!shared) throw new Error("card kit browser state was not initialized");
  return shared;
}

async function newBrowserState(browser: Browser, backend: BackendContext): Promise<CardKitState> {
  await backend.restart({
    KANDEV_FEATURES_AUTH: "true",
    ...WORKBENCH_ENV,
    KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "card-kit-browser.db"),
  });
  const desktopContext = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  await desktopContext.addInitScript(() => {
    localStorage.setItem("kandev.onboarding.completed", "true");
    localStorage.setItem("theme", "light");
  });
  await setupSoloAdmin(desktopContext, backend, ADMIN);
  const workspace = await createSoloWorkspace(desktopContext, backend, "Card kit browser");
  await seedSoloTasks(desktopContext, backend, workspace.workspaceId, []);
  const workflowsResponse = await desktopContext.request.get(
    `${backend.baseUrl}/api/v1/workflows?workspace_id=${workspace.workspaceId}`,
  );
  expect(workflowsResponse.ok(), await workflowsResponse.text()).toBeTruthy();
  const workflows = (await workflowsResponse.json()) as { workflows: Array<{ id: string }> };
  for (const workflow of workflows.workflows) {
    const stepsResponse = await desktopContext.request.get(
      `${backend.baseUrl}/api/v1/workflows/${workflow.id}/workflow/steps`,
    );
    expect(stepsResponse.ok(), await stepsResponse.text()).toBeTruthy();
    const { steps } = (await stepsResponse.json()) as {
      steps: Array<{ id: string; name: string }>;
    };
    const backlog = steps.find((step) => step.name === "Backlog");
    if (backlog) {
      const updated = await desktopContext.request.put(
        `${backend.baseUrl}/api/v1/workflow/steps/${backlog.id}`,
        { data: { id: backlog.id, is_start_step: true } },
      );
      expect(updated.ok(), await updated.text()).toBeTruthy();
    }
  }
  const board = await createSoloChat(
    desktopContext,
    backend,
    workspace.workspaceId,
    workspace.profileId,
    { recipe: "board", title: "Task board" },
  );
  const phoneContext = await browser.newContext({
    viewport: { width: 390, height: 844 },
    deviceScaleFactor: 2,
    isMobile: true,
    hasTouch: true,
    storageState: await desktopContext.storageState(),
  });
  await phoneContext.addInitScript(() => {
    localStorage.setItem("kandev.onboarding.completed", "true");
  });
  const desktopPage = await openSoloHome(desktopContext, backend, workspace.workspaceId);
  const phonePage = await phoneContext.newPage();
  await phonePage.goto(`${backend.frontendUrl}/?workspaceId=${workspace.workspaceId}`);
  await expect(phonePage.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
  desktopPage.setDefaultTimeout(5_000);
  phonePage.setDefaultTimeout(5_000);
  desktopPage.setDefaultNavigationTimeout(15_000);
  phonePage.setDefaultNavigationTimeout(15_000);
  return {
    backend,
    desktopContext,
    phoneContext,
    desktopPage,
    phonePage,
    workspaceId: workspace.workspaceId,
    profileId: workspace.profileId,
    board,
  };
}

async function setTheme(page: Page, device: DeviceName, theme: Theme): Promise<void> {
  const dark = await page.evaluate(() => document.documentElement.classList.contains("dark"));
  if (dark !== (theme === "dark")) {
    const target = theme === "dark" ? "Switch to Dark Mode" : "Switch to Light Mode";
    if (device === "phone") {
      await page.getByTestId("app-nav-trigger").tap();
      await page.getByTestId("mobile-theme-toggle-button").tap();
      await page.keyboard.press("Escape");
    } else {
      await page.getByRole("button", { name: target, exact: true }).click();
    }
  }
  await page.waitForFunction(
    (requested) => document.documentElement.classList.contains("dark") === (requested === "dark"),
    theme,
  );
  await page.evaluate(
    () =>
      new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))),
  );
}

async function setOpenCardTheme(page: Page, theme: Theme): Promise<void> {
  await page.evaluate((requested) => {
    localStorage.setItem("theme", requested);
    document.documentElement.classList.toggle("dark", requested === "dark");
  }, theme);
  await page.waitForFunction(
    (requested) => document.documentElement.classList.contains("dark") === (requested === "dark"),
    theme,
  );
  await page.evaluate(
    () =>
      new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))),
  );
}

async function cardPanel(page: Page, title: string, device: DeviceName): Promise<Locator> {
  if (device === "desktop") {
    const panel = page.getByTestId("chat-card-panel").filter({ hasText: title }).first();
    await expect(panel).toBeVisible();
    return panel;
  }
  const fullView = page.getByTestId("chat-card-full-view");
  if (await fullView.isVisible()) {
    const current = fullView.getByTestId("chat-card-panel").filter({ hasText: title }).first();
    if (await current.isVisible()) return current;
    await fullView.getByRole("button", { name: "Back", exact: true }).tap();
    await expect(fullView).toHaveCount(0);
  }
  const row = page.getByTestId("chat-card-row").filter({ hasText: title }).first();
  if (await row.isVisible()) {
    await row.tap();
    await expect(fullView).toBeVisible();
    const panel = fullView.getByTestId("chat-card-panel").filter({ hasText: title }).first();
    await expect(panel).toBeVisible();
    return panel;
  }
  const approvalPanel = page.getByTestId("chat-card-panel").filter({ hasText: title }).first();
  await expect(approvalPanel).toBeVisible();
  return approvalPanel;
}

async function livePhoneCardPanel(page: Page, title: string): Promise<Locator> {
  const fullView = page.getByTestId("chat-card-full-view");
  if (await fullView.isVisible()) {
    const current = fullView.getByTestId("chat-card-panel").filter({ hasText: title }).first();
    if (await current.isVisible()) return current;
    await fullView.getByRole("button", { name: "Back", exact: true }).tap();
    await expect(fullView).toHaveCount(0);
  }
  const row = page.getByTestId("chat-card-row").filter({ hasText: title }).first();
  await expect(row).toBeVisible();
  await row.tap();
  await expect(fullView).toBeVisible();
  const panel = fullView.getByTestId("chat-card-panel").filter({ hasText: title }).first();
  await expect(panel).toBeVisible();
  return panel;
}

async function reopenPhonePage(state: CardKitState): Promise<void> {
  if (!state.phonePage.isClosed()) await state.phonePage.close();
  const page = await state.phoneContext.newPage();
  await page.goto(`${state.backend.frontendUrl}/?workspaceId=${state.workspaceId}`);
  await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
  page.setDefaultTimeout(5_000);
  page.setDefaultNavigationTimeout(15_000);
  state.phonePage = page;
}

async function capturePanel(
  page: Page,
  panel: Locator,
  device: DeviceName,
  name: string,
  options: CaptureOptions = {},
): Promise<void> {
  const { title, live = false } = options;
  const directory = screenshotDirectory();
  const width = device === "phone" ? 390 : 1440;
  const writeScreenshots = shouldWriteScreenshot(device, name);
  for (const theme of ["light", "dark"] as const) {
    const fullView = page.getByTestId("chat-card-full-view");
    if (device === "phone" && (await fullView.isVisible())) {
      await setOpenCardTheme(page, theme);
    } else {
      await setTheme(page, device, theme);
    }
    let target = panel;
    if (device === "phone" && title && live) {
      target = await livePhoneCardPanel(page, title);
    } else if (device === "phone" && title) {
      target = page.getByTestId("chat-card-panel").filter({ hasText: title }).first();
      await expect(target).toBeVisible();
    }
    await target.scrollIntoViewIfNeeded();
    if (writeScreenshots) {
      await page.screenshot({
        path: path.join(directory, `${device}-${width}-${theme}-${name}.png`),
        animations: "disabled",
        fullPage: true,
        scale: "css",
      });
      await target.screenshot({
        path: path.join(directory, `${device}-${width}-${theme}-${name}-card.png`),
        animations: "disabled",
        scale: "css",
      });
    }
  }
  if (device === "phone") {
    await expect
      .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
      .toBe(true);
  }
}

async function expectTouchHeight(control: Locator): Promise<void> {
  await expect
    .poll(() => control.evaluate((element) => element.getBoundingClientRect().height))
    .toBeGreaterThanOrEqual(44);
}

async function expectSharedTouchFace(control: Locator): Promise<void> {
  const metrics = await control.evaluate((element) => {
    const style = getComputedStyle(element);
    return {
      height: element.getBoundingClientRect().height,
      borderTopWidth: style.borderTopWidth,
      borderBottomWidth: style.borderBottomWidth,
    };
  });
  expect(metrics.height).toBeGreaterThanOrEqual(44);
  expect(metrics.borderTopWidth).toBe("6px");
  expect(metrics.borderBottomWidth).toBe("6px");
}

async function activate(page: Page, device: DeviceName, control: Locator): Promise<void> {
  if (device === "phone") await control.tap();
  else await control.click();
}

async function allowCard(panel: Locator, page: Page, device: DeviceName): Promise<void> {
  await activate(page, device, panel.getByRole("button", { name: "Allow", exact: true }));
}

async function expectSavedValue(
  state: CardKitState,
  chat: SoloChat,
  key: string,
  expected: unknown,
): Promise<void> {
  await expect
    .poll(
      async () => {
        const current = await getCardState(state.desktopContext, state.backend, state.workspaceId);
        return current.cards?.find((card) => card.id === chat.draftId)?.saved?.[key];
      },
      { timeout: 15_000 },
    )
    .toEqual(expected);
}

async function workspaceTask(
  state: CardKitState,
  title: string,
): Promise<{ id: string; workflow_step_id?: string } | undefined> {
  const response = await state.desktopContext.request.get(
    `${state.backend.baseUrl}/api/v1/workspaces/${state.workspaceId}/tasks`,
  );
  expect(response.ok(), await response.text()).toBeTruthy();
  const body = (await response.json()) as {
    tasks: Array<{ id: string; title: string; workflow_step_id?: string }>;
  };
  return body.tasks.find((task) => task.title === title);
}

async function waitForLiveCard(state: CardKitState, chat: SoloChat, title: string): Promise<void> {
  let observed = "no state";
  try {
    await expect
      .poll(
        async () => {
          const current = await getCardState(
            state.desktopContext,
            state.backend,
            state.workspaceId,
          );
          observed = JSON.stringify(current);
          const card = current.cards?.find((entry) => entry.id === chat.draftId) ?? current;
          return Boolean(card.card?.title === title && !card.pending);
        },
        { timeout: 8_000, message: `${title} should be live after Allow` },
      )
      .toBe(true);
  } catch (error) {
    throw new Error(`${title} did not become live. Last card state: ${observed}`, { cause: error });
  }
}

async function prepareCard(
  state: CardKitState,
  recipe: "todo" | "notes" | "summary",
  title: string,
): Promise<SoloChat> {
  const chat = await createSoloChat(
    state.desktopContext,
    state.backend,
    state.workspaceId,
    state.profileId,
    { recipe, title },
  );
  if (recipe === "summary") {
    await applyDraftForApproval(state.desktopPage, state.backend, chat, title, chat.source);
  } else {
    await applyDraft(state.desktopPage, state.backend, chat, title, chat.source);
  }
  return chat;
}

test.describe.serial("home card kit browser journeys", () => {
  test.beforeAll(async ({ browser, backend }) => {
    test.setTimeout(180_000);
    shared = await newBrowserState(browser, backend);
  });

  test.afterAll(async () => {
    if (!shared) return;
    await shared.desktopContext.close();
    await shared.phoneContext.close();
    await shared.backend.restart();
    shared = undefined;
  });

  test("shows task abilities and an empty board before any task action", async () => {
    test.setTimeout(120_000);
    const state = requiredState();
    const boardChat = state.board;
    await applyDraftForApproval(
      state.desktopPage,
      state.backend,
      boardChat,
      "Task board",
      boardChat.source,
    );
    const desktopPanel = await cardPanel(state.desktopPage, "Task board", "desktop");
    const phonePanel = await cardPanel(state.phonePage, "Task board", "phone");
    await expect(
      desktopPanel.getByText("Read your tasks and workflows in this workspace.", { exact: true }),
    ).toBeVisible();
    await expect(
      desktopPanel.getByText(
        "Create and move tasks. Moving a task can start its agent if that step is set up to do so.",
        { exact: true },
      ),
    ).toBeVisible();
    await expect(phonePanel.getByRole("button", { name: "Allow", exact: true })).toBeVisible();
    await expectTouchHeight(phonePanel.getByRole("button", { name: "Allow", exact: true }));
    await expectTouchHeight(phonePanel.getByRole("button", { name: "Not now", exact: true }));
    await capturePanel(state.desktopPage, desktopPanel, "desktop", "allow");
    await capturePanel(state.phonePage, phonePanel, "phone", "allow", { title: "Task board" });

    await state.phonePage.close();
    await allowCard(desktopPanel, state.desktopPage, "desktop");
    await waitForLiveCard(state, boardChat, "Task board");
    await expect(desktopPanel.getByText("No open tasks", { exact: true })).toBeVisible();
    await expect(
      desktopPanel.getByRole("button", { name: "Add task", exact: true }),
    ).toBeDisabled();
    await capturePanel(state.desktopPage, desktopPanel, "desktop", "board-empty");
    await reopenPhonePage(state);
    const mobileBoard = await livePhoneCardPanel(state.phonePage, "Task board");
    await expect(mobileBoard.getByText("No open tasks", { exact: true })).toBeVisible();
    await capturePanel(state.phonePage, mobileBoard, "phone", "board-empty", {
      title: "Task board",
      live: true,
    });
  });

  test("keeps to-do values after refresh and card Undo, and retains failed edits", async () => {
    test.setTimeout(180_000);
    const state = requiredState();
    const todo = await prepareCard(state, "todo", "Daily to-dos");
    state.todo = todo;
    const desktopPanel = await cardPanel(state.desktopPage, "Daily to-dos", "desktop");
    await expect(desktopPanel.getByRole("button", { name: "Allow", exact: true })).toHaveCount(0);
    await state.phonePage.close();
    await waitForLiveCard(state, todo, "Daily to-dos");
    await expect(desktopPanel.getByText("No to-dos yet", { exact: true })).toBeVisible();
    await reopenPhonePage(state);
    const livePhoneTodo = await livePhoneCardPanel(state.phonePage, "Daily to-dos");
    await capturePanel(state.desktopPage, desktopPanel, "desktop", "todo-empty");
    await capturePanel(state.phonePage, livePhoneTodo, "phone", "todo-empty", {
      title: "Daily to-dos",
      live: true,
    });

    await desktopPanel.getByRole("textbox", { name: "To-do" }).fill("Buy milk");
    await activate(state.desktopPage, "desktop", desktopPanel.getByRole("button", { name: "Add" }));
    await expect(desktopPanel.getByRole("checkbox", { name: "Buy milk" })).toBeVisible();
    await desktopPanel.getByRole("textbox", { name: "To-do" }).fill("Call Sam");
    await activate(state.desktopPage, "desktop", desktopPanel.getByRole("button", { name: "Add" }));
    await expect(desktopPanel.getByRole("checkbox", { name: "Call Sam" })).toBeVisible();
    const savedTodo = {
      items: [
        { id: "1", text: "Buy milk", done: false },
        { id: "2", text: "Call Sam", done: false },
      ],
      nextId: 3,
    };
    await expectSavedValue(state, todo, "todo.items", savedTodo);
    const phoneTodo = await livePhoneCardPanel(state.phonePage, "Daily to-dos");
    await expect(phoneTodo.getByRole("checkbox", { name: "Buy milk" })).toBeVisible();
    await expectTouchHeight(phoneTodo.getByRole("textbox", { name: "To-do" }));
    await expectTouchHeight(phoneTodo.getByRole("button", { name: "Add", exact: true }));
    await expectTouchHeight(
      phoneTodo.getByRole("checkbox", { name: "Buy milk" }).locator("xpath=.."),
    );
    await expectTouchHeight(phoneTodo.getByText("Buy milk", { exact: true }));
    await expectTouchHeight(phoneTodo.getByRole("button", { name: "Remove" }).first());
    await activate(state.phonePage, "phone", phoneTodo.getByRole("checkbox", { name: "Buy milk" }));
    await expect(desktopPanel.getByText("1 of 2 done", { exact: true })).toBeVisible();
    await capturePanel(state.desktopPage, desktopPanel, "desktop", "todo-filled");
    await capturePanel(state.phonePage, phoneTodo, "phone", "todo-filled", {
      title: "Daily to-dos",
      live: true,
    });

    const secondTab = await openSoloHome(state.desktopContext, state.backend, state.workspaceId);
    secondTab.setDefaultTimeout(5_000);
    const secondTabTodo = await cardPanel(secondTab, "Daily to-dos", "desktop");
    await expect(secondTabTodo.getByRole("checkbox", { name: "Buy milk" })).toBeVisible();
    await expect(secondTabTodo.getByText("1 of 2 done", { exact: true })).toBeVisible();
    await secondTab.close();

    await reopenPhonePage(state);
    const reloadedPhoneTodo = await livePhoneCardPanel(state.phonePage, "Daily to-dos");
    await expect(reloadedPhoneTodo.getByRole("checkbox", { name: "Buy milk" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    await expect(reloadedPhoneTodo.getByRole("checkbox", { name: "Call Sam" })).toBeVisible();
    const removeItem = desktopPanel.getByRole("button", { name: "Remove" }).nth(1);
    await activate(state.desktopPage, "desktop", removeItem);
    await expect(desktopPanel.getByRole("checkbox", { name: "Call Sam" })).toHaveCount(0);
    await desktopPanel.getByRole("button", { name: "Card actions" }).click();
    await state.desktopPage.getByRole("menuitem", { name: "Remove" }).click();
    await expect(state.desktopPage.getByText("Card removed", { exact: true })).toBeVisible();
    const removedPanel = state.desktopPage
      .getByTestId("chat-card-panel")
      .filter({ hasText: "Card removed" })
      .first();
    await state.phonePage.close();
    await removedPanel.getByRole("button", { name: "Undo" }).click();
    await waitForLiveCard(state, todo, "Daily to-dos");
    await reopenPhonePage(state);
    const restoredPanel = await cardPanel(state.desktopPage, "Daily to-dos", "desktop");
    await expect(restoredPanel.getByRole("checkbox", { name: "Buy milk" })).toBeVisible();
    await expect(restoredPanel.getByRole("checkbox", { name: "Call Sam" })).toHaveCount(0);

    await failTodoSave(state.desktopPage, restoredPanel, "Buy milk", "desktop");
    const restoredPhone = await livePhoneCardPanel(state.phonePage, "Daily to-dos");
    await failTodoSave(state.phonePage, restoredPhone, "Buy milk", "phone");
  });

  test("rebases concurrent chat and browser edits on open cards and protects data undo", async () => {
    test.setTimeout(180_000);
    const state = requiredState();
    const todo = state.todo;
    expect(todo).toBeTruthy();
    await state.desktopPage.reload();
    await expect(state.desktopPage.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
    await reopenPhonePage(state);
    const desktopTodo = await cardPanel(state.desktopPage, "Daily to-dos", "desktop");
    const phoneTodo = await livePhoneCardPanel(state.phonePage, "Daily to-dos");
    await expect(desktopTodo.getByRole("checkbox", { name: "Buy milk" })).toHaveAttribute(
      "aria-checked",
      "true",
    );

    await desktopTodo.getByRole("textbox", { name: "To-do" }).fill("Eggs");
    await activate(state.desktopPage, "desktop", desktopTodo.getByRole("button", { name: "Add" }));
    await expect(desktopTodo.getByRole("checkbox", { name: "Eggs" })).toBeVisible();
    const before = {
      items: [
        { id: "1", text: "Buy milk", done: true },
        { id: "3", text: "Eggs", done: false },
      ],
      nextId: 4,
    };
    await expectSavedValue(state, todo!, "todo.items", before);
    await expect(phoneTodo.getByRole("checkbox", { name: "Eggs" })).toBeVisible();
    await capturePanel(state.desktopPage, desktopTodo, "desktop", "data-before");
    await capturePanel(state.phonePage, phoneTodo, "phone", "data-before", {
      title: "Daily to-dos",
      live: true,
    });
    await setPageFromChat(state.desktopPage, state.backend, todo!, true);
    const secondTab = await state.desktopContext.newPage();
    secondTab.setDefaultTimeout(5_000);
    await secondTab.goto(`${state.backend.frontendUrl}/pages/${todo!.draftId}`);
    await expect(secondTab).toHaveURL(new RegExp(`/pages/${todo!.draftId}$`));
    const secondTabTodo = secondTab.getByTestId("chat-card-page-frame");
    const pagePhoneTab = await state.phoneContext.newPage();
    pagePhoneTab.setDefaultTimeout(5_000);
    pagePhoneTab.setDefaultNavigationTimeout(15_000);
    await pagePhoneTab.goto(`${state.backend.frontendUrl}/pages/${todo!.draftId}`);
    await expect(pagePhoneTab).toHaveURL(new RegExp(`/pages/${todo!.draftId}$`));
    const desktopPageTodo = secondTabTodo;
    const phonePageTodo = pagePhoneTab.getByTestId("chat-card-page-frame");
    await expect(desktopPageTodo).toBeVisible();
    await expect(phonePageTodo).toBeVisible();
    await capturePanel(secondTab, desktopPageTodo, "desktop", "data-before-page");
    await capturePanel(pagePhoneTab, phonePageTodo, "phone", "data-before-page");

    const requestSeen = deferred();
    const releaseRequest = deferred();
    let blocked = false;
    await state.desktopPage.route("**/api/plugins/chat-card/v1/data", async (route) => {
      if (!blocked && route.request().method() === "POST") {
        blocked = true;
        requestSeen.resolve();
        await releaseRequest.promise;
      }
      await route.continue();
    });
    try {
      await desktopTodo.getByRole("textbox", { name: "To-do" }).fill("Oats");
      await activate(
        state.desktopPage,
        "desktop",
        desktopTodo.getByRole("button", { name: "Add", exact: true }),
      );
      await expect.poll(requestSeen.isResolved, { timeout: 5_000 }).toBe(true);
      await requestSeen.promise;
      await expect(desktopTodo.getByRole("checkbox", { name: "Oats" })).toBeDisabled();
      await expect(desktopTodo.getByRole("button", { name: "Remove" }).last()).toBeDisabled();
      await expect(desktopTodo.getByRole("checkbox", { name: "Eggs" })).toBeEnabled();
      await activate(
        state.desktopPage,
        "desktop",
        desktopTodo.getByRole("checkbox", { name: "Eggs" }),
      );
      await expect(desktopTodo.getByRole("checkbox", { name: "Oats" })).toBeVisible();
      await expect(desktopTodo.getByRole("checkbox", { name: "Eggs" })).toHaveAttribute(
        "aria-checked",
        "true",
      );

      await activate(
        secondTab,
        "desktop",
        secondTabTodo.getByRole("checkbox", { name: "Buy milk" }),
      );
      const withTabEdit = {
        items: [
          { id: "1", text: "Buy milk", done: false },
          { id: "3", text: "Eggs", done: false },
        ],
        nextId: 4,
      };
      await expectSavedValue(state, todo!, "todo.items", withTabEdit);
      const read = (await sendAgentCommand(
        state.desktopPage,
        state.backend,
        todo!,
        "read_home_card_data_kandev",
        {
          id: todo!.draftId,
        },
      )) as {
        source: string;
        selection: number;
        changed: number;
        digest: string;
        values: Record<string, { value: unknown; revision: number }>;
      };
      expect(read.source).toContain("setTodo((previous)");
      const current = read.values["todo.items"];
      expect(current.revision).toBeGreaterThan(0);
      const currentList = current.value as typeof before;
      const chatList = {
        items: [
          ...currentList.items,
          { id: String(currentList.nextId), text: "Milk", done: false },
        ],
        nextId: currentList.nextId + 1,
      };
      await sendAgentCommand(
        state.desktopPage,
        state.backend,
        todo!,
        "change_home_card_data_kandev",
        {
          id: todo!.draftId,
          selection: read.selection,
          changed: read.changed,
          digest: read.digest,
          changes: [{ key: "todo.items", revision: current.revision, value: chatList }],
        },
      );
      await expect(phoneTodo.getByRole("checkbox", { name: "Milk", exact: true })).toBeVisible();
      await expect(secondTab.getByRole("checkbox", { name: "Milk", exact: true })).toBeVisible();
      await expect(pagePhoneTab.getByRole("checkbox", { name: "Milk", exact: true })).toBeVisible();
      await expect(desktopTodo.getByRole("checkbox", { name: "Oats" })).toBeVisible();
      await expect(desktopTodo.getByRole("checkbox", { name: "Eggs" })).toHaveAttribute(
        "aria-checked",
        "true",
      );
      releaseRequest.resolve();
      const merged = {
        items: [
          { id: "1", text: "Buy milk", done: false },
          { id: "3", text: "Eggs", done: true },
          { id: "4", text: "Milk", done: false },
          { id: "5", text: "Oats", done: false },
        ],
        nextId: 6,
      };
      await expectSavedValue(state, todo!, "todo.items", merged);
      await expect(desktopTodo.getByRole("checkbox", { name: "Oats" })).toBeEnabled();
      await expect(desktopTodo.getByRole("checkbox", { name: "Eggs" })).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await expect(phoneTodo.getByRole("checkbox", { name: "Milk", exact: true })).toBeVisible();
      await expect(phoneTodo.getByRole("checkbox", { name: "Eggs" })).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await expect(phoneTodo.getByRole("checkbox", { name: "Oats" })).toBeVisible();
      await expect(secondTab.getByRole("checkbox", { name: "Milk", exact: true })).toBeVisible();
      await expect(pagePhoneTab.getByRole("checkbox", { name: "Milk", exact: true })).toBeVisible();
      await capturePanel(state.desktopPage, desktopTodo, "desktop", "data-after");
      await capturePanel(state.phonePage, phoneTodo, "phone", "data-after", {
        title: "Daily to-dos",
        live: true,
      });
      await capturePanel(secondTab, desktopPageTodo, "desktop", "data-after-page");
      await capturePanel(pagePhoneTab, phonePageTodo, "phone", "data-after-page");

      const currentState = await getCardState(
        state.desktopContext,
        state.backend,
        state.workspaceId,
      );
      const currentCard = currentState.cards?.find((card) => card.id === todo!.draftId);
      expect(currentCard?.card).toBeTruthy();
      const cardUndo = (await sendAgentCommand(
        state.desktopPage,
        state.backend,
        todo!,
        "undo_home_card_kandev",
        {
          requestId: `e2e-card-undo-${crypto.randomUUID()}`,
          id: todo!.draftId,
          baseSelection: currentCard!.revision,
        },
      )) as { useDataUndo?: boolean; arguments?: { id?: string; undo?: boolean } };
      expect(cardUndo.useDataUndo).toBe(true);
      expect(cardUndo.arguments).toEqual({
        id: todo!.draftId,
        undo: true,
        selection: expect.any(Number),
        changed: expect.any(Number),
        digest: expect.any(String),
      });

      const dataUndo = (await sendAgentCommand(
        state.desktopPage,
        state.backend,
        todo!,
        "change_home_card_data_kandev",
        {
          id: todo!.draftId,
          selection: read.selection,
          changed: read.changed,
          digest: read.digest,
          undo: true,
        },
      )) as {
        conflict?: boolean;
        message?: string;
        values?: Record<string, { value: unknown; revision: number }>;
      };
      expect(dataUndo.conflict).toBe(true);
      expect(dataUndo.message).toContain("todo.items");
      expect(dataUndo.values?.["todo.items"].value).toEqual(merged);
      expect(currentCard?.card?.title).toBe("Daily to-dos");
    } finally {
      releaseRequest.resolve();
      await Promise.all([secondTab.close(), pagePhoneTab.close()]);
      await state.desktopPage.unroute("**/api/plugins/chat-card/v1/data");
    }
  });

  test("shows board create pending, task rows and failed move on desktop and phone", async () => {
    test.setTimeout(180_000);
    const state = requiredState();
    const desktopPanel = await cardPanel(state.desktopPage, "Task board", "desktop");
    await withPendingCreate(state.desktopPage, desktopPanel, "Fix login", "desktop", () =>
      capturePanel(state.desktopPage, desktopPanel, "desktop", "board-adding"),
    );
    await expect(desktopPanel.getByText("Fix login", { exact: true })).toBeVisible();
    const phonePanel = await livePhoneCardPanel(state.phonePage, "Task board");
    await expect(phonePanel.getByText("Fix login", { exact: true })).toBeVisible();
    const taskBeforeMove = await workspaceTask(state, "Fix login");
    expect(taskBeforeMove?.workflow_step_id).toBeTruthy();
    await withPendingCreate(state.phonePage, phonePanel, "Review queue", "phone", () =>
      capturePanel(state.phonePage, phonePanel, "phone", "board-adding", {
        title: "Task board",
        live: true,
      }),
    );
    await expect(phonePanel.getByText("Review queue", { exact: true })).toBeVisible();
    await capturePanel(state.desktopPage, desktopPanel, "desktop", "board-tasks");
    await capturePanel(state.phonePage, phonePanel, "phone", "board-tasks", {
      title: "Task board",
      live: true,
    });
    await expectTouchHeight(phonePanel.getByRole("textbox", { name: "New task" }));
    await expectTouchHeight(phonePanel.getByRole("button", { name: "Add task", exact: true }));
    const nextStep = phonePanel.getByRole("button", { name: "Next step", exact: true }).first();
    await expectTouchHeight(nextStep);
    await expectSharedTouchFace(nextStep);

    await failBoardMove(state.desktopPage, desktopPanel, "desktop");
    await expect
      .poll(async () => (await workspaceTask(state, "Fix login"))?.workflow_step_id)
      .toBe(taskBeforeMove?.workflow_step_id);
    await failBoardMove(state.phonePage, phonePanel, "phone");
    await expect
      .poll(async () => (await workspaceTask(state, "Fix login"))?.workflow_step_id)
      .toBe(taskBeforeMove?.workflow_step_id);
    const fixLoginRow = desktopPanel.getByText("Fix login", { exact: true }).locator("xpath=../..");
    await activate(
      state.desktopPage,
      "desktop",
      fixLoginRow.getByRole("button", { name: "Next step", exact: true }),
    );
    await expect
      .poll(async () => (await workspaceTask(state, "Fix login"))?.workflow_step_id)
      .not.toBe(taskBeforeMove?.workflow_step_id);
  });

  test("preserves the latest note through a slow save and renders the summary", async () => {
    test.setTimeout(180_000);
    const state = requiredState();
    const notes = await prepareCard(state, "notes", "Project notes");
    state.notes = notes;
    const desktopNotes = await cardPanel(state.desktopPage, "Project notes", "desktop");
    await expect(desktopNotes.getByRole("button", { name: "Allow", exact: true })).toHaveCount(0);
    await reopenPhonePage(state);
    const phoneNotes = await livePhoneCardPanel(state.phonePage, "Project notes");
    await expect(desktopNotes.getByRole("textbox", { name: "Notes" })).toBeVisible();

    const noteRequestSeen = deferred();
    const releaseNoteRequest = deferred();
    let blocked = false;
    let noteRequests = 0;
    await state.desktopPage.route("**/api/plugins/chat-card/v1/data", async (route) => {
      if (!blocked && route.request().method() === "POST") {
        blocked = true;
        noteRequests += 1;
        noteRequestSeen.resolve();
        await releaseNoteRequest.promise;
      } else if (route.request().method() === "POST") {
        noteRequests += 1;
      }
      await route.continue();
    });
    const noteField = desktopNotes.getByRole("textbox", { name: "Notes" });
    try {
      await noteField.pressSequentially("First draft", { delay: 10 });
      await expect.poll(noteRequestSeen.isResolved, { timeout: 5_000 }).toBe(true);
      await noteRequestSeen.promise;
      expect(noteRequests).toBe(1);
      await noteField.fill("");
      await noteField.pressSequentially("Latest note stays here", { delay: 10 });
      await expect(noteField).toHaveValue("Latest note stays here");
      expect(await noteField.evaluate((element) => element === document.activeElement)).toBe(true);
      const readNotes = (await sendAgentCommand(
        state.desktopPage,
        state.backend,
        notes,
        "read_home_card_data_kandev",
        { id: notes.draftId },
      )) as {
        selection: number;
        changed: number;
        digest: string;
        values?: Record<string, { revision: number }>;
      };
      await sendAgentCommand(
        state.desktopPage,
        state.backend,
        notes,
        "change_home_card_data_kandev",
        {
          id: notes.draftId,
          selection: readNotes.selection,
          changed: readNotes.changed,
          digest: readNotes.digest,
          changes: [
            {
              key: "notes.text",
              revision: readNotes.values?.["notes.text"]?.revision ?? 0,
              value: "Chat draft",
            },
          ],
        },
      );
      await expect(noteField).toHaveValue("Latest note stays here");
      expect(await noteField.evaluate((element) => element === document.activeElement)).toBe(true);
    } finally {
      releaseNoteRequest.resolve();
    }
    await expectSavedValue(state, notes, "notes.text", "Latest note stays here");
    expect(noteRequests).toBe(2);
    await expect(noteField).toHaveValue("Latest note stays here");
    await expect(phoneNotes.getByRole("textbox", { name: "Notes" })).toHaveValue(
      "Latest note stays here",
    );

    await noteField.fill("Saved when the card closes");
    await desktopNotes.getByRole("button", { name: "Card actions" }).click();
    await state.desktopPage.getByRole("menuitem", { name: "Remove" }).click();
    await expect(state.desktopPage.getByText("Card removed", { exact: true })).toBeVisible();
    await expectSavedValue(state, notes, "notes.text", "Saved when the card closes");
    expect(noteRequests).toBe(3);
    const removedNotes = state.desktopPage
      .getByTestId("chat-card-panel")
      .filter({ hasText: "Card removed" })
      .first();
    await removedNotes.getByRole("button", { name: "Undo" }).click();
    await waitForLiveCard(state, notes, "Project notes");
    await expect(desktopNotes.getByRole("textbox", { name: "Notes" })).toHaveValue(
      "Saved when the card closes",
    );
    const restoredPhoneNotes = await livePhoneCardPanel(state.phonePage, "Project notes");
    await expect(restoredPhoneNotes.getByRole("textbox", { name: "Notes" })).toHaveValue(
      "Saved when the card closes",
    );
    await capturePanel(state.desktopPage, desktopNotes, "desktop", "notes");
    await capturePanel(state.phonePage, restoredPhoneNotes, "phone", "notes", {
      title: "Project notes",
      live: true,
    });

    const summary = await prepareCard(state, "summary", "Task summary");
    state.summary = summary;
    const summaryPanel = await cardPanel(state.desktopPage, "Task summary", "desktop");
    await state.phonePage.close();
    await allowCard(summaryPanel, state.desktopPage, "desktop");
    await waitForLiveCard(state, summary, "Task summary");
    await expect(summaryPanel.getByText("Total tasks", { exact: true })).toBeVisible();
    await capturePanel(state.desktopPage, summaryPanel, "desktop", "summary");
    await reopenPhonePage(state);
    const phoneSummary = await livePhoneCardPanel(state.phonePage, "Task summary");
    await expect(phoneSummary.getByText("Total tasks", { exact: true })).toBeVisible();
    await capturePanel(state.phonePage, phoneSummary, "phone", "summary", {
      title: "Task summary",
      live: true,
    });
  });
});

async function withPendingCreate(
  page: Page,
  panel: Locator,
  title: string,
  device: DeviceName,
  inspectPending: () => Promise<void>,
): Promise<void> {
  const requestSeen = deferred();
  const releaseRequest = deferred();
  const handler = async (route: import("@playwright/test").Route) => {
    if (route.request().method() === "POST") {
      requestSeen.resolve();
      await releaseRequest.promise;
    }
    await route.continue();
  };
  await page.route("**/api/v1/tasks", handler);
  try {
    await panel.getByRole("textbox", { name: "New task" }).fill(title);
    const submit = panel.getByRole("button", { name: "Add task", exact: true });
    const submitPromise = activate(page, device, submit);
    await expect.poll(requestSeen.isResolved, { timeout: 5_000 }).toBe(true);
    await requestSeen.promise;
    await expect(panel.getByRole("button", { name: "Adding…", exact: true })).toBeDisabled();
    await inspectPending();
    releaseRequest.resolve();
    await submitPromise;
  } finally {
    releaseRequest.resolve();
    await page.unroute("**/api/v1/tasks", handler);
  }
}

async function failTodoSave(
  page: Page,
  panel: Locator,
  item: string,
  device: DeviceName,
): Promise<void> {
  await page.route("**/api/plugins/chat-card/v1/data", (route) =>
    route.fulfill({ status: 500, contentType: "application/json", body: '{"error":"offline"}' }),
  );
  const checkbox = panel.getByRole("checkbox", { name: item });
  const expectedChecked = (await checkbox.getAttribute("aria-checked")) !== "true";
  await activate(page, device, checkbox);
  await expect(
    panel.getByText("Could not save. Your change is still on this card.", { exact: true }),
  ).toBeVisible();
  await expect(panel.getByRole("alert")).toHaveClass(/text-xs text-destructive/);
  await expect(checkbox).toHaveAttribute("aria-checked", String(expectedChecked));
  await capturePanel(page, panel, device, "todo-save-error", {
    title: "Daily to-dos",
    live: device === "phone",
  });
  await page.unroute("**/api/plugins/chat-card/v1/data");
}

async function failBoardMove(page: Page, panel: Locator, device: DeviceName): Promise<void> {
  await withPendingMove(page, panel, device, async () => {
    await expect(panel.getByRole("button", { name: "Moving…", exact: true })).toBeDisabled();
  });
  await expect(
    panel.getByText("Could not move the task. Open it to change its step.", { exact: true }),
  ).toBeVisible();
  await expect(panel.getByRole("alert")).toHaveClass(/text-xs text-destructive/);
  await expect(panel.getByRole("button", { name: "Next step", exact: true }).first()).toBeVisible();
  await capturePanel(page, panel, device, "board-move-error", {
    title: "Task board",
    live: device === "phone",
  });
}

async function withPendingMove(
  page: Page,
  panel: Locator,
  device: DeviceName,
  inspectPending: () => Promise<void>,
): Promise<void> {
  const requestSeen = deferred();
  const releaseRequest = deferred();
  const routeFinished = deferred();
  const handler = async (route: import("@playwright/test").Route) => {
    if (route.request().method() === "POST") {
      requestSeen.resolve();
      await releaseRequest.promise;
    }
    try {
      await route.fulfill({
        status: 500,
        contentType: "application/json",
        body: '{"error":"offline"}',
      });
    } finally {
      routeFinished.resolve();
    }
  };
  await page.route("**/api/v1/tasks/*/move", handler);
  try {
    await activate(
      page,
      device,
      panel.getByRole("button", { name: "Next step", exact: true }).first(),
    );
    await expect.poll(requestSeen.isResolved, { timeout: 5_000 }).toBe(true);
    await inspectPending();
  } finally {
    releaseRequest.resolve();
    await expect.poll(routeFinished.isResolved, { timeout: 5_000 }).toBe(true);
    await page.unroute("**/api/v1/tasks/*/move", handler);
  }
}
