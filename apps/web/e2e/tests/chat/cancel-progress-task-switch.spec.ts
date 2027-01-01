import { randomUUID } from "node:crypto";
import { writeFile } from "node:fs/promises";
import { join } from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { waitForSessionDone, seedIdleSession } from "../../helpers/session";
import { waitForActiveSessionCancellationPending } from "../../helpers/session-store";

test.describe("Cancel progress across task switches", () => {
  let releaseBackendEnv: (() => Promise<void>) | undefined;

  test.beforeEach(async ({ backend }) => {
    releaseBackendEnv = await backend.useEnv({
      KANDEV_E2E_PROMPT_CANCEL_JOIN_TIMEOUT: "120s",
    });
  });

  test.afterEach(async () => {
    await releaseBackendEnv?.();
    releaseBackendEnv = undefined;
  });

  test("keeps backend-owned cancel progress across task switches", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(120_000);

    const taskB = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Cancel progress B",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!taskB.session_id) throw new Error("Task B did not return a session_id");
    await waitForSessionDone(
      apiClient,
      taskB.id,
      taskB.session_id,
      "Task B should finish its seed turn before switching to it",
    );

    const releasePath = join(backend.tmpDir, `cancel-task-switch-${randomUUID()}.release`);
    const { agents } = await apiClient.listAgents();
    const mock = agents.find((agent) => agent.name === "mock-agent");
    if (!mock) throw new Error("The mock agent is unavailable");
    const profile = await apiClient.createAgentProfile(mock.id, "Task switch cancel fixture", {
      model: "mock-fast",
      env_vars: [{ key: "E2E_MOCK_AGENT_CANCEL_RELEASE_FILE", value: releasePath }],
    });
    const releaseCancellation = () => writeFile(releasePath, "release");

    try {
      const session = await seedIdleSession(
        testPage,
        apiClient,
        { ...seedData, agentProfileId: profile.id },
        "Cancel progress A",
      );
      const acceptanceMarker = "Task switch cancel prompt accepted";
      await session.sendMessage(`/e2e:cancel-hold ${acceptanceMarker}`);
      await expect(session.activeChat().getByText(acceptanceMarker, { exact: true })).toBeVisible();

      const activeCancel = session.activeChat().getByTestId("cancel-agent-button");
      await expect(activeCancel).toBeVisible({ timeout: 15_000 });
      await activeCancel.click();
      await waitForActiveSessionCancellationPending(testPage, true);
      await expect(activeCancel).toBeDisabled();
      await expect(activeCancel.getByRole("status", { name: "Cancelling..." })).toBeVisible();

      await expect(session.sidebar.getByText("Cancel progress B", { exact: true })).toBeVisible({
        timeout: 15_000,
      });
      await session.clickTaskInSidebar("Cancel progress B");
      await expect(testPage).toHaveURL(new RegExp(`/t/${taskB.id}$`));
      await session.showSessionContext();
      await expect(session.idleInput()).toBeVisible({ timeout: 15_000 });

      await session.clickTaskInSidebar("Cancel progress A");
      await expect(testPage).not.toHaveURL(new RegExp(`/t/${taskB.id}$`));
      await session.showSessionContext();

      const remountedCancel = session.activeChat().getByTestId("cancel-agent-button");
      await expect(remountedCancel).toBeVisible({ timeout: 15_000 });
      await expect(remountedCancel).toBeDisabled();
      await expect(remountedCancel.getByRole("status", { name: "Cancelling..." })).toBeVisible();

      await releaseCancellation();
      await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });
      await waitForActiveSessionCancellationPending(testPage, false);
      await expect(remountedCancel).not.toBeVisible({ timeout: 15_000 });
    } finally {
      await releaseCancellation();
      await apiClient.deleteAgentProfile(profile.id, true);
    }
  });
});
