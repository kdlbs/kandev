import { test, expect } from "../../fixtures/test-base";
import { expectTouchDimension } from "../../helpers/touch-targets";
import { SessionPage } from "../../pages/session-page";
import { holdTaskEnrichmentRead } from "../../helpers/task-navigation-efficiency";
import { GitHelper, makeGitEnv } from "../../helpers/git-helper";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { waitForSessionDone } from "../../helpers/session";
import {
  expectCompactPhoneAction,
  expectInvisibleHitArea,
} from "../../helpers/mobile-action-geometry";
import {
  savePhoneWorkspaceView,
  SIDEBAR_QUERY_PATH,
  waitForSidebarQuery,
} from "../task/mobile-list-helpers";
import path from "node:path";

test("keeps task context and chat state through phone drawer and landscape transitions", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Phone context task", {
    description: "A seeded idle session for phone context navigation.",
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const seededSession = await apiClient.seedTaskSession(task.id, { state: "IDLE" });

  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();

  const trigger = testPage.getByTestId("mobile-task-picker-trigger");
  await expect(trigger).toContainText(task.title);
  await expect(trigger).toHaveAttribute("aria-expanded", "false");
  await expect(testPage.getByRole("dialog", { name: "Tasks" })).toHaveCount(0);
  await expect(testPage.getByTestId("mobile-task-request-question")).toHaveCount(0);
  await expect(testPage.getByTestId("mobile-task-request-approval")).toHaveCount(0);
  await trigger.tap();

  const context = testPage.getByTestId("mobile-task-context-drawer");
  await expect(context).toBeVisible();
  await prCapture.screenshot("phone-context-drawer", {
    caption: "Task title opens the phone context drawer with its session list.",
  });
  await expect(context).toContainText(task.title);
  await expect(context.getByTestId("mobile-task-context-step")).toBeVisible();
  await expect(context.getByTestId(`mobile-session-row-${seededSession.session_id}`)).toBeVisible();
  await context.getByTestId("mobile-context-more-views").tap();
  await expect(context.getByTestId("mobile-context-view-plan")).toBeVisible();
  await testPage.keyboard.press("Escape");
  await expect(context).toHaveCount(0);
  await expect(trigger).toBeFocused();

  const draft = session.activeChat().locator('.tiptap.ProseMirror[contenteditable="true"]').first();
  await draft.fill("Preserve this phone draft");
  await testPage.setViewportSize({ width: 951, height: 669 });
  await expect(testPage.getByTestId("phone-wide-split")).toBeVisible();
  await expect(draft).toContainText("Preserve this phone draft");
  await prCapture.screenshot("phone-context-wide", {
    caption: "Wide phone landscape keeps task context beside the selected chat.",
  });
  await testPage.setViewportSize({ width: 390, height: 844 });
  await expect(testPage.getByTestId("phone-single-pane")).toBeVisible();
  await expect(draft).toContainText("Preserve this phone draft");
  await testPage.setViewportSize({ width: 800, height: 900 });
  await expect(session.activeChat()).toBeVisible();
  await expect(draft).toContainText("Preserve this phone draft");
  await prCapture.screenshot("tablet-task-chat", {
    caption: "Tablet task chat keeps the same draft after leaving the phone layout.",
  });
  await testPage.setViewportSize({ width: 1280, height: 900 });
  await expect(session.activeChat()).toBeVisible();
  await expect(draft).toContainText("Preserve this phone draft");
  await prCapture.screenshot("desktop-task-chat", {
    caption: "Desktop task chat keeps the same draft after leaving the phone layout.",
  });
});

