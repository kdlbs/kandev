import { expect, test } from "../../fixtures/office-fixture";

test("Office review status stays readable in the phone task list", async ({
  testPage,
  apiClient,
  officeSeed,
}) => {
  const task = await apiClient.createTask(
    officeSeed.workspaceId,
    "Review the Windows build from the outpost patrol milestone",
    { workflow_id: officeSeed.workflowId },
  );
  const update = await apiClient.rawRequest("PATCH", "/api/v1/office/tasks/" + task.id, {
    status: "in_review",
  });
  expect(update.status).toBe(200);

  await testPage.goto("/office/tasks");
  const row = testPage.getByRole("button", {
    name: /Review the Windows build from the outpost patrol milestone/,
  });
  await expect(row.getByText("In review", { exact: true })).toBeInViewport({ ratio: 1 });
  await expect(row.getByText("Live", { exact: true })).toHaveCount(0);
});
