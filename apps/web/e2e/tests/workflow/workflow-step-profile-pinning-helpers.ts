import { expect } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import { waitForLatestSessionDone } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";
import { createWorkflowAgentProfiles } from "./workflow-agent-switch-helpers";

export type StepProfilePinningFixture = {
  taskId: string;
  workflowId: string;
  analysisStepId: string;
  implementStepId: string;
  prStepId: string;
  profileAId: string;
  profileBId: string;
  profileAName: string;
  profileBName: string;
  session: SessionPage;
};

export async function seedStepProfilePinningFixture(
  page: import("@playwright/test").Page,
  apiClient: ApiClient,
  seedData: SeedData,
  name: string,
): Promise<StepProfilePinningFixture> {
  const { profileA, profileB } = await createWorkflowAgentProfiles(
    apiClient,
    seedData.agentProfileId,
  );
  const workflow = await apiClient.createWorkflow(seedData.workspaceId, `${name} Workflow`);
  await apiClient.updateWorkflow(workflow.id, { agent_profile_id: profileA.id });
  const analysis = await apiClient.createWorkflowStep(workflow.id, "Analysis", 0, {
    is_start_step: true,
  });
  const implement = await apiClient.createWorkflowStep(workflow.id, "Implement", 1, {
    agent_profile_id: profileA.id,
    auto_advance_requires_signal: true,
  });
  const pr = await apiClient.createWorkflowStep(workflow.id, "Open PR", 2, {
    session_target: { kind: "step", step_id: implement.id },
    auto_advance_requires_signal: true,
  });
  await apiClient.updateWorkflowStep(analysis.id, {
    prompt: 'e2e:message("analysis ready")\n{{task_prompt}}',
    events: { on_enter: [{ type: "auto_start_agent" }] },
  });
  await apiClient.updateWorkflowStep(implement.id, {
    prompt: 'e2e:message("implement ready")\n{{task_prompt}}',
    events: { on_enter: [{ type: "auto_start_agent" }] },
  });
  await apiClient.updateWorkflowStep(pr.id, {
    prompt: 'e2e:message("pr ready")\n{{task_prompt}}',
    events: { on_enter: [{ type: "auto_start_agent" }] },
  });
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    `${name} Task`,
    profileA.id,
    {
      workflow_id: workflow.id,
      workflow_step_id: analysis.id,
      repository_ids: [seedData.repositoryId],
      executor_profile_id: seedData.worktreeExecutorProfileId,
    },
  );
  await waitForLatestSessionDone(apiClient, task.id, 1, "first agent start must finish", 30_000);
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });

  // Change shared settings after the task's first agent start.
  await apiClient.updateWorkflow(workflow.id, { agent_profile_id: profileB.id });
  await apiClient.updateWorkflowStep(implement.id, { agent_profile_id: profileB.id });

  return {
    taskId: task.id,
    workflowId: workflow.id,
    analysisStepId: analysis.id,
    implementStepId: implement.id,
    prStepId: pr.id,
    profileAId: profileA.id,
    profileBId: profileB.id,
    profileAName: profileA.name,
    profileBName: profileB.name,
    session,
  };
}

export async function waitForTaskStep(apiClient: ApiClient, taskId: string, stepId: string) {
  await expect
    .poll(async () => (await apiClient.getTask(taskId)).workflow_step_id, { timeout: 15_000 })
    .toBe(stepId);
}

export async function moveTaskWithStepAgent(
  apiClient: ApiClient,
  taskId: string,
  workflowId: string,
  workflowStepId: string,
  stepAgentProfileId?: string,
) {
  const response = await apiClient.rawRequest("POST", `/api/v1/tasks/${taskId}/move`, {
    workflow_id: workflowId,
    workflow_step_id: workflowStepId,
    ...(stepAgentProfileId !== undefined ? { step_agent_profile_id: stepAgentProfileId } : {}),
  });
  if (!response.ok) {
    throw new Error(`move failed (${response.status}): ${await response.text()}`);
  }
  return response.json();
}

/** Every session of the task as `id:profile`, so an extra or replaced session shows. */
export async function sessionProfiles(apiClient: ApiClient, taskId: string) {
  const { sessions } = await apiClient.listTaskSessions(taskId);
  return sessions.map((session) => `${session.id}:${session.agent_profile_id}`).sort();
}

export async function refuseNextMove(
  page: import("@playwright/test").Page,
  taskId: string,
  code: string,
) {
  await page.route(
    `**/api/v1/tasks/${taskId}/move`,
    (route) =>
      route.fulfill({
        status: 409,
        contentType: "application/json",
        body: JSON.stringify({ error: "move refused", code }),
      }),
    { times: 1 },
  );
}
