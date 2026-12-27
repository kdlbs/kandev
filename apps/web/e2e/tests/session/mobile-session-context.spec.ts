import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";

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
