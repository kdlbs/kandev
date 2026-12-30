import type { Page, Route, TestInfo } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { serializeInlineScriptJSON } from "../../helpers/inline-script-json";
import { waitForSessionDone } from "../../helpers/session";
import { uninstallFixturePlugin } from "../../helpers/plugin-fixture";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";
import { waitForAgentSessionInput } from "../chat/agent-message-comments-helpers";
import {
  createPluginTaskInput,
  installAndGrantTaskWrite,
  invokeExactTaskCreate,
} from "../plugins/managed-task-command-helpers";
import pseudoSettings from "../../../src/locales/pseudo/settings.json";

const SWITCH = "workspace-kanban-switch";
const HOME = "workspace-home";
const SAVE = "settings-floating-save";
const MENU = "app-nav-trigger";

const settingsPath = (id: string) => `/settings/workspaces/${id}`;
const homePath = (id: string) => `/?workspaceId=${encodeURIComponent(id)}`;
const workspaceApi = (id: string) => `/api/v1/workspaces/${id}`;

async function readWorkspace(page: Page, id: string) {
  const response = await page.request.get(workspaceApi(id));
  expect(response.ok()).toBe(true);
  return (await response.json()) as {
    updated_at: string;
    app_preferences?: { enabled?: { kanban?: boolean } };
  };
}

async function setKanban(page: Page, id: string, enabled: boolean) {
  const before = await readWorkspace(page, id);
  const response = await page.request.patch(workspaceApi(id), {
    data: {
      expected_updated_at: before.updated_at,
      app_preferences: { enabled: { kanban: enabled } },
    },
  });
  expect(response.ok()).toBe(true);
}

async function save(page: Page, id: string, expectedStatus: number) {
  const response = waitForHttp(page, "PATCH", new RegExp(`/api/v1/workspaces/${id}$`));
  await page
    .getByTestId(SAVE)
    .getByRole("button", { name: /^(Save changes|Retry save)$/ })
    .click();
  expect((await response).status()).toBe(expectedStatus);
}

async function expectNoOverflow(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true,
  );
}

async function capture(page: Page, info: TestInfo, file: string) {
  await page.screenshot({ path: info.outputPath(file), animations: "disabled", scale: "css" });
}

type ListingBootPayload = {
  initialState: {
    workspaces?: unknown;
    workflows?: { creationSteps?: unknown };
    kanban?: unknown;
    kanbanMulti?: unknown;
  };
  routeData?: { tasksPage?: unknown };
};

async function rewriteBootPayload(route: Route, modify: (payload: ListingBootPayload) => void) {
  const response = await route.fetch();
  const html = await response.text();
  const assignment = "window.__KANDEV_BOOT_PAYLOAD__=";
  const start = html.indexOf(assignment);
  expect(start).toBeGreaterThanOrEqual(0);
  const jsonStart = start + assignment.length;
  const end = html.indexOf(";</script>", jsonStart);
  expect(end).toBeGreaterThan(jsonStart);
  const payload = JSON.parse(html.slice(jsonStart, end)) as ListingBootPayload;
  modify(payload);
  await route.fulfill({
    response,
    body: `${html.slice(0, jsonStart)}${serializeInlineScriptJSON(payload)}${html.slice(end)}`,
  });
}