test("keeps phone setup and task overview hit areas at 44px without enlarging their faces", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Phone setup hit areas", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const sessionRow = await apiClient.seedTaskSession(task.id, { state: "WAITING_FOR_INPUT" });
  await apiClient.seedTaskSession(task.id, {
    sessionId: sessionRow.session_id,
    state: "WAITING_FOR_INPUT",
    metadata: {
      prepare_result: {
        status: "failed",
        preparation_id: "phone-setup-hit-area",
        preparation_started_at: "2099-01-01T00:00:00.000000001Z",
        steps: [
          {
            name: "Run setup script",
            status: "failed",
            output: "Setup log output",
            error: "Setup script exited with status 1",
          },
          { name: "Install dependencies", status: "completed", output: "First output" },
          { name: "Build workspace", status: "completed", output: "Second output" },
        ],
      },
    },
  });
  await testPage.setViewportSize({ width: 393, height: 852 });
  await testPage.goto(`/t/${task.id}`);
  await new SessionPage(testPage).waitForLoad();

  const overview = testPage.getByRole("link", { name: "Task overview", exact: true });
  await expectInvisibleHitArea(overview);
  // The back link's tap area stops short of the title trigger.
  const titleEdgeIsTitle = await testPage
    .getByTestId("mobile-task-identity")
    .evaluate((identity) => {
      const title = identity.children[1]!;
      const box = title.getBoundingClientRect();
      return title.contains(document.elementFromPoint(box.left + 1, box.top + box.height / 2));
    });
  expect(titleEdgeIsTitle).toBe(true);
  const overviewIconBox = await overview.locator("svg").boundingBox();
  expect(overviewIconBox).not.toBeNull();
  expect(overviewIconBox!.height).toBe(12);
  expect(overviewIconBox!.width).toBe(12);

  const panel = testPage.getByTestId("prepare-progress-panel");
  await expect(panel).toBeVisible();
  const expand = testPage.getByRole("button", { name: "Show preparation details" });
  expectTouchDimension((await expand.boundingBox())!.height);
  await expand.tap();
  const detailToggles = panel.getByTestId("prepare-step-details-toggle");
  await expect(detailToggles.first()).toBeVisible();
  for (const toggle of await detailToggles.all()) {
    await expectInvisibleHitArea(toggle);
    await expect(toggle).toHaveCSS("font-size", "10px");
  }
  // The failed step starts open; tapping one closed toggle opens only that step.
  await detailToggles.nth(1).tap();
  await expect(detailToggles).toHaveText(["[-]", "[-]", "[+]"]);
  await detailToggles.nth(2).tap();
  await expect(detailToggles).toHaveText(["[-]", "[-]", "[-]"]);
  await prCapture.screenshot("phone-setup-actions-393", {
    caption: "Setup and overview controls keep compact faces inside 44px targets.",
    locator: panel,
  });
  await testPage.setViewportSize({ width: 320, height: 800 });
  await expectInvisibleHitArea(overview);
  for (const toggle of await detailToggles.all()) await expectInvisibleHitArea(toggle);
  await prCapture.screenshot("phone-setup-actions-320", {
    caption: "Setup and overview controls remain compact at 320px.",
    locator: panel,
  });
  await testPage.emulateMedia({ colorScheme: "dark" });
  await prCapture.screenshot("phone-setup-actions-320-dark", {
    caption: "Phone setup controls remain visible in dark mode.",
    locator: panel,
  });
});

test("draws the New session action inside its 44px target", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Phone new session action", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await apiClient.seedTaskSession(task.id, { state: "IDLE" });
  await testPage.setViewportSize({ width: 393, height: 852 });
  await testPage.goto(`/t/${task.id}`);
  await new SessionPage(testPage).waitForLoad();
  await testPage.getByTestId("mobile-task-picker-trigger").tap();
  const context = testPage.getByTestId("mobile-task-context-drawer");
  const newSession = context.getByTestId("mobile-launch-session");
  await expect(newSession).toBeVisible();
  await expectCompactPhoneAction(newSession);
  await prCapture.screenshot("new-session-action-393", {
    caption: "New session keeps a compact face and full phone hit area.",
    locator: context,
  });
  await testPage.setViewportSize({ width: 320, height: 800 });
  await expectCompactPhoneAction(newSession);
  await prCapture.screenshot("new-session-action-320", {
    caption: "New session remains compact at 320px.",
    locator: context,
  });
  await testPage.emulateMedia({ colorScheme: "dark" });
  await prCapture.screenshot("new-session-action-320-dark", {
    caption: "New session action remains visible in dark mode.",
    locator: context,
  });
});

