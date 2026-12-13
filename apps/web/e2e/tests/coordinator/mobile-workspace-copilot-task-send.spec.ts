// AC-COORDINATOR-COPILOT-EVERYWHERE-001.1, -001.7, -002.1: the phone task
// header hosts the copilot launcher so the composer's Send stays reachable
// (docs/plans/mobile-task-copilot-send/task-01-phone-task-launcher.md).
import { test, expect, type SeedData } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { firstSessionId, waitForAgentMessage, waitForSessionDone } from "../../helpers/session";
import { GITLAB_HOST, GITLAB_PROJECT, seedTaskWithLinkedGitLabMRs } from "../../helpers/gitlab";
import { SessionPage } from "../../pages/session-page";
import type { ApiClient } from "../../helpers/api-client";
import type { Locator, Page, Route } from "@playwright/test";

const COORDINATOR_READ = /\/coordinators\/[^/]+$/;
const GITLAB_REPOSITORY_URL = `${GITLAB_HOST}/${GITLAB_PROJECT}.git`;

async function seedIdleTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
): Promise<{ taskId: string; sessionId: string }> {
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
  await waitForAgentMessage(apiClient, task.session_id, "simple mock response", 30_000);
  await waitForSessionDone(
    apiClient,
    task.id,
    task.session_id,
    "Waiting for the initial fixture turn to finish",
    30_000,
  );
  return { taskId: task.id, sessionId: task.session_id };
}

/**
 * Seed an idle mock-agent task and open it from the phone board, which keeps
 * the kanban task list hydrated while the task workbench mounts.
 */
async function openTaskFromPhoneBoard(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
): Promise<{ taskId: string; sessionId: string; session: SessionPage }> {
  const { taskId, sessionId } = await seedIdleTask(apiClient, seedData, title);

  await testPage.goto("/");
  const card = testPage.getByTestId(`task-card-${taskId}`);
  await expect(card).toBeVisible({ timeout: 30_000 });
  await card.tap();
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  await session.composerReady();
  return { taskId, sessionId, session };
}

async function simpleMockReplyCount(apiClient: ApiClient, sessionId: string): Promise<number> {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  return messages.filter(
    (message) =>
      message.author_type === "agent" && message.content.includes("simple mock response"),
  ).length;
}

async function centerHitsElement(locator: Locator): Promise<boolean> {
  return locator.evaluate((element) => {
    const rect = element.getBoundingClientRect();
    const hit = document.elementFromPoint(rect.left + rect.width / 2, rect.top + rect.height / 2);
    return hit !== null && element.contains(hit);
  });
}

/** Turn the seeded local repository into the GitLab provider link the top bar renders. */
async function markRepositoryAsGitLabLink(
  page: Page,
  workspaceId: string,
  repositoryId: string,
): Promise<void> {
  await page.evaluate(
    ({ workspaceId, repositoryId, remoteUrl, providerHost }) => {
      const store = (
        window as unknown as {
          __KANDEV_E2E_STORE__?: {
            getState(): {
              repositories: {
                itemsByWorkspaceId: Record<string, Array<Record<string, unknown>>>;
              };
            };
            setState(value: unknown): void;
          };
        }
      ).__KANDEV_E2E_STORE__;
      if (!store) throw new Error("The E2E app store is unavailable");
      const state = store.getState();
      const repositories = state.repositories.itemsByWorkspaceId[workspaceId] ?? [];
      let found = false;
      const updatedRepositories = repositories.map((repository) => {
        if (repository.id !== repositoryId) return repository;
        found = true;
        return {
          ...repository,
          source_type: "provider",
          remote_url: remoteUrl,
          provider: "gitlab",
          provider_host: providerHost,
          provider_owner: "platform",
          provider_name: "kandev",
        };
      });
      if (!found) throw new Error("The task repository is absent from the E2E app store");
      store.setState({
        repositories: {
          ...state.repositories,
          itemsByWorkspaceId: {
            ...state.repositories.itemsByWorkspaceId,
            [workspaceId]: updatedRepositories,
          },
        },
      });
    },
    {
      workspaceId,
      repositoryId,
      remoteUrl: GITLAB_REPOSITORY_URL,
      providerHost: GITLAB_HOST,
    },
  );
}

