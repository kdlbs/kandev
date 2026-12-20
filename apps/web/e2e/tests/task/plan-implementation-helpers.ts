import type { Page } from "@playwright/test";
import { expect, test, type SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { watchWs } from "../../helpers/causal-waits";
import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import { planScript } from "../../helpers/seed-session-messages";
import { waitForSessionState } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

const RESPONSE = "Implementation has started.";
const EDIT = "Include the retry case";
const DRAFT = "Keep this draft";
const PANEL_ACTION = "plan-toolbar-implement-button";

async function seedPlanningStep(api: ApiClient, seed: SeedData) {
  const workflow = await api.createWorkflow(seed.workspaceId, "Plan and implement");
  const plan = await api.createWorkflowStep(workflow.id, "Plan", 0, { is_start_step: true });
  const work = await api.createWorkflowStep(workflow.id, "Implementation", 1);
  await api.updateWorkflowStep(plan.id, {
    events: {
      on_enter: [{ type: "enable_plan_mode" }, { type: "auto_start_agent" }],
      on_exit: [{ type: "disable_plan_mode" }],
    },
  });
  await api.updateWorkflowStep(work.id, {
    prompt: 'e2e:message("' + RESPONSE + '")',
    events: { on_enter: [{ type: "auto_start_agent" }] },
  });
  const task = await api.createTaskWithAgent(
    seed.workspaceId,
    "Approve the saved plan",
    seed.agentProfileId,
    {
      description: planScript("## Plan\n\nCheck the workflow"),
      workflow_id: workflow.id,
      workflow_step_id: plan.id,
      repository_ids: [seed.repositoryId],
    },
  );
  return { taskId: task.id, sessionId: task.session_id!, workflow, plan, work };
}

export async function checkPlanHandoff(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  surface: "chat" | "panel",
  phone: boolean,
) {
  const ws = watchWs(page);
  const { taskId, sessionId, workflow, plan, work } = await seedPlanningStep(api, seed);
  await page.goto("/t/" + taskId);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await waitForSessionState(api, {
    taskId,
    sessionId,
    expectedState: "WAITING_FOR_INPUT",
    message: "Planning has settled",
    timeout: 45000,
  });
  const panel = surface === "panel";
  if (panel) {
    if (phone) await switchMobileTaskView(page, "Plan");
    await expect(session.planEditor()).toContainText("Check the workflow");
    await session.planEditor().click();
    await page.keyboard.press("ControlOrMeta+End");
    await page.keyboard.insertText(". " + EDIT);
  } else {
    await (await session.composerReady()).fill(DRAFT);
  }
  const action = page.getByTestId(panel ? PANEL_ACTION : "implement-plan-button");
  const activate = () => (phone ? action.tap() : action.press("Enter"));
  await expect(action).toBeEnabled();
  await page.screenshot({ path: test.info().outputPath(surface + ".png") });
  const path = "/api/v1/tasks/" + taskId + "/move";
  const url = "**" + path;
  let moves = 0;
  page.on("request", (request) => {
    if (request.method() === "POST" && request.url().endsWith(path)) moves++;
  });
  if (panel) {
    await page.route(
      url,
      (route) =>
        route.fulfill({ status: 409, json: { code: "task_move_wip_limit", error: "Full" } }),
      { times: 1 },
    );
    await activate();
    const refusal = page
      .getByTestId("toast-message")
      .getByText("The target workflow step is at its WIP limit.");
    await expect(refusal).toBeInViewport({ ratio: 1 });
    await page.screenshot({ path: test.info().outputPath("refusal.png"), animations: "disabled" });
    expect((await api.getTask(taskId)).workflow_step_id).toBe(plan.id);
    expect((await api.getTaskPlan(taskId))?.implementation_started_at).toBeFalsy();
    await expect(session.planEditor()).toContainText(EDIT);
  }
  const moved = page.waitForResponse(url);
  const marked = ws.waitForResponse("task.plan.implementation_started");
  await activate();
  const [response] = await Promise.all([moved, marked]);
  expect(response.ok()).toBe(true);
  expect(response.request().postDataJSON()).toMatchObject({
    workflow_id: workflow.id,
    workflow_step_id: work.id,
  });
  await expect.poll(async () => (await api.getTask(taskId)).workflow_step_id).toBe(work.id);
  await expect
    .poll(
      async () =>
        (await api.listSessionMessages(sessionId)).messages.some(
          (m) => m.author_type === "agent" && m.content.includes(RESPONSE),
        ),
      { timeout: 30000 },
    )
    .toBe(true);
  const saved = await api.getTaskPlan(taskId);
  expect(saved?.implementation_started_session_id).toBe(sessionId);
  if (panel) expect(saved?.content).toContain(EDIT);
  else
    await expect(session.activeChat().getByTestId("chat-input-editor-shell")).toContainText(DRAFT);
  await page.reload();
  await session.waitForLoad();
  expect((await api.getTask(taskId)).workflow_step_id).toBe(work.id);
  if (!phone) await expect(session.stepperStep("Implementation")).toBeVisible();
  else
    await expect(
      session
        .activeChat()
        .getByTestId("workflow-message-badge")
        .filter({ hasText: "Implementation" }),
    ).toHaveAttribute("data-workflow-step-id", work.id);
  await expect(session.activeChat().getByText(RESPONSE, { exact: true })).toBeVisible();
  if (!(await session.planPanel.isVisible())) await session.togglePlanMode();
  if (phone) await switchMobileTaskView(page, "Plan");
  await expect(page.getByTestId(PANEL_ACTION)).toBeDisabled();
  await page.screenshot({ path: test.info().outputPath("reload.png") });
  expect(moves).toBe(panel ? 2 : 1);
  const { messages } = await api.listSessionMessages(sessionId);
  expect(
    messages.filter((m) => m.author_type === "agent" && m.content.includes(RESPONSE)),
  ).toHaveLength(1);
  expect(
    messages.filter(
      (m) =>
        m.author_type === "user" &&
        (m.content.includes("Implement the plan") || m.content.includes(DRAFT)),
    ),
  ).toHaveLength(0);
  expect((await api.listTaskSessions(taskId)).sessions).toHaveLength(1);
}
