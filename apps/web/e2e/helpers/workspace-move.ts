import type { ApiClient } from "./api-client";
import type { SeedData } from "../fixtures/test-base";
import { expect } from "@playwright/test";

export type WorkspaceMoveFixture = Awaited<ReturnType<typeof seedWorkspaceMove>>;

/**
 * Two same-owner workspaces whose `Work` steps have identical saved settings,
 * plus a destination `Review` step whose prompt differs (an incompatible step).
 */
export async function seedWorkspaceMove(api: ApiClient, seed: SeedData, label: string) {
  const sourceWorkflow = await api.createWorkflow(seed.workspaceId, `${label} board`);
  const sourceStep = await api.createWorkflowStep(sourceWorkflow.id, "Work", 0);
  const destination = await api.createWorkspace(`${label} destination workspace`);
  const destinationWorkflow = await api.createWorkflow(destination.id, `${label} delivery`);
  const destinationStep = await api.createWorkflowStep(destinationWorkflow.id, "Work", 0);
  const incompatibleStep = await api.createWorkflowStep(destinationWorkflow.id, "Review", 1);
  await api.updateWorkflowStep(incompatibleStep.id, { prompt: "Different review instructions" });
  return {
    sourceWorkflow,
    sourceStep,
    destination,
    destinationWorkflow,
    destinationStep,
    incompatibleStep,
  };
}

/**
 * Changes a destination step's saved settings after the form's advisory
 * compatibility read, so the transfer is refused when it revalidates at commit.
 */
export async function divergeStepSettings(api: ApiClient, stepId: string) {
  await api.updateWorkflowStep(stepId, { prompt: "Changed after the move form opened" });
}

/** Restores the default step settings changed by divergeStepSettings. */
export async function restoreStepSettings(api: ApiClient, stepId: string) {
  await api.updateWorkflowStep(stepId, { prompt: "" });
}

/** A running mock turn that writes a marker before and waits on the gate file before finishing. */
export function runningTurnScript(label: string, gatePath: string) {
  return [
    `e2e:message("${label} before move")`,
    `e2e:await_file(${JSON.stringify(gatePath)})`,
    `e2e:message("${label} after move")`,
  ].join("\n");
}

/** Starts a repository-backed task and waits until its gated turn is running. */
export async function startRepositoryTask(
  api: ApiClient,
  seed: SeedData,
  fixture: WorkspaceMoveFixture,
  gatePath: string,
  label: string,
) {
  const task = await api.createTaskWithAgent(
    seed.workspaceId,
    `Repository in use ${label}`,
    seed.agentProfileId,
    {
      workflow_id: fixture.sourceWorkflow.id,
      workflow_step_id: fixture.sourceStep.id,
      repository_ids: [seed.repositoryId],
      description: runningTurnScript(label, gatePath),
    },
  );
  await expect
    .poll(
      async () =>
        (await api.listTaskSessions(task.id)).sessions.map((session) => session.state).join(),
      { timeout: 30_000 },
    )
    .toBe("RUNNING");
  return task;
}

/** Builds the exact transfer body from a canonical task read. */
export async function transferBody(
  api: ApiClient,
  taskId: string,
  destination: { workspaceId: string; workflowId: string; stepId: string },
  key: string,
) {
  const task = await api.getTask(taskId);
  return {
    expected_source_workspace_id: task.workspace_id ?? "",
    expected_source_workflow_id: task.workflow_id ?? "",
    expected_source_workflow_step_id: task.workflow_step_id ?? "",
    expected_task_updated_at: task.updated_at ?? "",
    destination_workspace_id: destination.workspaceId,
    destination_workflow_id: destination.workflowId,
    destination_workflow_step_id: destination.stepId,
    idempotency_key: key,
  };
}
