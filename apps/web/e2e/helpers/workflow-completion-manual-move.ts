import { expect, type Page } from "@playwright/test";
import { SessionPage } from "../pages/session-page";
import type { ApiClient } from "./api-client";
import { waitForSessionDone } from "./session";

/** Blocks a step on a real PR condition, moves the task by hand, and checks the blocker leaves. */
export async function expectManualMoveClearsCompletionStatus({
  page,
  apiClient,
  seedData,
}: {
  page: Page;
  apiClient: ApiClient;
  seedData: { workspaceId: string; agentProfileId: string; repositoryId: string };
}) {
  const workflow = await apiClient.createWorkflow(
    seedData.workspaceId,
    `Manual move ${Date.now()}`,
  );
  const events = {
    on_enter: [{ type: "auto_start_agent" }],
    on_turn_complete: [{ type: "move_to_next" }],
  };
  const gated = await apiClient.createWorkflowStep(workflow.id, "Gated", 0, {
    is_start_step: true,
    allow_manual_move: true,
    events,
  });
  const next = await apiClient.createWorkflowStep(workflow.id, "Next", 1, {
    allow_manual_move: true,
  });
  const update = await apiClient.rawRequest("PUT", `/api/v1/workflow/steps/${gated.id}`, {
    id: gated.id,
    completion_conditions: { version: 1, state: "open", required_ci: true },
  });
  expect(update.ok).toBe(true);
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    `Manual move task ${Date.now()}`,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: workflow.id,
      workflow_step_id: gated.id,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");
  await waitForSessionDone(apiClient, task.id, task.session_id, "Waiting for gated turn");

  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  const status = page.getByTestId("task-workflow-completion-status");
  await expect(status).toBeVisible();

  await apiClient.moveTask(task.id, workflow.id, next.id);
  await expect(status).toBeHidden();
  await page.reload();
  await session.waitForLoad();
  await expect(status).toBeHidden();
}