async function captureLayout(
  page: Page,
  info: TestInfo,
  id: string,
  {
    size,
    theme,
    mobile,
  }: {
    size: { width: number; height: number };
    theme: "light" | "dark";
    mobile: boolean;
  },
) {
  await page.setViewportSize(size);
  await page.evaluate((value) => localStorage.setItem("theme", value), theme);
  await setKanban(page, id, true);
  await page.goto(settingsPath(id));
  const toggle = page.getByTestId(SWITCH);
  await expect(toggle).toBeChecked();
  await page
    .getByTestId("workspace-apps-settings")
    .evaluate((element) => element.scrollIntoView({ block: "center" }));
  const suffix = `${size.width}x${size.height}-${theme}`;
  await expect(page.locator("html")).toHaveClass(new RegExp(`\\b${theme}\\b`));
  await expectNoOverflow(page);
  await capture(page, info, `settings-on-${suffix}.png`);
  await toggle.click();
  await expect(toggle).not.toBeChecked();
  const url = new RegExp(`/api/v1/workspaces/${id}$`);
  const before = await readWorkspace(page, id);
  const concurrentUpdate = await page.request.patch(workspaceApi(id), {
    data: { name: `Workspace ${suffix}`, expected_updated_at: before.updated_at },
  });
  expect(concurrentUpdate.ok()).toBe(true);
  const release = Promise.withResolvers<void>();
  const holdSave = async (route: Route) => {
    if (route.request().method() === "PATCH") await release.promise;
    await route.continue();
  };
  await page.route(url, holdSave);
  const saved = save(page, id, 409);
  try {
    await expect(page.getByTestId(SAVE)).toHaveAttribute("data-status", "saving");
    await capture(page, info, `settings-saving-${suffix}.png`);
  } finally {
    release.resolve();
    await saved;
    await page.unroute(url, holdSave);
  }
  await expect(page.getByRole("button", { name: "Retry save" })).toBeVisible();
  await expect(
    page.getByTestId("toast-message").filter({ hasText: "Failed to save workspace" }),
  ).toHaveCount(0, { timeout: 8_000 });
  await capture(page, info, `settings-error-${suffix}.png`);
  await save(page, id, 200);
  await expect(page.getByTestId(SAVE)).toHaveAttribute("data-status", "saved");
  await page.reload();
  await expect(toggle).not.toBeChecked();
  await page
    .getByTestId("workspace-apps-settings")
    .evaluate((element) => element.scrollIntoView({ block: "center" }));
  await capture(page, info, `settings-off-${suffix}.png`);
  await page.goto(homePath(id));
  await expect(page.getByTestId(HOME)).toBeVisible();
  await expect(page.getByTestId("topbar-phone-home")).toHaveCount(0);
  await expectNoOverflow(page);
  await capture(page, info, `home-${suffix}.png`);
  if (mobile) {
    await page.getByTestId(MENU).tap();
    const sheet = page.getByRole("dialog", { name: "Menu" });
    await expect(sheet.getByRole("link", { name: "Home", exact: true })).toBeVisible();
    await expect(sheet).toBeInViewport({ ratio: 0.98 });
    await expect(sheet.getByRole("link", { name: /^(Tasks|Threads)$/ })).toHaveCount(0);
    await capture(page, info, `menu-${suffix}.png`);
    const settings = sheet.getByRole("link", { name: "Settings", exact: true });
    await settings.scrollIntoViewIfNeeded();
    await expect(settings).toBeInViewport();
    await capture(page, info, `menu-settings-${suffix}.png`);
  } else {
    await page.keyboard.press(process.platform === "darwin" ? "Meta+k" : "Control+k");
    const palette = page.getByRole("dialog");
    await palette.getByRole("combobox").fill("Go to");
    await expect(palette.getByText("Go to Home", { exact: true })).toBeVisible();
    await expect(palette.getByText("Go to Archived Tasks", { exact: true })).toHaveCount(0);
    await capture(page, info, `palette-${suffix}.png`);
  }
}

