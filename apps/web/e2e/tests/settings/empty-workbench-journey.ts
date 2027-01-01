import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import fs from "node:fs";
import path from "node:path";
import { expect, type BrowserContext, type Page, type TestInfo } from "@playwright/test";
import { backendFixture as test, type BackendContext } from "../../fixtures/backend";
import {
  applyDraftForApproval,
  createSoloWorkspace,
  installFakeCompiler,
  listSessionMessages,
  setupSoloAdmin,
  sendAgentCommand,
  waitForCard,
  type SoloChat,
} from "../../helpers/chat-plugin-solo";

const EXAMPLE = "Build a daily standup helper";
const CARD_TITLE = "Daily standup";
const REVIEW_TASK_TITLE = "Check release notes";

function screenshotDirectory(testInfo: TestInfo): string {
  const directory = path.resolve(
    process.env.KANDEV_E2E_SCREENSHOT_DIR ?? testInfo.outputPath("screenshots"),
  );
  fs.mkdirSync(directory, { recursive: true });
  return directory;
}

async function setTheme(page: Page, theme: "light" | "dark") {
  await page.evaluate((value) => localStorage.setItem("theme", value), theme);
  await page.reload();
  await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
  await expect
    .poll(() => page.locator("html").evaluate((root) => root.classList.contains("dark")))
    .toBe(theme === "dark");
}

function captureHome(page: Page, directory: string, name: string) {
  return page.screenshot({
    path: path.join(directory, `${name}.png`),
    fullPage: true,
    animations: "disabled",
    scale: "css",
  });
}

async function createEmptyWorkspace(
  context: BrowserContext,
  backend: BackendContext,
  mobile: boolean,
): Promise<{ workspaceId: string; profileId: string }> {
  const workspace = await createSoloWorkspace(
    context,
    backend,
    `Empty workbench ${mobile ? "phone" : "desktop"}`,
  );
  const currentResponse = await context.request.get(
    `${backend.baseUrl}/api/v1/workspaces/${workspace.workspaceId}`,
  );
  expect(currentResponse.ok()).toBeTruthy();
  const current = (await currentResponse.json()) as { updated_at: string };
  const configured = await context.request.patch(
    `${backend.baseUrl}/api/v1/workspaces/${workspace.workspaceId}`,
    {
      data: {
        expected_updated_at: current.updated_at,
        default_agent_profile_id: workspace.profileId,
      },
    },
  );
  expect(configured.ok()).toBeTruthy();
  const apps = (await configured.json()) as {
    app_preferences?: { enabled?: Record<string, boolean> };
    default_agent_profile_id?: string;
    office_workflow_id?: string;
  };
  expect(apps.app_preferences?.enabled?.kanban).toBe(false);
  expect(apps.app_preferences?.enabled?.office).not.toBe(true);
  expect(apps.office_workflow_id).toBeFalsy();
  expect(apps.default_agent_profile_id).toBe(workspace.profileId);
  const repositoriesResponse = await context.request.get(
    `${backend.baseUrl}/api/v1/workspaces/${workspace.workspaceId}/repositories`,
  );
  expect(repositoriesResponse.ok()).toBeTruthy();
  const repositories = (await repositoriesResponse.json()) as { repositories: unknown[] };
  expect(repositories.repositories).toHaveLength(0);
  return workspace;
}

