import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { SidebarFilterPopoverPage } from "../../pages/sidebar-filter-popover";

export type SeededConversation = {
  id: string;
  title: string;
  sessionId: string;
  response: string;
};

const COMPLETED_SESSION_STATES = ["COMPLETED", "WAITING_FOR_INPUT"];

/**
 * Create a completed task whose session owns a prepared task environment.
 * Layout restoration needs a real environment to save and restore; plain
 * seeded sessions do not have one.
 */
export async function seedEnvironmentConversation(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  response: string,
): Promise<SeededConversation & { environmentId: string }> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: `/e2e:message("${response}")`,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error(`${title} did not return a session_id`);

  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(task.id);
        return COMPLETED_SESSION_STATES.includes(sessions[0]?.state ?? "");
      },
      { timeout: 45_000, message: `Waiting for ${title} session to finish` },
    )
    .toBe(true);

  const { sessions } = await apiClient.listTaskSessions(task.id);
  const environmentId = sessions[0]?.task_environment_id;
  if (!environmentId) throw new Error(`${title} session has no task environment`);

  return {
    id: task.id,
    title,
    sessionId: task.session_id,
    response,
    environmentId,
  };
}

export async function seedActiveConversation(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  response: string,
): Promise<SeededConversation> {
  const task = await apiClient.createTask(seedData.workspaceId, title, {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
    state: "COMPLETED",
    agentProfileId: seedData.agentProfileId,
    completedAt: new Date().toISOString(),
  });
  await apiClient.seedSessionMessage(sessionId, { type: "message", content: response });
  await apiClient.updateTaskState(task.id, "COMPLETED");
  return { id: task.id, title, sessionId, response };
}

export async function seedArchivedConversations(
  apiClient: ApiClient,
  seedData: SeedData,
  prefix: string,
): Promise<SeededConversation[]> {
  const results: SeededConversation[] = [];
  for (const suffix of ["A", "B", "C"]) {
    const title = `${prefix} ${suffix}`;
    const response = `${prefix} conversation ${suffix}`;
    const task = await apiClient.createTask(seedData.workspaceId, title, {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
      state: "COMPLETED",
      completedAt: new Date().toISOString(),
    });
    await apiClient.seedSessionMessage(sessionId, { type: "message", content: response });
    await apiClient.updateTaskState(task.id, "COMPLETED");
    await apiClient.archiveTask(task.id);
    results.push({ id: task.id, title, sessionId, response });
  }
  return results;
}

export async function selectArchivedSidebarView(page: Page): Promise<void> {
  const filters = new SidebarFilterPopoverPage(page);
  await filters.addFilterRow();
  await filters.setClauseDimension(0, "Archived");
  await filters.setClauseBooleanValue(0, true);
  await filters.close();
}
