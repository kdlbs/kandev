import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import { holdTaskEnrichmentRead } from "../../helpers/task-navigation-efficiency";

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
  await testPage.getByTestId("mobile-customize-sidebar-button").tap();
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
  expect(attempts).toBeGreaterThan(0);
  await expect(context.getByTestId(`mobile-session-row-${seededSession.session_id}`)).toBeVisible();
  const retry = failure.getByTestId("mobile-sessions-retry");
  await expect(retry).toBeEnabled();
  const retryBox = await retry.boundingBox();
  expect(retryBox).not.toBeNull();
  expect(retryBox!.width).toBeGreaterThanOrEqual(44);
  expect(retryBox!.height).toBeGreaterThanOrEqual(44);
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

test("shows live question and approval markers only for their owning sessions", async ({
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
  await apiClient.seedSessionMessage(questionSession.session_id, {
    type: "clarification_request",
    content: "Which option should the task use?",
    metadata: { status: "pending" },
  });
  await apiClient.seedSessionMessage(approvalSession.session_id, {
    type: "permission_request",
    content: "Run the requested command?",
    metadata: { status: "pending", permission_presentation: "interactive" },
  });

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
    caption: "Question and approval labels remain on their respective session rows.",
  });
});

test("keeps WAITING_FOR_INPUT without a pending request quiet in the task header and drawer", async ({
  testPage,
  apiClient,
  seedData,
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
});