test("shows the moved workflow step and Changes panel in phone context", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Phone moved step context",
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  const { steps } = await apiClient.listWorkflowSteps(seedData.workflowId);
  const nextStep = steps.find((step) => step.id !== seedData.startStepId);
  expect(nextStep, "the E2E workflow must have a second step").toBeTruthy();
  if (!nextStep) return;
  if (!task.session_id) throw new Error("The task launch did not create a session");

  await waitForSessionDone(apiClient, task.id, task.session_id, "phone context launch settles");
  await apiClient.moveTask(task.id, seedData.workflowId, nextStep.id);
  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();

  const changesFile = "phone-context-changes.txt";
  const git = new GitHelper(
    path.join(backend.tmpDir, "repos", "e2e-repo"),
    makeGitEnv(backend.tmpDir),
  );
  git.createFile(changesFile, "Phone Changes context fixture.\n");

  try {
    await testPage.getByTestId("mobile-task-picker-trigger").tap();
    const context = testPage.getByTestId("mobile-task-context-drawer");
    await expect(context.getByTestId("mobile-task-context-step")).toHaveText(nextStep.name);
    await prCapture.screenshot("phone-context-moved-step", {
      caption: "The phone context drawer shows the task's moved workflow step.",
    });

    await context.getByTestId("mobile-context-view-changes").tap();
    const changesPanel = testPage.getByTestId("mobile-changes-panel");
    await expect(changesPanel).toBeVisible();
    await expect(changesPanel.getByText(changesFile, { exact: true })).toBeVisible({
      timeout: 30_000,
    });
    await expect(changesPanel.getByText(/Loading changes/)).toHaveCount(0);
    await prCapture.screenshot("phone-context-changes", {
      caption: "The phone task view displays the changed file after selecting Changes in context.",
    });
  } finally {
    git.deleteFile(changesFile);
  }
});

test("shows a long phone session list at its scroll end", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Phone long session list", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const sessions = await Promise.all(
    Array.from({ length: 10 }, (_, index) =>
      apiClient.seedTaskSession(task.id, {
        state: "IDLE",
        sessionId: `long-${index}-${task.id}`,
      }),
    ),
  );

  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.goto(`/t/${task.id}`);
  await new SessionPage(testPage).waitForLoad();
  await testPage.getByTestId("mobile-task-picker-trigger").tap();
  const context = testPage.getByTestId("mobile-task-context-drawer");
  const rows = context.getByTestId(/^mobile-session-row-/);
  await expect(rows).toHaveCount(sessions.length);
  const scroller = context.locator(".overflow-y-auto").first();
  await scroller.evaluate((element) => {
    element.scrollTop = Math.floor(element.scrollHeight / 2);
  });
  await expect.poll(() => scroller.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
  await prCapture.screenshot("phone-session-list-scrolled", {
    caption: "The phone context drawer scrolls through a long session list.",
  });
  await scroller.evaluate((element) => {
    element.scrollTop = element.scrollHeight;
  });
  await expect
    .poll(() => scroller.evaluate((element) => element.scrollTop + element.clientHeight))
    .toBeGreaterThanOrEqual((await scroller.evaluate((element) => element.scrollHeight)) - 1);
  await prCapture.screenshot("phone-session-list-end", {
    caption: "The last sessions remain reachable at the end of the phone drawer list.",
  });
});

test("starts sidebar reads only when the wide phone list becomes visible", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Portrait sidebar read gate", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await savePhoneWorkspaceView(apiClient, seedData.workspaceId, {
    id: "phone-archived-view",
    name: "Archived",
    filters: [{ id: "archived-filter", dimension: "archived", op: "is", value: true }],
    sort: { key: "state", direction: "asc" },
    group: "none",
    group_indent: true,
    collapsed_groups: [],
  });
  const portraitReads: string[] = [];
  testPage.on("request", (request) => {
    if (testPage.viewportSize()!.width < 768 && SIDEBAR_QUERY_PATH.test(request.url())) {
      portraitReads.push(request.url());
    }
  });
  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.goto(`/t/${task.id}`);
  await new SessionPage(testPage).waitForLoad();
  await expect(testPage.getByTestId("phone-wide-task-list")).toBeHidden();

  const sidebarRead = waitForSidebarQuery(testPage, () => true);
  await testPage.setViewportSize({ width: 915, height: 412 });
  await expect(testPage.getByTestId("phone-wide-task-list")).toBeVisible();
  expect((await sidebarRead).ok()).toBe(true);
  expect(portraitReads).toEqual([]);
});