type E2EStoreWindow = Window & {
  __KANDEV_E2E_STORE__?: {
    getState(): {
      taskOverview: { byId: Record<string, unknown> };
      kanban: { tasks: Array<{ id: string }> };
      kanbanMulti: { snapshots: Record<string, { tasks: Array<{ id: string }> }> };
    };
    setState(value: unknown): void;
  };
};

/**
 * Drop a task from the client projection so the route has to read it from the
 * backend, exactly like a task address the current store has not loaded.
 */
async function forgetTaskProjection(page: Page, taskId: string): Promise<void> {
  await page.evaluate((id) => {
    const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
    if (!store) throw new Error("The E2E app store is unavailable");
    const state = store.getState();
    const byId = { ...state.taskOverview.byId };
    delete byId[id];
    const snapshots = Object.fromEntries(
      Object.entries(state.kanbanMulti.snapshots).map(([key, snapshot]) => [
        key,
        { ...snapshot, tasks: snapshot.tasks.filter((task) => task.id !== id) },
      ]),
    );
    store.setState({
      taskOverview: { ...state.taskOverview, byId },
      kanban: { ...state.kanban, tasks: state.kanban.tasks.filter((task) => task.id !== id) },
      kanbanMulti: { ...state.kanbanMulti, snapshots },
    });
  }, taskId);
}

/** Commit a same-workspace task route without the task list's select handlers. */
async function softNavigateToTask(page: Page, taskId: string): Promise<void> {
  await page.evaluate((id) => {
    window.history.pushState(window.history.state, "", `/t/${id}`);
    window.dispatchEvent(new Event("kandev:navigation"));
  }, taskId);
}

async function seedPortForwardingTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
): Promise<string> {
  const taskId = await seedTaskWithLinkedGitLabMRs(
    apiClient,
    {
      workspaceId: seedData.workspaceId,
      repositoryId: seedData.repositoryId,
      agentProfileId: seedData.agentProfileId,
      workflowId: seedData.workflowId,
      startStepId: seedData.startStepId,
    },
    title,
    [191],
    "Narrow header MR",
  );
  const sessionId = await firstSessionId(apiClient, taskId);
  await waitForAgentMessage(apiClient, sessionId, "simple mock response", 30_000);
  await waitForSessionDone(
    apiClient,
    taskId,
    sessionId,
    "Waiting for the narrow header fixture turn",
    30_000,
  );
  const enabled = await apiClient.rawRequest("PATCH", `/api/v1/tasks/${taskId}/port-forwarding`, {
    enabled: true,
  });
  expect(enabled.ok).toBe(true);
  return taskId;
}