export function workspaceAppsKanbanJourneys(mobile: boolean) {
  test.afterEach(async ({ testPage, seedData }) => {
    await setKanban(testPage, seedData.workspaceId, true);
  });

  // @covers AC-UI-WORKSPACE-APPS-001.1
  test("save retains an Off draft through a conflict and supports recovery", async ({
    testPage,
    apiClient,
    seedData,
  }, info) => {
    const id = seedData.workspaceId;
    await testPage.goto(settingsPath(id));
    const toggle = testPage.getByTestId(SWITCH);
    await expect(toggle).toBeChecked();
    if (mobile) {
      await toggle.tap();
    } else {
      await toggle.focus();
      await expect(toggle).toBeFocused();
      await toggle.press("Space");
    }
    await expect(toggle).not.toBeChecked();
    expect((await readWorkspace(testPage, id)).app_preferences?.enabled?.kanban).not.toBe(false);
    await apiClient.updateWorkspace(id, { name: "Workspace changed elsewhere" });
    await save(testPage, id, 409);
    await expect(toggle).not.toBeChecked();
    await expect(testPage.getByRole("button", { name: "Retry save" })).toBeVisible();
    await capture(testPage, info, "conflict.png");
    await save(testPage, id, 200);
    expect((await readWorkspace(testPage, id)).app_preferences?.enabled?.kanban).toBe(false);
    await testPage.reload();
    await expect(toggle).not.toBeChecked();
    await toggle.click();
    await save(testPage, id, 200);
    expect((await readWorkspace(testPage, id)).app_preferences?.enabled?.kanban).toBe(true);
  });

  // @covers AC-UI-WORKSPACE-APPS-001.2
  test("routes keep disabled listings scoped and omit board boot data", async ({
    testPage,
    apiClient,
    seedData,
  }, info) => {
    const id = seedData.workspaceId;
    const { settings } = await apiClient.getUserSettings();
    await apiClient.saveUserSettings({
      startup_page: "threads",
      sidebar_layout_state: {
        workspace_id: id,
        expected_revision: settings.sidebar_layouts_by_workspace?.[id]?.revision ?? 0,
        layout: {
          version: 1,
          revision: 0,
          nodes: [
            { id: "home", kind: "builtin", destination_id: "home", visible: true },
            { id: "new-task", kind: "builtin", destination_id: "new_task", visible: true },
          ],
        },
      },
    });
    await setKanban(testPage, id, false);
    for (const path of [
      homePath(id),
      `/unknown-workspace-path?workspaceId=${id}`,
      `/threads?workspace=${id}`,
      `/tasks?workspace=${id}&archive=archived`,
    ]) {
      await testPage.goto(path);
      await expect(testPage.getByTestId(HOME)).toBeVisible();
      const expected = path.startsWith("/unknown") ? path : homePath(id);
      await expect(testPage).toHaveURL((url) => url.pathname + url.search === expected);
      const payload = await testPage.evaluate(() => {
        const boot = (
          window as unknown as {
            __KANDEV_BOOT_PAYLOAD__: {
              initialState: Record<string, unknown>;
              routeData?: { tasksPage?: unknown };
            };
          }
        ).__KANDEV_BOOT_PAYLOAD__;
        return [boot.initialState.kanban, boot.initialState.kanbanMulti, boot.routeData?.tasksPage];
      });
      expect(payload.every((value) => value == null)).toBe(true);
    }
    await expect(testPage.getByTestId("workspace-home-composer")).toBeVisible();
    const shortcutModifier = process.platform === "darwin" ? "Meta" : "Control";
    await testPage.keyboard.press(`${shortcutModifier}+n`);
    await expect(testPage.getByTestId("create-task-dialog")).toHaveCount(0);
    const enabled = await apiClient.createWorkspace("Enabled workspace");
    if (mobile) await testPage.getByTestId(MENU).tap();
    const nav = mobile
      ? testPage.getByRole("dialog", { name: "Menu" })
      : testPage.getByTestId("app-sidebar");
    await expect(nav.getByRole("link", { name: "Home", exact: true })).toBeVisible();
    await expect(nav.getByRole("button", { name: "New Task", exact: true })).toHaveCount(0);
    const prefix = mobile ? "mobile" : "sidebar";
    await testPage.getByTestId(`${prefix}-workspace-trigger`).click();
    const enabledItem = testPage.getByTestId(`${prefix}-workspace-item-${enabled.id}`);
    await expect(enabledItem).toBeVisible();
    await capture(testPage, info, "workspace-picker.png");
    await enabledItem.click();
    await expect(testPage).toHaveURL(
      (url) => url.pathname === "/threads" && url.searchParams.get("workspace") === enabled.id,
    );
    await expect(testPage.getByTestId("threads-empty-state")).toBeVisible();
    await testPage.goBack();
    await expect(testPage.getByTestId(HOME)).toBeVisible();
    const surviving = (await apiClient.getUserSettings()).settings.sidebar_layouts_by_workspace?.[
      id
    ];
    expect(surviving?.nodes.find((node) => node.id === "new-task")?.visible).toBe(true);
  });

  // @covers AC-UI-WORKSPACE-APPS-001.2
  test("routes resolve Off on client-only entry without mounting Tasks", async ({
    testPage,
    seedData,
  }) => {
    const id = seedData.workspaceId;
    await setKanban(testPage, id, false);
    await testPage.route(
      (url) => url.pathname === "/tasks",
      (route) =>
        rewriteBootPayload(route, (payload) => {
          delete payload.initialState.workspaces;
          delete payload.initialState.workflows;
          delete payload.routeData;
        }),
    );
    const listingReads: string[] = [];
    testPage.on("request", (request) => {
      if (new URL(request.url()).pathname === "/api/v1/tasks") listingReads.push(request.url());
    });
    await testPage.goto(`/tasks?workspace=${id}`);
    await expect(testPage.getByTestId(HOME)).toBeVisible();
    expect(listingReads).toEqual([]);
  });

  // @covers AC-UI-WORKSPACE-APPS-001.3
  test("detail keeps explicit task and session links available while Off", async ({
    testPage,
    apiClient,
    seedData,
  }, info) => {
    test.setTimeout(60_000);
    const id = seedData.workspaceId;
    const task = await apiClient.createTaskWithAgent(
      id,
      "Direct task while Off",
      seedData.agentProfileId,
      {
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        description: "/e2e:simple-message",
      },
    );
    if (!task.session_id) throw new Error("Expected a task session");
    await waitForSessionDone(apiClient, task.id, task.session_id, "archive task after agent exits");
    await setKanban(testPage, id, false);
    for (const base of ["/t", "/tasks"]) {
      await testPage.goto(`${base}/${task.id}?sessionId=${task.session_id}`);
      await expect(testPage.getByTestId("session-chat")).toBeVisible();
    }
    await testPage.goto(`/threads?workspace=${id}&taskId=${task.id}&sessionId=${task.session_id}`);
    await expect(testPage).toHaveURL(
      (url) =>
        url.pathname === `/t/${task.id}` && url.searchParams.get("sessionId") === task.session_id,
    );
    await expect(testPage.getByTestId("session-chat")).toBeVisible();
    if (mobile) await expect(testPage.getByTestId("mobile-task-picker-trigger")).toHaveCount(0);
    await capture(testPage, info, "task-detail.png");
    await testPage.route(
      `**/api/v1/task-sessions/${task.session_id}`,
      (route) => route.fulfill({ status: 503, body: "Unavailable during this request" }),
      { times: 1 },
    );
    await testPage.goto(`/tasks?workspace=${id}&sessionId=${task.session_id}`, {
      waitUntil: "commit",
    });
    const retry = testPage.getByRole("button", { name: "Retry", exact: true });
    await expect(retry).toBeVisible();
    await retry.click();
    await expect(testPage).toHaveURL(
      (url) =>
        url.pathname === `/t/${task.id}` && url.searchParams.get("sessionId") === task.session_id,
    );
    await expect(testPage.getByTestId("session-chat")).toBeVisible();
    const returnHome = mobile
      ? testPage.getByRole("link", { name: "Task overview", exact: true })
      : testPage.getByRole("link", { name: "Kandev home", exact: true });
    await returnHome.click();
    await expect(testPage.getByTestId(HOME)).toBeVisible();
    await capture(testPage, info, "task-return.png");
    await testPage.goto(`/t/${task.id}?sessionId=${task.session_id}`);
    await expect(testPage.getByTestId("session-chat")).toBeVisible();
    await apiClient.archiveTask(task.id);
    await expect(testPage.getByTestId(HOME)).toBeVisible();

    const workflows = new WorkflowSettingsPage(testPage);
    await workflows.goto(id);
    const description = "Workflow settings stay available while Kanban is off";
    await workflows
      .workflowCard(seedData.workflowId)
      .getByLabel("Description", { exact: true })
      .fill(description);
    await workflows.saveChanges(mobile);
    const persisted = (await apiClient.listWorkflows(id)).workflows.find(
      (workflow) => workflow.id === seedData.workflowId,
    );
    expect(persisted?.description).toBe(description);

    await apiClient.saveUserSettings({ startup_page: "threads" });
    await setKanban(testPage, id, true);
    await testPage.goto(homePath(id));
    await expect(testPage).toHaveURL(
      (url) => url.pathname === "/threads" && url.searchParams.get("workspace") === id,
    );
    await expect(
      testPage.getByTestId("threads-board").or(testPage.getByTestId("threads-empty-state")),
    ).toBeVisible();
    await capture(testPage, info, "restored-listing.png");
  });

  // @covers AC-UI-WORKSPACE-APPS-001.3
  test("plugin reads creation context on cold and warm routes and can create while Off", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(120_000);
    const workspaceName = "Plugin creation context";
    const { id } = await apiClient.createWorkspace(workspaceName);
    const { workflows } = await apiClient.listWorkflows(id);
    const workflow = workflows[0] ?? (await apiClient.createWorkflow(id, "Plugin workflow"));
    const { steps } = await apiClient.listWorkflowSteps(workflow.id);
    const step =
      steps.toSorted((left, right) => left.position - right.position)[0] ??
      (await apiClient.createWorkflowStep(workflow.id, "Backlog", 0));
    expect((await readWorkspace(testPage, id)).app_preferences?.enabled?.kanban).toBeUndefined();
    await installAndGrantTaskWrite(testPage, apiClient, id);
    try {
      const pluginPath = `/plugins/e2e-hello?workspaceId=${encodeURIComponent(id)}`;
      const context = testPage.getByTestId("fixture-task-creation-context");
      for (const enabled of [undefined, true, false]) {
        if (enabled !== undefined) await setKanban(testPage, id, enabled);
        await testPage.goto(pluginPath);
        await expect(context).toHaveAttribute("data-workspace", id);
        await expect(context).toHaveAttribute("data-workflow", workflow.id);
        await expect(context).toHaveAttribute("data-step", step.id);
        const boot = await testPage.evaluate(() => {
          const { initialState } = (
            window as unknown as {
              __KANDEV_BOOT_PAYLOAD__: { initialState: Record<string, unknown> };
            }
          ).__KANDEV_BOOT_PAYLOAD__;
          return {
            board: initialState.kanban != null && initialState.kanbanMulti != null,
            steps: "creationSteps" in (initialState.workflows as Record<string, unknown>),
          };
        });
        expect(boot).toEqual({ board: enabled !== false, steps: true });
      }

      await testPage.route(
        (url) => url.pathname === "/" && url.searchParams.get("workspaceId") === id,
        (route) =>
          rewriteBootPayload(route, ({ initialState }) => {
            delete initialState.workflows?.creationSteps;
          }),
        { times: 1 },
      );
      await testPage.goto(homePath(id));
      await expect(testPage.getByTestId(HOME)).toBeVisible();
      const timeOrigin = await testPage.evaluate(() => performance.timeOrigin);
      if (mobile) await testPage.getByTestId(MENU).tap();
      const nav = mobile
        ? testPage.getByRole("dialog", { name: "Menu" })
        : testPage.getByTestId("app-sidebar");
      const stepsRead = waitForHttp(
        testPage,
        "GET",
        new RegExp(`/api/v1/workspaces/${id}/workflow-steps$`),
      );
      await nav.getByRole("link", { name: "Hello E2E", exact: true }).click();
      expect((await stepsRead).status()).toBe(200);
      await expect(context).toHaveAttribute("data-workspace", id);
      expect(await testPage.evaluate(() => performance.timeOrigin)).toBe(timeOrigin);
      const workflowId = await context.getAttribute("data-workflow");
      const stepId = await context.getAttribute("data-step");
      if (!workflowId || !stepId) throw new Error("Missing authorized plugin workflow or step");
      expect({ workflowId, stepId }).toEqual({ workflowId: workflow.id, stepId: step.id });
      const input = createPluginTaskInput(
        "Plugin task from a workspace without Kanban",
        workflowId,
        stepId,
      );
      const created = await invokeExactTaskCreate(apiClient, id, input);
      expect(created).toMatchObject({ status: "APPLIED" });
      expect(created.task_id).toBeTruthy();
      const retry = await invokeExactTaskCreate(apiClient, id, input);
      expect(retry).toMatchObject({ status: "APPLIED", task_id: created.task_id });
      expect((await apiClient.rawRequest("GET", `/api/v1/tasks/${created.task_id}`)).status).toBe(
        200,
      );
    } finally {
      await uninstallFixturePlugin(apiClient);
      await apiClient.deleteWorkspace(id, workspaceName);
    }
  });

  // @covers AC-UI-WORKSPACE-APPS-001.3
  test("history opens existing Quick Chats on Home after reload", async ({
    testPage,
    apiClient,
    seedData,
  }, info) => {
    const id = seedData.workspaceId;
    const first = await apiClient.startQuickChat(
      id,
      seedData.agentProfileId,
      "First retained chat",
    );
    const second = await apiClient.startQuickChat(
      id,
      seedData.agentProfileId,
      "Second retained chat",
    );
    const previousMessage = "A reply from the original chat";
    await waitForAgentSessionInput(apiClient, first.task_id, first.session_id);
    await apiClient.seedSessionMessage(first.session_id, {
      type: "message",
      content: previousMessage,
    });
    await setKanban(testPage, id, false);
    await testPage.goto(homePath(id));
    await testPage.reload();
    const launcher = testPage
      .getByTestId("workspace-home-recent-chat")
      .filter({ hasText: "First retained chat" });
    if (mobile) await launcher.tap();
    else await launcher.press("Enter");
    const dialog = testPage.getByRole("dialog", { name: "Quick Chat" });
    const firstTab = dialog.locator(`[data-tab-reference="conversation:${first.session_id}"]`);
    await expect(firstTab).toBeVisible();
    await expect(
      dialog.locator(`[data-tab-reference="conversation:${second.session_id}"]`),
    ).toBeVisible();
    await firstTab.click();
    await expect(
      dialog.getByTestId("quick-chat-content").getByText(previousMessage, { exact: true }),
    ).toBeVisible();
    await expect(dialog.getByTestId("quick-chat-tab")).toHaveCount(2);
    await capture(testPage, info, "quick-chat-history.png");
    await testPage.keyboard.press("Escape");
    await expect(launcher).toBeFocused();
  });

  test("layouts cover themes, responsive navigation and pseudo copy", async ({
    testPage,
    seedData,
    backend,
  }, info) => {
    test.setTimeout(180_000);
    const id = seedData.workspaceId;
    await setKanban(testPage, id, false);
    await testPage.goto(settingsPath(id));
    const sizes = mobile
      ? [{ width: 390, height: 844 }]
      : [
          { width: 1440, height: 900 },
          { width: 1024, height: 768 },
        ];
    for (const size of sizes) {
      for (const theme of ["light", "dark"] as const) {
        await captureLayout(testPage, info, id, { size, theme, mobile });
      }
    }
    await testPage
      .context()
      .addCookies([{ name: "kandev_locale", value: "pseudo", url: backend.frontendUrl }]);
    await testPage.goto(settingsPath(id));
    await expect(
      testPage.getByText(pseudoSettings.workspaceAppsTitle, { exact: true }),
    ).toBeVisible();
    await testPage.getByTestId("workspace-apps-settings").scrollIntoViewIfNeeded();
    await expectNoOverflow(testPage);
    await capture(testPage, info, "settings-pseudo.png");
    await testPage.goto(homePath(id));
    await expect(
      testPage.getByRole("heading", { name: pseudoSettings.workspaceHomeHeading }),
    ).toBeVisible();
    await expectNoOverflow(testPage);
    await capture(testPage, info, "home-pseudo.png");
  });
}