test("keeps the wide-phone list, task selection, and separate drafts in one split", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const taskA = await apiClient.createTask(seedData.workspaceId, "Wide phone task A", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const sessionA = await apiClient.seedTaskSession(taskA.id, { state: "IDLE" });
  const taskB = await apiClient.createTask(seedData.workspaceId, "Wide phone task B", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const sessionB = await apiClient.seedTaskSession(taskB.id, { state: "IDLE" });

  await testPage.setViewportSize({ width: 915, height: 412 });
  await testPage.goto("/tasks");
  await expect(testPage.getByTestId("phone-wide-tasks-page")).toBeVisible();
  await expect(testPage.getByTestId("phone-wide-task-selection-prompt")).toContainText(
    "No task selected",
  );
  await prCapture.screenshot("phone-wide-list-without-selection", {
    caption: "Wide phone task list provides a clear empty selection pane.",
  });

  await testPage.goto(`/t/${taskA.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  const list = testPage.getByTestId("phone-wide-task-list");
  await expect(testPage.getByTestId("phone-wide-split")).toBeVisible();
  await expect(list.getByTestId("phone-wide-task-search-input")).toBeVisible();
  await expect(list.getByRole("button", { name: "New task" })).toBeVisible();
  await expect(testPage.getByTestId("mobile-sessions-pill")).toHaveCount(0);
  await prCapture.screenshot("phone-wide-task-split", {
    caption: "Wide phone task list includes search and New task beside the selected chat.",
  });

  const search = list.getByTestId("phone-wide-task-search-input");
  await search.fill(taskB.title);
  await expect(
    list.getByTestId("sidebar-task-item").filter({ hasText: taskB.title }),
  ).toBeVisible();
  await expect(list.getByTestId("sidebar-task-item").filter({ hasText: taskA.title })).toHaveCount(
    0,
  );
  await testPage.setViewportSize({ width: 390, height: 844 });
  await expect(list).toBeHidden();
  await testPage.setViewportSize({ width: 915, height: 412 });
  await expect(search).toHaveValue(taskB.title);
  await expect(
    list.getByTestId("sidebar-task-item").filter({ hasText: taskB.title }),
  ).toBeVisible();
  await search.fill("");

  const draft = () =>
    session.activeChat().locator('.tiptap.ProseMirror[contenteditable="true"]').first();
  await draft().fill("Draft stays with task A");
  const delayedTaskB = await holdTaskEnrichmentRead(testPage, sessionB.session_id);
  await list.getByTestId("sidebar-task-item").filter({ hasText: taskB.title }).tap();
  await expect(testPage).toHaveURL(new RegExp(`/t/${taskB.id}(?:\\?|$)`));
  await delayedTaskB.requestStarted;
  await expect(testPage.getByTestId("mobile-task-picker-trigger")).toContainText(taskB.title);
  await expect(testPage.getByTestId("chat-input-area")).toBeVisible();
  delayedTaskB.release();
  await session.waitForLoad();
  await draft().fill("Draft stays with task B");

  await list.getByTestId("sidebar-task-item").filter({ hasText: taskA.title }).tap();
  await expect(testPage).toHaveURL(new RegExp(`/t/${taskA.id}(?:\\?|$)`));
  await session.waitForLoad();
  await expect(draft()).toContainText("Draft stays with task A");
  await testPage.getByTestId("mobile-task-picker-trigger").tap();
  const context = testPage.getByTestId("mobile-task-context-drawer");
  await expect(context.getByTestId(`mobile-session-row-${sessionA.session_id}`)).toBeVisible();
  await expect(context.getByTestId(`mobile-session-row-${sessionB.session_id}`)).toHaveCount(0);
  await testPage.keyboard.press("Escape");

  await list.getByTestId("sidebar-task-item").filter({ hasText: taskB.title }).tap();
  await expect(testPage).toHaveURL(new RegExp(`/t/${taskB.id}(?:\\?|$)`));
  await session.waitForLoad();
  await expect(draft()).toContainText("Draft stays with task B");
  await prCapture.screenshot("phone-wide-task-switched", {
    caption: "Wide phone keeps task B selected with its own restored draft.",
  });

  await testPage.setViewportSize({ width: 767, height: 412 });
  await expect(testPage.getByTestId("phone-single-pane")).toBeVisible();
  await expect(testPage.getByTestId("phone-wide-task-list")).toBeHidden();
  await testPage.setViewportSize({ width: 768, height: 412 });
  await expect(testPage.getByTestId("phone-wide-split")).toBeVisible();
  await expect(testPage.getByTestId("phone-wide-task-list")).toBeVisible();
  await expect
    .poll(() => testPage.evaluate(() => document.documentElement.scrollWidth))
    .toBeLessThanOrEqual(768);
  await testPage.setViewportSize({ width: 390, height: 844 });
  await expect(testPage.getByTestId("phone-single-pane")).toBeVisible();
  await expect(draft()).toContainText("Draft stays with task B");
  await prCapture.screenshot("phone-rotated-back", {
    caption: "Rotating back to portrait retains the selected task and its draft.",
  });

  await testPage.setViewportSize({ width: 915, height: 412 });
  await testPage.goto("/tasks");
  await expect(testPage.getByTestId("phone-wide-tasks-page")).toBeVisible();
  await expect(testPage.getByTestId("phone-wide-task-selection-prompt")).toBeVisible();
  await expect(testPage.getByTestId("phone-wide-split")).toHaveCount(0);
});

test("shows Settings navigation and touch targets at the wide-phone breakpoint", async ({
  testPage,
}) => {
  await testPage.setViewportSize({ width: 915, height: 412 });
  await testPage.goto("/tasks");
  await testPage.getByTestId("app-nav-trigger").tap();
  await testPage.getByTestId("mobile-sidebar-customize").tap();
  await testPage
    .getByTestId("mobile-sidebar-customization")
    .getByRole("button", { name: "Sidebar layout settings" })
    .tap();
  await expect(testPage).toHaveURL(/\/settings\/preferences\/layouts\?tab=sidebar/);

  const settings = testPage.getByRole("link", { name: "Settings", exact: true });
  const close = testPage.getByTestId("settings-close-button");
  const home = testPage.getByRole("link", { name: "Home", exact: true });
  await expect(settings).toBeVisible();
  await expect(close).toBeVisible();
  await expect(home).toBeVisible();
  for (const [label, control] of [
    ["Settings breadcrumb", settings],
    ["Settings close", close],
    ["Home breadcrumb", home],
  ] as const) {
    const box = await control.boundingBox();
    expect(box, `${label} must have a visible hit area`).not.toBeNull();
    expect(box!.width, `${label} width`).toBeGreaterThanOrEqual(44);
    expect(box!.height, `${label} height`).toBeGreaterThanOrEqual(44);
  }
});

test("shows a Retry action when the mobile session list fails", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Phone session list retry", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const seededSession = await apiClient.seedTaskSession(task.id, { state: "IDLE" });
  const path = `**/api/v1/tasks/${task.id}/sessions`;
  let attempts = 0;
  const failSessionList = async (route: import("@playwright/test").Route) => {
    attempts += 1;
    const retryWasClicked = await testPage.evaluate(
      () =>
        (window as Window & { __e2eSessionListRetryClicked?: boolean })
          .__e2eSessionListRetryClicked === true,
    );
    if (retryWasClicked) {
      await route.continue();
      return;
    }
    await route.fulfill({ status: 503, contentType: "application/json", body: "{}" });
  };
  await testPage.addInitScript(() => {
    document.addEventListener(
      "click",
      (event) => {
        const target = event.target;
        if (target instanceof Element && target.closest('[data-testid="mobile-sessions-retry"]')) {
          (
            window as Window & { __e2eSessionListRetryClicked?: boolean }
          ).__e2eSessionListRetryClicked = true;
        }
      },
      true,
    );
  });
  await testPage.route(path, failSessionList);

  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.goto(`/t/${task.id}`);
  await new SessionPage(testPage).waitForLoad();
  await testPage.getByTestId("mobile-task-picker-trigger").tap();
  const context = testPage.getByTestId("mobile-task-context-drawer");
  const failure = context.getByTestId("mobile-sessions-load-error");
  await expect(failure).toBeVisible();
  expect(attempts).toBeGreaterThan(0);
  await expect(context.getByTestId(`mobile-session-row-${seededSession.session_id}`)).toBeVisible();
  const retry = failure.getByTestId("mobile-sessions-retry");
  await expect(retry).toBeEnabled();
  const retryBox = await retry.boundingBox();
  expect(retryBox).not.toBeNull();
  expect(retryBox!.width).toBeGreaterThanOrEqual(44);
  expect(retryBox!.height).toBeGreaterThanOrEqual(44);
  await waitForFiniteAnimations(testPage.locator("body"));
  await prCapture.screenshot("phone-session-error-cached", {
    caption: "A failed refresh keeps cached sessions visible with a Retry action.",
  });

  const successfulRead = testPage.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === `/api/v1/tasks/${task.id}/sessions` &&
      response.request().method() === "GET" &&
      response.status() === 200,
  );
  await retry.tap();
  await successfulRead;
  await expect(failure).toHaveCount(0);
  await expect(context.getByTestId(`mobile-session-row-${seededSession.session_id}`)).toBeVisible();
  await prCapture.screenshot("phone-session-retry-cached", {
    caption: "Retry clears the session-list error and keeps the recovered session rows.",
  });
});

test("shows and recovers from session-list failure before any cached rows exist", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Phone empty session retry", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const path = `**/api/v1/tasks/${task.id}/sessions`;
  const failSessionList = async (route: import("@playwright/test").Route) => {
    await route.fulfill({ status: 503, contentType: "application/json", body: "{}" });
  };
  await testPage.route(path, failSessionList);

  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.goto(`/t/${task.id}`);
  await new SessionPage(testPage).waitForLoad();
  await testPage.getByTestId("mobile-task-picker-trigger").tap();
  const context = testPage.getByTestId("mobile-task-context-drawer");
  const failure = context.getByTestId("mobile-sessions-load-error");
  await expect(failure).toBeVisible();
  await expect(context.getByTestId(/^mobile-session-row-/)).toHaveCount(0);

  const retry = failure.getByTestId("mobile-sessions-retry");
  await testPage.unroute(path, failSessionList);
  const successfulRead = testPage.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === `/api/v1/tasks/${task.id}/sessions` &&
      response.request().method() === "GET" &&
      response.status() === 200,
  );
  await retry.tap();
  await successfulRead;
  await expect(failure).toHaveCount(0);
  await expect(context.getByText("No sessions yet. Launch one to get started.")).toBeVisible();
});

test("keeps live question and approval state scoped to their sessions", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Phone request context", {
    description: "Two input-capable sessions keep their request state separate.",
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const questionSession = await apiClient.seedTaskSession(task.id, {
    state: "WAITING_FOR_INPUT",
    sessionId: `question-${task.id}`,
  });
  const approvalSession = await apiClient.seedTaskSession(task.id, {
    state: "WAITING_FOR_INPUT",
    sessionId: `approval-${task.id}`,
  });
  const questionTurnStartedAt = new Date().toISOString();
  const questionId = `question-${questionSession.session_id}`;
  const questionSeed = await apiClient.seedSessionMessage(questionSession.session_id, {
    type: "clarification_request",
    content: "Which option should the task use?",
    metadata: {
      pending_id: `pending-${questionSession.session_id}`,
      session_id: questionSession.session_id,
      question_id: questionId,
      question_index: 0,
      question_total: 1,
      status: "pending",
      question: {
        id: questionId,
        title: "Task option",
        prompt: "Which option should the task use?",
        options: [{ option_id: "first", label: "The first option", description: "" }],
      },
    },
    createdAt: questionTurnStartedAt,
    newTurn: true,
    turnStartedAt: questionTurnStartedAt,
  });
  const approvalTurnStartedAt = new Date().toISOString();
  const approvalSeed = await apiClient.seedSessionMessage(approvalSession.session_id, {
    type: "permission_request",
    content: "Run the requested command?",
    metadata: {
      request_id: `request-${approvalSession.session_id}`,
      pending_id: `pending-${approvalSession.session_id}`,
      tool_call_id: `tool-${approvalSession.session_id}`,
      action_type: "command",
      action_details: { command: "git status" },
      status: "pending",
      permission_presentation: "interactive",
      options: [{ option_id: "allow-once", name: "Allow once", kind: "allow_once" }],
    },
    createdAt: approvalTurnStartedAt,
    newTurn: true,
    turnStartedAt: approvalTurnStartedAt,
  });
  const { turns: questionTurns } = await apiClient.listSessionTurns(questionSession.session_id);
  const questionTurn = questionTurns.find((turn) => turn.id === questionSeed.turnId);
  expect(Number.isNaN(Date.parse(questionTurn?.started_at ?? ""))).toBe(false);
  const { turns: approvalTurns } = await apiClient.listSessionTurns(approvalSession.session_id);
  const approvalTurn = approvalTurns.find((turn) => turn.id === approvalSeed.turnId);
  expect(Number.isNaN(Date.parse(approvalTurn?.started_at ?? ""))).toBe(false);

  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();

  const trigger = testPage.getByTestId("mobile-task-picker-trigger");
  const activeSummary = trigger.getByTestId("mobile-task-session-summary");
  await expect(activeSummary).toContainText(/Question|Approval/);
  const activeSummaryText = await activeSummary.innerText();
  if (activeSummaryText.includes("Approval")) {
    await expect(testPage.getByTestId("mobile-task-request-approval")).toHaveCount(0);
  } else {
    await expect(testPage.getByTestId("mobile-task-request-question")).toHaveCount(0);
  }
  await trigger.tap();
  const context = testPage.getByTestId("mobile-task-context-drawer");
  const questionRow = context.getByTestId(`mobile-session-row-${questionSession.session_id}`);
  const approvalRow = context.getByTestId(`mobile-session-row-${approvalSession.session_id}`);
  await expect(
    questionRow.getByTestId(`mobile-session-state-${questionSession.session_id}`),
  ).toHaveText("Question");
  await expect(
    approvalRow.getByTestId(`mobile-session-state-${approvalSession.session_id}`),
  ).toHaveText("Approval");
  await prCapture.screenshot("phone-request-context", {
    caption: "The task context lists the separate live question and approval sessions.",
  });

  await questionRow.tap();
  await expect(activeSummary).toContainText("Question");
  await expect(trigger).toHaveAttribute("aria-label", /Question/);
  await expect(testPage.getByTestId("mobile-task-request-question")).toHaveCount(0);
  await expect(testPage.getByTestId("mobile-task-request-approval")).toBeVisible();
  await expect(context).toHaveCount(0);
  await trigger.tap();
  await expect(context).toBeVisible();
  await expect(questionRow).toHaveAttribute("aria-current", "true");
  await expect(approvalRow).not.toHaveAttribute("aria-current");
  await prCapture.screenshot("phone-question-row-selected", {
    caption: "The question session is selected while the sibling approval stays separately marked.",
  });

  await approvalRow.tap();
  await expect(activeSummary).toContainText("Approval");
  await expect(trigger).toHaveAttribute("aria-label", /Approval/);
  await expect(testPage.getByTestId("mobile-task-request-approval")).toHaveCount(0);
  await expect(testPage.getByTestId("mobile-task-request-question")).toHaveCount(0);
  await expect(context).toHaveCount(0);
  await trigger.tap();
  await expect(context).toBeVisible();
  await expect(approvalRow).toHaveAttribute("aria-current", "true");
  await expect(questionRow).not.toHaveAttribute("aria-current");
  await prCapture.screenshot("phone-approval-row-selected", {
    caption: "The approval session is selected and the sibling question remains in its own row.",
  });
});

test("keeps WAITING_FOR_INPUT without a pending request quiet in the task header and drawer", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Phone idle session status", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const session = await apiClient.seedTaskSession(task.id, { state: "WAITING_FOR_INPUT" });

  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.goto(`/t/${task.id}`);
  await new SessionPage(testPage).waitForLoad();

  const trigger = testPage.getByTestId("mobile-task-picker-trigger");
  await expect(trigger).not.toContainText(/Question|Approval|Waiting for input/);
  await trigger.tap();
  const row = testPage
    .getByTestId("mobile-task-context-drawer")
    .getByTestId(`mobile-session-row-${session.session_id}`);
  await expect(row).toBeVisible();
  await expect(row).not.toContainText(/Question|Approval|Waiting for input/);
  await prCapture.screenshot("phone-waiting-quiet", {
    caption: "A waiting session with no live request stays neutral in the phone header and drawer.",
  });
});

test("keeps a resolved phone request clear in the header and drawer", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Phone resolved request", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const session = await apiClient.seedTaskSession(task.id, { state: "WAITING_FOR_INPUT" });
  await apiClient.seedSessionMessage(session.session_id, {
    type: "clarification_request",
    content: "Which option should the task use?",
    metadata: { status: "answered", answer: "The first option." },
  });

  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.goto(`/t/${task.id}`);
  await new SessionPage(testPage).waitForLoad();
  const trigger = testPage.getByTestId("mobile-task-picker-trigger");
  await expect(trigger).not.toContainText(/Question|Approval|Waiting for input/);
  await trigger.tap();
  const row = testPage
    .getByTestId("mobile-task-context-drawer")
    .getByTestId(`mobile-session-row-${session.session_id}`);
  await expect(row).toBeVisible();
  await expect(row).not.toContainText(/Question|Approval|Waiting for input/);
  await prCapture.screenshot("phone-request-resolved", {
    caption: "A resolved clarification leaves no pending request label on the phone row.",
  });
});
