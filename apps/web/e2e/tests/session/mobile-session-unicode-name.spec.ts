import { test, expect } from "../../fixtures/test-base";
import { dwell, waitForHttp } from "../../helpers/causal-waits";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { attachGatewayTrafficCapture } from "../../helpers/ws-traffic";
import {
  isBackgroundUpdateNotice,
  observeSessionSelection,
  readSelectionToasts,
  unexpectedSelectionRequests,
} from "../../helpers/session-selection-observation";
import { SessionPage } from "../../pages/session-page";

// Native phone controls expose selection and labels, but no session rename action.
// @covers AC-UI-TASK-AGENT-TAB-RECONCILIATION-002.4
test("mobile: canonical Unicode session names survive native picker selection", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Unicode session picker",
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("Missing session ID");
  const secondary = await apiClient.seedTaskSession(task.id, {
    state: "WAITING_FOR_INPUT",
    agentProfileId: seedData.agentProfileId,
    repositoryId: seedData.repositoryId,
    sessionId: `unicode-${task.id}`,
    startedAt: "2026-01-01T00:01:00Z",
  });
  const initial = "🧭".repeat(109);
  const mixed = `${"漢".repeat(119)}🧭`;
  await apiClient.renameSession(task.session_id, "Opus 5.6 · " + initial);
  await apiClient.renameSession(secondary.session_id, mixed);
  const traffic = attachGatewayTrafficCapture(testPage);
  const lifecycle = observeSessionSelection(testPage);
  await testPage.goto(`/t/${task.id}`);
  await new SessionPage(testPage).waitForLoad();
  const taskContextTrigger = testPage.getByTestId("mobile-task-picker-trigger");
  const sessionSummary = taskContextTrigger.getByTestId("mobile-task-session-summary");
  const taskContext = testPage.getByTestId("mobile-task-context-drawer");
  await testPage.setViewportSize({ width: 360, height: 800 });
  await expect(sessionSummary.getByText(initial, { exact: true })).toBeVisible();
  await expect(sessionSummary.getByText(/^Mock Fast/)).toBeVisible();
  const trigger = testPage
    .getByTestId("mobile-chat-toolbar-left-actions")
    .getByTestId("model-config-trigger");
  await trigger.tap();
  const modelChange = waitForHttp(
    testPage,
    "POST",
    new RegExp(`/api/v1/task-sessions/${task.session_id}/set-(?:model|config-option)$`),
  );
  await testPage.getByRole("option", { name: /Mock Smart/ }).tap();
  await modelChange;
  await expect(trigger).toContainText("Mock Smart");
  await testPage.keyboard.press("Escape");
  await expect(testPage.getByRole("dialog")).toHaveCount(0);
  await waitForFiniteAnimations(testPage.locator("body"));
  await expect(sessionSummary.getByText(/^Mock Smart/)).toBeVisible();
  await testPage.screenshot({ path: test.info().outputPath("active.png") });
  await testPage.reload();
  await new SessionPage(testPage).waitForLoad();
  await expect(sessionSummary.getByText(initial, { exact: true })).toBeVisible();
  await expect(sessionSummary.getByText(/^Mock Smart/)).toBeVisible();
  await taskContextTrigger.tap();
  const primaryRow = taskContext.getByTestId(`mobile-session-row-${task.session_id}`);
  const secondaryRow = taskContext.getByTestId(`mobile-session-row-${secondary.session_id}`);
  await expect(primaryRow.getByText(initial, { exact: true })).toBeVisible();
  await expect(primaryRow.getByText(/^Mock Smart/)).toBeVisible();
  await expect(secondaryRow).toContainText(mixed);
  await secondaryRow.tap();
  await expect(taskContext).toBeHidden();
  await expect(sessionSummary).toContainText(mixed);
  await taskContextTrigger.tap();
  await expect(secondaryRow).toHaveAttribute("aria-current", "true");
  await expect
    .poll(() =>
      traffic.frames.some(
        (frame) =>
          frame.direction === "sent" &&
          frame.action === "session.subscribe" &&
          frame.sessionId === secondary.session_id,
      ),
    )
    .toBe(true);
  await dwell(
    testPage,
    300,
    "negative-assertion",
    "Touch session selection has no lifecycle completion event; observe for an unintended action",
  );
  const toasts = await readSelectionToasts(testPage);
  await test.info().attach("session-selection-observation", {
    body: JSON.stringify({ taskId: task.id, liveSessionId: task.session_id, lifecycle, toasts }),
    contentType: "application/json",
  });
  expect(unexpectedSelectionRequests(lifecycle, task.id, task.session_id)).toEqual([]);
  expect(toasts.filter((toast) => !isBackgroundUpdateNotice(toast))).toEqual([]);
  await expect(testPage.getByTestId("session-tab-rename-input")).toHaveCount(0);
  await expect(testPage.getByTestId("preview-session-tab-rename-input")).toHaveCount(0);
  expect(
    await testPage.evaluate(
      () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
    ),
  ).toBe(true);
  await waitForFiniteAnimations(taskContext);
  await testPage.screenshot({ path: test.info().outputPath("unicode-session-phone.png") });
  await primaryRow.tap();
  await expect(sessionSummary.getByText(initial, { exact: true })).toBeVisible();
  await expect(sessionSummary.getByText(/^Mock Smart/)).toBeVisible();
});

// @covers AC-UI-SESSION-MODEL-LABELS-001.4
test("mobile: an unopened unnamed session is listed with its running model", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Unnamed session picker",
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  const secondary = await apiClient.seedTaskSession(task.id, {
    state: "WAITING_FOR_INPUT",
    agentProfileId: seedData.agentProfileId,
    repositoryId: seedData.repositoryId,
    sessionId: `unnamed-${task.id}`,
    startedAt: "2026-01-01T00:01:00Z",
    metadata: {
      acp_model_state: {
        current_model_id: "mock-smart",
        models: [{ model_id: "mock-smart", name: "Mock Smart" }],
      },
    },
  });
  await testPage.goto(`/t/${task.id}`);
  await new SessionPage(testPage).waitForLoad();
  await testPage.getByTestId("mobile-task-picker-trigger").tap();
  const taskContext = testPage.getByTestId("mobile-task-context-drawer");
  await expect(taskContext.getByTestId(`mobile-session-row-${secondary.session_id}`)).toContainText(
    "Mock Smart",
  );
  await waitForFiniteAnimations(taskContext);
  await testPage.screenshot({ path: test.info().outputPath("phone-sessions.png") });
});