async function captureEmptyHome(
  page: Page,
  workspaceId: string,
  mobile: boolean,
  testInfo: TestInfo,
) {
  await page.goto(`/?workspaceId=${encodeURIComponent(workspaceId)}`);
  const home = page.getByTestId("workspace-home");
  const editor = home.getByTestId("task-description-input");
  const examples = home.getByTestId("workspace-home-examples");
  await expect(home).toBeVisible();
  await expect(editor).toBeVisible();
  await expect(examples.getByRole("button")).toHaveCount(3);
  if (mobile) {
    for (const button of await examples.getByRole("button").all()) {
      const bounds = await button.boundingBox();
      expect(bounds?.height, "phone example touch target").toBeGreaterThanOrEqual(44);
    }
  }
  await expect(home.getByTestId("workspace-home-recent-chat")).toHaveCount(0);
  await expect(page.getByTestId("chat-card-panel")).toHaveCount(0);

  const screenshots = screenshotDirectory(testInfo);
  const device = mobile ? "390" : "1440";
  for (const theme of ["light", "dark"] as const) {
    await setTheme(page, theme);
    await expect(page.getByTestId("workspace-home-examples")).toBeVisible();
    await captureHome(page, screenshots, `empty-start-examples-${device}-${theme}`);
  }
  await setTheme(page, "light");
  return { screenshots, device };
}

async function selectAndSendExample(
  page: Page,
  options: {
    context: BrowserContext;
    backend: BackendContext;
    workspaceId: string;
    profileId: string;
    mobile: boolean;
  },
): Promise<SoloChat> {
  const { context, backend, workspaceId, profileId, mobile } = options;
  let quickChatStarts = 0;
  let sentPrompt = "";
  await page.route(`**/api/v1/workspaces/${workspaceId}/quick-chat`, async (route) => {
    if (route.request().method() !== "POST") return route.continue();
    quickChatStarts += 1;
    const body = route.request().postDataJSON() as Record<string, unknown>;
    sentPrompt = String(body.prompt ?? "");
    const response = await route.fetch({
      postData: JSON.stringify({
        ...body,
        prompt: `e2e:message(${JSON.stringify(EXAMPLE)})`,
      }),
    });
    await route.fulfill({ response });
  });

  const home = page.getByTestId("workspace-home");
  const editor = home.getByTestId("task-description-input");
  const example = home.getByRole("button", { name: EXAMPLE, exact: true });
  if (mobile) await example.tap();
  else await example.click();
  await expect(editor).toHaveValue(EXAMPLE);
  await expect(editor).toBeFocused();
  await expect(home.getByTestId("workspace-home-examples")).toHaveCount(0);
  expect(quickChatStarts).toBe(0);

  const startedResponse = page.waitForResponse(
    (response) =>
      response.url().includes(`/api/v1/workspaces/${workspaceId}/quick-chat`) &&
      response.request().method() === "POST",
  );
  const send = home.getByTestId("quick-chat-send");
  if (mobile) await send.tap();
  else await send.click();
  const started = await startedResponse;
  expect(started.ok()).toBeTruthy();
  expect(quickChatStarts).toBe(1);
  expect(sentPrompt).toBe(EXAMPLE);
  const session = (await started.json()) as { task_id: string; session_id: string };
  await expect(page.getByRole("dialog", { name: "Quick Chat" })).toBeVisible();
  await expect
    .poll(
      async () => {
        const response = await context.request.get(
          `${backend.baseUrl}/api/v1/task-sessions/${session.session_id}`,
        );
        if (!response.ok()) return "";
        const body = (await response.json()) as { session?: { state?: string } };
        return body.session?.state ?? "";
      },
      { timeout: 45_000, message: "agent session never became ready for card creation" },
    )
    .toMatch(/^(IDLE|WAITING_FOR_INPUT)$/);
  return {
    workspaceId,
    profileId,
    taskId: session.task_id,
    sessionId: session.session_id,
    draftId: "",
    source: "",
    draftRevision: 1,
  };
}

