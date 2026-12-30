import type { ApiClient } from "./api-client";
import type { SeedData } from "../fixtures/test-base";
import { waitForSessionDone } from "./session";

/** Create a task whose `count` settled mock-agent sessions share one environment. */
export async function createMultiSessionTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  count: number,
): Promise<{ taskId: string; sessionIds: string[] }> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("Missing primary session ID");
  const sessionIds = [task.session_id];
  await waitForSessionDone(apiClient, task.id, task.session_id, "first session settles", 60_000);
  for (let index = 1; index < count; index += 1) {
    const launched = await apiClient.launchSession(
      {
        task_id: task.id,
        agent_profile_id: seedData.agentProfileId,
        executor_profile_id: seedData.worktreeExecutorProfileId,
        workflow_step_id: seedData.startStepId,
        prompt: `e2e:message("response from session ${index + 1}")`,
      },
      60_000,
    );
    await waitForSessionDone(apiClient, task.id, launched.session_id, "session settles", 60_000);
    sessionIds.push(launched.session_id);
  }
  await apiClient.setPrimarySession(task.session_id);
  return { taskId: task.id, sessionIds };
}
