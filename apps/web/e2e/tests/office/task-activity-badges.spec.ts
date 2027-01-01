import { expect, test } from "../../fixtures/office-fixture";
import { watchWs } from "../../helpers/causal-waits";

test("Office task badges follow exact-task activity on load and over WebSocket", async ({
  testPage,
  apiClient,
  officeSeed,
}) => {
  const parent = await apiClient.createTask(officeSeed.workspaceId, "Idle milestone", {
    workflow_id: officeSeed.workflowId,
  });
  const task = await apiClient.createTask(officeSeed.workspaceId, "Review the package", {
    workflow_id: officeSeed.workflowId,
  });
  await expect(
    apiClient.rawRequest("PATCH", "/api/v1/office/tasks/" + parent.id, { status: "in_progress" }),
  ).resolves.toMatchObject({ status: 200 });
  await expect(
    apiClient.rawRequest("PATCH", "/api/v1/office/tasks/" + task.id, {
      status: "in_review",
      parent_id: parent.id,
    }),
  ).resolves.toMatchObject({ status: 200 });

  const agentProfileId = officeSeed.agentId;
  await apiClient.seedTaskSession(task.id, { agentProfileId, state: "RUNNING" });
  const ws = watchWs(testPage);
  await testPage.goto("/office/tasks");
  const parentRow = testPage.getByRole("button", { name: /Idle milestone/ });
  const taskRow = testPage.getByRole("button", { name: /Review the package/ });

  await expect(parentRow).toBeVisible();
  await expect(parentRow.getByText("Live", { exact: true })).toHaveCount(0);
  await expect(taskRow.getByText("Live", { exact: true })).toBeVisible();

  for (const state of ["WAITING_FOR_INPUT", "RUNNING", "IDLE"] as const) {
    const changed = ws.waitForEvent("task.status_summary.updated", {
      where: (payload) => {
        const summary = payload.status_summary as { has_running_session?: boolean } | undefined;
        return (
          payload.task_id === task.id && summary?.has_running_session === (state === "RUNNING")
        );
      },
    });
    await apiClient.seedTaskSession(task.id, { agentProfileId, state });
    await changed;
    if (state === "RUNNING") {
      await expect(taskRow.getByText("Live", { exact: true })).toBeVisible();
    } else {
      await expect(taskRow.getByText("In review", { exact: true })).toBeVisible();
      await expect(taskRow.getByText("Live", { exact: true })).toHaveCount(0);
    }
    await expect(parentRow.getByText("Live", { exact: true })).toHaveCount(0);
  }
});