async function createAndApplyStandup(
  page: Page,
  context: BrowserContext,
  backend: BackendContext,
  chat: SoloChat,
  mobile: boolean,
): Promise<void> {
  installFakeCompiler(backend);
  const created = (await sendAgentCommand(page, backend, chat, "create_home_card_kandev", {
    requestId: `empty-start-${Date.now()}`,
    title: CARD_TITLE,
    recipe: "standup",
  })) as { id: string; revision: number; source: string };
  if (!created?.id) {
    const messages = await listSessionMessages(context, backend, chat.sessionId);
    throw new Error(`mock agent did not create a standup draft: ${JSON.stringify(messages)}`);
  }
  chat.draftId = created.id;
  chat.draftRevision = created.revision;
  chat.source = created.source;
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog", { name: "Quick Chat" })).toHaveCount(0, {
    timeout: 15_000,
  });
  await applyDraftForApproval(page, backend, chat, CARD_TITLE, created.source);
  const approvalPanel = page.getByTestId("chat-card-panel").filter({ hasText: CARD_TITLE }).first();
  const allow = approvalPanel.getByRole("button", { name: "Allow", exact: true });
  await expect(allow).toBeVisible({ timeout: 30_000 });
  if (mobile) await allow.tap();
  else await allow.click();
  await waitForCard(
    context,
    backend,
    chat.workspaceId,
    (state) => {
      const card = state.cards?.find((entry) => entry.id === chat.draftId) ?? state;
      return Boolean(
        card.card?.title === CARD_TITLE && !card.pending && card.last?.status === "applied",
      );
    },
    "standup card should become live after Allow",
  );
}

async function verifyStandupOnHome(page: Page, mobile: boolean): Promise<void> {
  await page.reload();
  const home = page.getByTestId("workspace-home");
  await expect(home).toBeVisible({ timeout: 30_000 });
  await expect(home.getByTestId("workspace-home-examples")).toHaveCount(0);
  const homeCard = mobile
    ? page.getByTestId("chat-card-row").filter({ hasText: CARD_TITLE })
    : page.getByTestId("chat-card-panel").filter({ hasText: CARD_TITLE });
  await expect(homeCard).toBeVisible({ timeout: 30_000 });
  if (mobile) {
    await homeCard.tap();
    const cardView = page.getByTestId("chat-card-full-view");
    const panel = cardView.getByTestId("chat-card-panel");
    await expect(panel.getByText("What I did", { exact: true })).toBeVisible();
    await expect(panel.getByText("What is next", { exact: true })).toBeVisible();
    await expect(panel.getByText("No tasks in review", { exact: true })).toBeVisible();
    await cardView.getByRole("button", { name: "Back", exact: true }).tap();
  } else {
    await expect(homeCard.getByText("What I did", { exact: true })).toBeVisible();
    await expect(homeCard.getByText("What is next", { exact: true })).toBeVisible();
    await expect(homeCard.getByText("No tasks in review", { exact: true })).toBeVisible();
  }
}

async function seedReviewTask(
  context: BrowserContext,
  backend: BackendContext,
  workspaceId: string,
): Promise<void> {
  const workflowResponse = await context.request.post(`${backend.baseUrl}/api/v1/workflows`, {
    data: {
      workspace_id: workspaceId,
      name: "Standup review checks",
      workflow_template_id: "simple",
    },
  });
  expect(workflowResponse.ok(), await workflowResponse.text()).toBeTruthy();
  const workflow = (await workflowResponse.json()) as { id: string };
  const stepsResponse = await context.request.get(
    `${backend.baseUrl}/api/v1/workflows/${workflow.id}/workflow/steps`,
  );
  expect(stepsResponse.ok(), await stepsResponse.text()).toBeTruthy();
  const steps = (await stepsResponse.json()) as {
    steps: Array<{ id: string; name: string }>;
  };
  const review = steps.steps.find((step) => step.name.toLowerCase().includes("review"));
  expect(review, "simple workflow should include a review step").toBeDefined();
  const taskResponse = await context.request.post(`${backend.baseUrl}/api/v1/tasks`, {
    data: {
      workspace_id: workspaceId,
      title: REVIEW_TASK_TITLE,
      workflow_id: workflow.id,
      workflow_step_id: review!.id,
    },
  });
  expect(taskResponse.ok(), await taskResponse.text()).toBeTruthy();
}