test.describe("Mobile workspace copilot on a task page", () => {
  test("taps task Send and opens Copilot from the phone header", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 390, height: 667 });
    await apiClient.createCoordinator(seedData.workspaceId, {
      name: "Phone Task Coordinator",
      agent_profile_id: seedData.agentProfileId,
      executor_profile_id: seedData.worktreeExecutorProfileId,
      task_agent_profile_id: seedData.agentProfileId,
      task_executor_profile_id: seedData.worktreeExecutorProfileId,
    });

    const { sessionId, session } = await openTaskFromPhoneBoard(
      testPage,
      apiClient,
      seedData,
      "Phone task send stays reachable near the copilot",
    );

    const launcher = testPage.getByTestId("workspace-copilot-launcher");
    await expect(launcher).toBeVisible({ timeout: 15_000 });
    await expect(launcher).toHaveCount(1);
    await expect(testPage.getByTestId("workspace-copilot-header-slot")).toBeVisible();

    const actions = testPage.getByTestId("mobile-topbar-actions");
    const [actionsBox, launcherBox] = await Promise.all([
      actions.boundingBox(),
      launcher.boundingBox(),
    ]);
    expect(actionsBox).not.toBeNull();
    expect(launcherBox).not.toBeNull();
    expect(launcherBox!.width).toBeGreaterThanOrEqual(44);
    expect(launcherBox!.height).toBeGreaterThanOrEqual(44);
    expect(launcherBox!.x).toBeGreaterThanOrEqual(actionsBox!.x);
    expect(launcherBox!.x + launcherBox!.width).toBeLessThanOrEqual(
      actionsBox!.x + actionsBox!.width,
    );
    expect(launcherBox!.y).toBeGreaterThanOrEqual(actionsBox!.y);
    expect(launcherBox!.y + launcherBox!.height).toBeLessThanOrEqual(
      actionsBox!.y + actionsBox!.height,
    );

    // The task picker still owns its hit area with the launcher in the header.
    const taskPicker = testPage.getByTestId("mobile-task-picker-trigger");
    await expect(taskPicker).toBeVisible();
    expect(await centerHitsElement(taskPicker)).toBe(true);

    await session.fillMessage("/e2e:simple-message");
    const submit = session.submitButton();
    await expect(submit).toBeEnabled();
    expect(await centerHitsElement(submit)).toBe(true);

    const replyText = "This is a simple mock response for e2e testing.";
    const replyLocator = session.activeChat().getByText(replyText, { exact: false });
    const repliesBeforeUi = await replyLocator.count();
    const repliesBefore = await simpleMockReplyCount(apiClient, sessionId);
    await submit.tap();
    await expect
      .poll(() => simpleMockReplyCount(apiClient, sessionId), {
        message: "the Send tap should add one mock reply to the task chat",
        timeout: 30_000,
      })
      .toBe(repliesBefore + 1);
    await expect
      .poll(() => replyLocator.count(), {
        message: "the new reply should render in the active task chat",
        timeout: 30_000,
      })
      .toBe(repliesBeforeUi + 1);

    const coordinatorRead = waitForHttp(testPage, "GET", COORDINATOR_READ);
    await launcher.tap();
    await coordinatorRead;
    const panel = testPage.getByTestId("workspace-copilot-panel");
    await expect(panel).toBeVisible();
    const panelBox = await panel.boundingBox();
    expect(panelBox).not.toBeNull();
    expect(panelBox!.x).toBe(0);
    expect(panelBox!.width).toBe(390);
    expect(panelBox!.y).toBe(0);
    expect(panelBox!.y + panelBox!.height).toBeLessThanOrEqual(667);
    expect(panelBox!.height).toBeGreaterThan(600);
    // This kanban task has no identifier, so AC-COORDINATOR-COPILOT-EVERYWHERE-002.1
    // correctly shows no page chip; the task conversation is still available.
    await expect(panel.getByTestId("workspace-copilot-chip-row")).toHaveCount(0);
    const copilotEditor = panel.getByTestId("chat-input-editor");
    await expect(copilotEditor).toHaveAttribute("contenteditable", "true", { timeout: 15_000 });
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);

    await panel.getByRole("button", { name: "Close" }).first().tap();
    await expect(panel).not.toBeVisible();
    await expect(launcher).toBeFocused();
  });

  test("keeps the identity controls tappable in a crowded 320px header", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    await testPage.setViewportSize({ width: 320, height: 800 });
    await apiClient.createCoordinator(seedData.workspaceId, {
      name: "Narrow Header Coordinator",
      agent_profile_id: seedData.agentProfileId,
      executor_profile_id: seedData.worktreeExecutorProfileId,
      task_agent_profile_id: seedData.agentProfileId,
      task_executor_profile_id: seedData.worktreeExecutorProfileId,
    });
    const taskId = await seedPortForwardingTask(apiClient, seedData, "Narrow copilot header task");
    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await markRepositoryAsGitLabLink(testPage, seedData.workspaceId, seedData.repositoryId);
    await session.waitForChatIdle({ timeout: 30_000 });
    await session.composerReady();

    const header = testPage
      .locator("header")
      .filter({ has: testPage.getByTestId("mobile-topbar-actions") });
    const identity = testPage.getByTestId("mobile-task-identity");
    const repositoryLink = testPage.getByTestId("mobile-task-repository-link");
    const taskPicker = testPage.getByTestId("mobile-task-picker-trigger");
    const launcher = testPage.getByTestId("workspace-copilot-launcher");
    const menuTrigger = testPage.getByTestId("app-nav-trigger");
    await expect(repositoryLink).toBeVisible({ timeout: 15_000 });
    await expect(launcher).toBeVisible({ timeout: 15_000 });
    await expect.poll(() => header.getAttribute("data-compact")).toBe("true");

    // The optional actions moved out of the header, so the identity controls
    // keep their own width and the header is no longer squeezed.
    await expect(testPage.getByTestId("mr-topbar-button")).toHaveCount(0);
    await expect(testPage.getByTestId("port-forward-button")).toHaveCount(0);
    await expect
      .poll(() => identity.evaluate((node) => node.scrollWidth <= node.clientWidth + 1))
      .toBe(true);
    for (const [label, locator] of [
      ["repository link", repositoryLink],
      ["task picker", taskPicker],
      ["copilot launcher", launcher],
      ["app navigation", menuTrigger],
    ] as const) {
      expect(await centerHitsElement(locator), `${label} center is covered`).toBe(true);
    }
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);

    // The same mounted header expands again when the viewport frees space.
    await testPage.setViewportSize({ width: 390, height: 800 });
    await expect.poll(() => header.getAttribute("data-compact")).toBeNull();
    await expect(header.getByTestId("mr-topbar-button")).toBeVisible();
    await expect(header.getByTestId("port-forward-button")).toBeVisible();
    await testPage.setViewportSize({ width: 320, height: 800 });
    await expect.poll(() => header.getAttribute("data-compact")).toBe("true");

    // Every visible control receives its own tap. The task picker opens the
    // existing task sheet; Copilot opens and closes its sheet.
    await taskPicker.tap();
    await expect(testPage.getByRole("dialog", { name: "Tasks" })).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(testPage.getByRole("dialog", { name: "Tasks" })).toBeHidden();
    await launcher.tap();
    const panel = testPage.getByTestId("workspace-copilot-panel");
    await expect(panel).toBeVisible();
    await panel.getByRole("button", { name: "Close" }).first().tap();
    await expect(panel).not.toBeVisible();

    // The MR control is reachable from the app navigation while compact.
    const navSheet = testPage.getByTestId("app-nav-sheet");
    const openOverflowMR = async () => {
      await menuTrigger.tap();
      await expect(navSheet).toBeVisible();
      await expect(navSheet.getByTestId("mobile-topbar-overflow-actions")).toBeVisible();
      const mrButton = navSheet.getByTestId("mr-topbar-button");
      await expect(mrButton).toBeVisible();
      // A pointer tap can race the menu opening and select the item under the
      // release point; the keyboard opens the same dropdown without that race.
      await mrButton.focus();
      await testPage.keyboard.press("Enter");
    };

    await openOverflowMR();
    // Selecting Review intentionally closes the owning sheet, so the menu item
    // detaches during the tap; force skips Playwright's post-tap stability wait.
    await testPage
      .getByRole("menuitem", { name: "Review platform/kandev!191" })
      .tap({ force: true });
    await expect(navSheet).toBeHidden();

    // The link dialog and its draft live above the compact branch, so the
    // trigger remounting at a wider viewport must not discard the URL.
    await openOverflowMR();
    await testPage
      .getByRole("menuitem", { name: "Link another merge request" })
      .tap({ force: true });
    const linkDialog = testPage.getByRole("dialog", { name: "Link GitLab merge request" });
    await expect(linkDialog).toBeVisible();
    const urlInput = linkDialog.getByLabel("Merge request URL");
    const draftURL = "https://gitlab.example.test/platform/kandev/-/merge_requests/192";
    await urlInput.fill(draftURL);
    await testPage.setViewportSize({ width: 390, height: 800 });
    await expect(linkDialog).toBeVisible();
    await expect(urlInput).toHaveValue(draftURL);
    await linkDialog.getByRole("button", { name: "Cancel" }).tap();
    await expect(linkDialog).toBeHidden();
    await testPage.setViewportSize({ width: 320, height: 800 });
    await expect.poll(() => header.getAttribute("data-compact")).toBe("true");

    // Port forwarding keeps its existing Panels entry.
    await session.mobilePanels.tap();
    await expect(session.mobilePortForwardingOpen).toBeEnabled();
    await expect(session.mobilePortForwardingOpen).toBeVisible();
  });

  test("keeps the launcher reachable while the previous task header is inert", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(150_000);
    await testPage.setViewportSize({ width: 390, height: 667 });
    await apiClient.createCoordinator(seedData.workspaceId, {
      name: "Inert Header Coordinator",
      agent_profile_id: seedData.agentProfileId,
      executor_profile_id: seedData.worktreeExecutorProfileId,
      task_agent_profile_id: seedData.agentProfileId,
      task_executor_profile_id: seedData.worktreeExecutorProfileId,
    });
    await openTaskFromPhoneBoard(testPage, apiClient, seedData, "Inert header source task");
    const destination = await seedIdleTask(apiClient, seedData, "Inert header destination task");

    const launcher = testPage.getByTestId("workspace-copilot-launcher");
    const headerOf = () =>
      testPage.getByTestId("mobile-task-picker-trigger").locator("xpath=ancestor::header");
    await expect(launcher).toBeVisible({ timeout: 15_000 });
    expect(await launcher.locator("xpath=ancestor::header").count()).toBe(1);
    await expect(headerOf()).toContainText("Inert header source task");

    let releaseRequest: () => void = () => {};
    const requestReleased = new Promise<void>((resolve) => {
      releaseRequest = resolve;
    });
    let markStarted: () => void = () => {};
    const requestObserved = new Promise<void>((resolve) => {
      markStarted = resolve;
    });
    let markSettled: () => void = () => {};
    const handlerSettled = new Promise<void>((resolve) => {
      markSettled = resolve;
    });
    const pattern = `**/api/v1/tasks/${destination.taskId}`;
    const handler = async (route: Route) => {
      if (route.request().method() !== "GET") {
        await route.continue();
        return;
      }
      markStarted();
      await requestReleased;
      try {
        await route.continue();
      } finally {
        markSettled();
      }
    };
    await testPage.route(pattern, handler);
    try {
      await forgetTaskProjection(testPage, destination.taskId);
      await softNavigateToTask(testPage, destination.taskId);
      await expect(testPage).toHaveURL(new RegExp(`/t/${destination.taskId}$`));
      await requestObserved;

      // The old header stays mounted under the inert loading overlay. Its slot
      // is gone, so the host must use the floating launcher above the overlay.
      await expect(testPage.getByTestId("workspace-copilot-header-slot")).toHaveCount(0);
      await expect(launcher).toBeVisible();
      await expect
        .poll(() => launcher.evaluate((node) => window.getComputedStyle(node).position))
        .toBe("fixed");
      expect(await launcher.locator("xpath=ancestor::header").count()).toBe(0);
      expect(await centerHitsElement(launcher)).toBe(true);
      await launcher.focus();
      await expect(launcher).toBeFocused();
      await expect(
        testPage.getByRole("status").filter({ hasText: "Loading task…" }).first(),
      ).toBeVisible();

      releaseRequest();
      await handlerSettled;
    } finally {
      releaseRequest();
      await testPage.unroute(pattern, handler);
    }

    await expect(headerOf()).toContainText("Inert header destination task", {
      timeout: 30_000,
    });
    await expect(testPage.getByTestId("workspace-copilot-header-slot")).toHaveCount(1);
    await expect(launcher).toBeVisible();
    expect(await launcher.locator("xpath=ancestor::header").count()).toBe(1);
  });
});
