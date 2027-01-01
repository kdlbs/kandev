import { expect } from "../../fixtures/test-base";
import type { Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";

export type EarlyStopWorkflow = {
  workflowId: string;
  workingStepId: string;
  doneStepId: string;
  name: string;
  marker: string;
};

const STEP_AGENT_MARKER = "early stop turn completed without a signal";

export async function createEarlyStopWorkflow(
  apiClient: ApiClient,
  workspaceId: string,
  name: string,
): Promise<EarlyStopWorkflow> {
  const workflow = await apiClient.createWorkflow(workspaceId, name);
  const working = await apiClient.createWorkflowStep(workflow.id, "Working", 0, {
    is_start_step: true,
  });
  const done = await apiClient.createWorkflowStep(workflow.id, "Done", 1);
  await apiClient.updateWorkflowStep(working.id, {
    prompt: `e2e:message(${JSON.stringify(STEP_AGENT_MARKER)})\n{{task_prompt}}`,
    events: {
      on_enter: [{ type: "auto_start_agent" }],
      on_turn_complete: [{ type: "move_to_step", config: { step_id: done.id } }],
    },
    auto_advance_requires_signal: true,
  });

  return {
    workflowId: workflow.id,
    workingStepId: working.id,
    doneStepId: done.id,
    name,
    marker: STEP_AGENT_MARKER,
  };
}

export async function configureEarlyStopInSettings(
  page: Page,
  apiClient: ApiClient,
  workspaceId: string,
  workflow: EarlyStopWorkflow,
  touch = false,
) {
  const settings = new WorkflowSettingsPage(page);
  await settings.goto(workspaceId);
  const card = await settings.findWorkflowCard(workflow.name);
  const panel = await settings.addStepOption(card, "Working", "continue-after-early-stop", touch);
  const count = panel.getByTestId(`${workflow.workingStepId}-early-stop-max-continues-input`);
  await count.fill("1");
  await expect(count).toHaveValue("1");
  await expect(panel.getByRole("combobox", { name: "Ask after the limit" })).toContainText("Me");
  await settings.saveChanges(touch);

  await settings.goto(workspaceId);
  const reloadedCard = await settings.findWorkflowCard(workflow.name);
  const reloadedPanel = await settings.selectStep(reloadedCard, "Working", touch);
  const reloadedOption = settings.stepOption(
    reloadedCard,
    workflow.workingStepId,
    "continue-after-early-stop",
  );
  await expect(reloadedOption).toBeVisible();
  await expect(
    reloadedPanel.getByTestId(`${workflow.workingStepId}-early-stop-max-continues-input`),
  ).toHaveValue("1");
  expect(
    (await apiClient.listWorkflowSteps(workflow.workflowId)).steps.find(
      (step) => step.id === workflow.workingStepId,
    )?.early_stop,
  ).toEqual({ max_continues: 1, then: "user" });
  return { settings, card: reloadedCard, panel: reloadedPanel, option: reloadedOption };
}

export async function startEarlyStopTask(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  workflow: EarlyStopWorkflow,
  { title, mobile = false }: { title: string; mobile?: boolean },
) {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "Early-stop continuation journey",
      repository_ids: [seedData.repositoryId],
      workflow_id: workflow.workflowId,
      workflow_step_id: workflow.workingStepId,
    },
  );
  if (!task.session_id) throw new Error("Early-stop task did not return a session id");

  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  if (mobile) {
    await session.waitForLoad();
  } else {
    await session.showSessionContext();
  }
  if (mobile) {
    await expect
      .poll(async () => (await apiClient.getTask(task.id)).workflow_step_id, { timeout: 15_000 })
      .toBe(workflow.workingStepId);
  } else {
    await expect(session.stepperStep("Working")).toHaveAttribute("aria-current", "step", {
      timeout: 15_000,
    });
  }
  const marker = session
    .activeChat()
    .getByTestId("agent-message-highlight")
    .filter({ hasText: workflow.marker });
  try {
    await expect(marker).toHaveCount(1, { timeout: 60_000 });
  } catch (error) {
    const identity = await apiClient.getQueueSessionIdentity(task.id, task.session_id);
    const [queue, taskSessions] = await Promise.all([
      apiClient.getQueueStatus(identity),
      apiClient.listTaskSessions(task.id),
    ]);
    const sessionState = taskSessions.sessions.find((item) => item.id === task.session_id)?.state;
    throw new Error(
      `The early-stop continuation did not start: state=${sessionState}, queue=${JSON.stringify(queue)}`,
      { cause: error },
    );
  }
  const continuationMessages = session
    .activeChat()
    .getByTestId("user-message-bubble")
    .filter({ hasText: /\(\d+ of 1\)/ });
  await expect(continuationMessages).toHaveCount(1, {
    timeout: 30_000,
  });
  await expect(
    session.activeChat().getByTestId("workflow-message-badge").filter({ hasText: "Working" }),
  ).not.toHaveCount(0);
  await expect(session.activeChat().getByText(/The limit of 1 was reached/)).toHaveCount(1, {
    timeout: 30_000,
  });
  // The limit message is the terminal state for this journey. Recheck the
  // user-message bubbles after it appears so a later agent reply cannot hide a
  // second continuation behind text that quotes the same prompt.
  await expect(continuationMessages).toHaveCount(1);
  await expect
    .poll(async () => (await apiClient.getTask(task.id)).workflow_step_id, { timeout: 15_000 })
    .toBe(workflow.workingStepId);
  return { task, session };
}

export async function expectEarlyStopJourneyAfterReload(
  page: Page,
  apiClient: ApiClient,
  taskId: string,
  workingStepId: string,
) {
  await page.reload();
  const session = new SessionPage(page);
  await session.waitForLoad();
  await expect(
    session
      .activeChat()
      .getByTestId("user-message-bubble")
      .filter({ hasText: /\(\d+ of 1\)/ }),
  ).toHaveCount(1);
  await expect(session.activeChat().getByText(/The limit of 1 was reached/)).toHaveCount(1);
  await expect
    .poll(async () => (await apiClient.getTask(taskId)).workflow_step_id)
    .toBe(workingStepId);
}