async function verifyReviewTaskOnHome(page: Page, mobile: boolean): Promise<void> {
  await page.reload();
  const home = page.getByTestId("workspace-home");
  await expect(home).toBeVisible({ timeout: 30_000 });
  const homeCard = mobile
    ? page.getByTestId("chat-card-row").filter({ hasText: CARD_TITLE })
    : page.getByTestId("chat-card-panel").filter({ hasText: CARD_TITLE });
  await expect(homeCard).toBeVisible({ timeout: 30_000 });
  if (mobile) {
    await homeCard.tap();
    const panel = page.getByTestId("chat-card-full-view").getByTestId("chat-card-panel");
    await expect(panel.getByText(REVIEW_TASK_TITLE, { exact: true })).toBeVisible();
    await expect(panel.getByText("No tasks in review", { exact: true })).toHaveCount(0);
    await panel.getByText(REVIEW_TASK_TITLE, { exact: true }).tap();
  } else {
    await expect(homeCard.getByText(REVIEW_TASK_TITLE, { exact: true })).toBeVisible();
    await expect(homeCard.getByText("No tasks in review", { exact: true })).toHaveCount(0);
    await homeCard.getByText(REVIEW_TASK_TITLE, { exact: true }).click();
  }
  await expect(page).toHaveURL(/\/t\/[^/]+$/);
  await expect(page.getByText(REVIEW_TASK_TITLE, { exact: true })).toBeVisible();
}

async function captureCardThemes(
  page: Page,
  mobile: boolean,
  screenshots: string,
  device: string,
): Promise<void> {
  for (const theme of ["light", "dark"] as const) {
    await setTheme(page, theme);
    const card = mobile
      ? page.getByTestId("chat-card-row").filter({ hasText: CARD_TITLE })
      : page.getByTestId("chat-card-panel").filter({ hasText: CARD_TITLE });
    await expect(card).toBeVisible({ timeout: 30_000 });
    await captureHome(page, screenshots, `empty-start-card-${device}-${theme}`);
    if (mobile) {
      const bounds = await card.boundingBox();
      expect(bounds?.height, "phone Home card target").toBeGreaterThanOrEqual(44);
    }
  }
}

export function emptyWorkbenchJourney(mobile: boolean) {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_DATABASE_PATH: path.join(
        backend.tmpDir,
        `empty-start-${mobile ? "phone" : "desktop"}.db`,
      ),
      KANDEV_FEATURES_AUTH: "true",
      ...WORKBENCH_ENV,
    });
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test(`first card from empty Home (${mobile ? "phone" : "desktop"})`, async ({
    browser,
    backend,
  }, testInfo) => {
    test.setTimeout(180_000);
    const context = await browser.newContext({
      baseURL: backend.frontendUrl,
      deviceScaleFactor: 1,
      hasTouch: mobile,
      isMobile: mobile,
      viewport: { width: mobile ? 390 : 1440, height: mobile ? 844 : 900 },
    });
    await context.addInitScript(() => {
      localStorage.setItem("kandev.onboarding.completed", "true");
    });
    try {
      await setupSoloAdmin(context, backend, {
        email: `empty-start-${mobile ? "phone" : "desktop"}@demo.dev`,
        password: "adminpass123",
        displayName: "Empty Workbench Owner",
      });
      const page = await context.newPage();
      const workspace = await createEmptyWorkspace(context, backend, mobile);
      const { screenshots, device } = await captureEmptyHome(
        page,
        workspace.workspaceId,
        mobile,
        testInfo,
      );
      const chat = await selectAndSendExample(page, {
        context,
        backend,
        workspaceId: workspace.workspaceId,
        profileId: workspace.profileId,
        mobile,
      });
      await createAndApplyStandup(page, context, backend, chat, mobile);
      await verifyStandupOnHome(page, mobile);
      await captureCardThemes(page, mobile, screenshots, device);
      await seedReviewTask(context, backend, workspace.workspaceId);
      await verifyReviewTaskOnHome(page, mobile);
    } finally {
      await context.close();
    }
  });
}
