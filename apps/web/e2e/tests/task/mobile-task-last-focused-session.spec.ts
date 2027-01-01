import { test, expect } from "../../fixtures/test-base";
import { createMultiSessionTask } from "../../helpers/multi-session-task";
import { watchWs } from "../../helpers/causal-waits";
import { waitForActiveTaskSession } from "../../helpers/session-store";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import { SessionPage } from "../../pages/session-page";

// @covers AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.1
test("mobile: returning to a task after a reload opens its last chosen session", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const home = await createMultiSessionTask(apiClient, seedData, "Phone return task", 2);
  const other = await createMultiSessionTask(apiClient, seedData, "Phone other task", 1);
  const [primaryId, secondaryId] = home.sessionIds;
  await apiClient.seedSessionMessage(primaryId, {
    type: "message",
    content: "The primary session has newer activity.",
    authorType: "user",
    createdAt: new Date().toISOString(),
  });
  const session = new SessionPage(testPage);
  const ws = watchWs(testPage);
  const taskContext = testPage.getByTestId("mobile-task-context-drawer");
  const openTaskContext = () => testPage.getByTestId("mobile-task-picker-trigger").tap();
  const switchTask = async (title: string) => {
    await openTaskContext();
    await taskContext.getByTestId("mobile-context-switch-task").tap();
    const sheet = testPage.getByRole("dialog", { name: "Tasks" });
    await sheet.getByTestId("sidebar-task-item").filter({ hasText: title }).tap();
    await expect(sheet).toBeHidden();
  };

  await testPage.goto(`/t/${home.taskId}?sessionId=${primaryId}`);
  await session.waitForLoad();
  await waitForActiveTaskSession(testPage, home.taskId, primaryId);
  await openTaskContext();
  await taskContext.getByTestId(`mobile-session-row-${secondaryId}`).tap();
  await waitForActiveTaskSession(testPage, home.taskId, secondaryId);

  const newTab = await testPage.context().newPage();
  try {
    await newTab.goto(`/t/${home.taskId}`);
    const newTabSession = new SessionPage(newTab);
    await newTabSession.waitForLoad();
    await expect(newTabSession.activeChat()).toHaveAttribute("data-session-id", secondaryId);
  } finally {
    await newTab.close();
  }

  await switchTask("Phone other task");
  await waitForActiveTaskSession(testPage, other.taskId, other.sessionIds[0]);
  await testPage.reload();
  await session.waitForLoad();

  const conversationLoaded = ws.waitForResponse("message.list");
  await switchTask("Phone return task");
  await waitForActiveTaskSession(testPage, home.taskId, secondaryId);
  await conversationLoaded;
  await expect(session.activeChat()).toHaveAttribute("data-session-id", secondaryId);
  await expect(session.activeChat().getByText("response from session 2").last()).toBeVisible();
  await testPage.screenshot({ path: test.info().outputPath("phone-returned.png") });
});

// @covers AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.6
test("mobile: no saved choice opens the most recently active session from the board and URL", async ({
  testPage,
  apiClient,
  seedData,
  browser,
}) => {
  const task = await createMultiSessionTask(apiClient, seedData, "Phone latest activity task", 2);
  const [, latestSessionId] = task.sessionIds;
  const mobile = new MobileKanbanPage(testPage);
  await mobile.goto();
  await mobile.taskCard(task.taskId).tap();

  const boardEntry = new SessionPage(testPage);
  await boardEntry.waitForLoad();
  await waitForActiveTaskSession(testPage, task.taskId, latestSessionId);
  await expect(boardEntry.activeChat()).toHaveAttribute("data-session-id", latestSessionId);

  const origin = new URL(testPage.url()).origin;
  const context = await browser.newContext({
    baseURL: origin,
    viewport: testPage.viewportSize() ?? { width: 393, height: 852 },
  });
  try {
    const directPage = await context.newPage();
    await directPage.goto(`/t/${task.taskId}`);
    const directEntry = new SessionPage(directPage);
    await directEntry.waitForLoad();
    await expect(directEntry.activeChat()).toHaveAttribute("data-session-id", latestSessionId);
  } finally {
    await context.close();
  }
});
