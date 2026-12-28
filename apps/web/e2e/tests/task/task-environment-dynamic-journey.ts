import { expect, type Page } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { openTaskSession, waitForSessionDone } from "../../helpers/session";
import {
  expectNoHorizontalOverflow,
  openDesktopEnvironmentPanel,
  openPhoneEnvironmentPanel,
} from "./task-environment-panel-helpers";

const CANDIDATE_KEY = "E2E_DYNAMIC_LEVEL";

async function createCandidate(apiClient: ApiClient, seedData: SeedData, name: string) {
  const { agents } = await apiClient.listAgents();
  const agent = agents.find((candidate) =>
    candidate.profiles?.some((profile) => profile.id === seedData.agentProfileId),
  );
  const seeded = agent?.profiles?.find((profile) => profile.id === seedData.agentProfileId);
  if (!agent || !seeded) throw new Error("seeded agent profile is unavailable");
  return apiClient.createAgentProfile(agent.id, name, {
    model: seeded.model,
    env_vars: [{ key: CANDIDATE_KEY, value: "before" }],
  });
}

/** A dynamic session lists and compares the profile that actually runs. */
export async function runDynamicProfileEnvironmentJourney(
  page: Page,
  apiClient: ApiClient,
  backend: BackendContext,
  seedData: SeedData,
  mobile: boolean,
): Promise<void> {
  const releaseFeature = await backend.useEnv({ KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true" });
  const label = mobile ? "Phone" : "Desktop";
  let taskId = "";
  let dynamicId = "";
  try {
    const candidate = await createCandidate(apiClient, seedData, `${label} routed candidate`);
    const dynamic = await apiClient.createDynamicAgentProfile(`${label} environment router`, [
      {
        executionProfileId: candidate.id,
        enabled: true,
        unclassifiedEnabled: false,
        consecutiveFailureThreshold: 0,
      },
    ]);
    dynamicId = dynamic.id;
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      `${label} dynamic profile environment`,
      dynamic.id,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
        executor_profile_id: seedData.worktreeExecutorProfileId,
      },
    );
    taskId = task.id;
    if (!task.session_id) throw new Error("dynamic task did not return a session_id");
    await waitForSessionDone(apiClient, task.id, task.session_id, "dynamic profile turn", 60_000);

    await openTaskSession(page, task.id);
    const openPanel = () =>
      mobile ? openPhoneEnvironmentPanel(page) : openDesktopEnvironmentPanel(page);
    let panel = await openPanel();
    const group = panel.getByTestId("env-group-agent-profile");
    await expect(group).toContainText(candidate.name);
    await expect(group).toContainText(CANDIDATE_KEY);
    // Wait for the initial comparison to finish, so the later notice comes from the update.
    await expect(panel.getByTestId("env-pending-status")).toHaveAttribute("data-status", "current");
    await expect(panel.getByTestId("env-apply-notice")).toHaveCount(0);

    await apiClient.updateAgentProfile(candidate.id, {
      env_vars: [{ key: CANDIDATE_KEY, value: "after" }],
    });
    await expect(panel.getByTestId("env-apply-notice")).toContainText(CANDIDATE_KEY);

    await page.reload();
    // The desktop layout restores the Environment tab over the chat; phones
    // return to the chat view.
    panel = mobile ? await openPhoneEnvironmentPanel(page) : page.getByTestId("environment-panel");
    await expect(panel.getByTestId("env-apply-notice")).toContainText(CANDIDATE_KEY);
    if (mobile) await expectNoHorizontalOverflow(page);
  } finally {
    // The backend override is worker-scoped, so it is released even when cleanup fails.
    try {
      if (taskId) await apiClient.deleteTask(taskId, { discardWorktreeChanges: true });
      if (dynamicId) await apiClient.deleteAgentProfile(dynamicId, true);
    } finally {
      await releaseFeature();
    }
  }
}
