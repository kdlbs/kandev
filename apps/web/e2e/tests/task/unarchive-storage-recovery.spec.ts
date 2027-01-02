import fs from "node:fs";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { submitStorageReviewFor } from "../../helpers/storage-maintenance";

test("unarchive restores a quarantined workspace before branch recovery", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Archived storage recovery", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await apiClient.archiveTask(task.id);
  const root = path.join(backend.tmpDir, ".kandev", "tasks", seedData.workspaceId, task.id);
  const artifact = path.join(root, "node_modules", "fixture", "index.js");
  fs.mkdirSync(path.dirname(artifact), { recursive: true });
  fs.writeFileSync(artifact, "restore-before-branch-probe");
  fs.writeFileSync(
    path.join(root, ".kandev-workspace.json"),
    JSON.stringify({
      task_id: task.id,
      workspace_id: seedData.workspaceId,
      task_dir_name: task.id,
      layout_version: 2,
      created_at: "2026-06-01T00:00:00Z",
    }),
  );
  const old = new Date(Date.now() - 8 * 24 * 60 * 60 * 1000);
  fs.utimesSync(root, old, old);

  await testPage.goto("/settings/system/storage");
  await expect(testPage.getByTestId("storage-review-open")).toBeEnabled({ timeout: 30_000 });
  await submitStorageReviewFor(testPage, ["workspaces"]);
  await expect
    .poll(() => fs.existsSync(root), { timeout: 30_000, message: "quarantined workspace removed" })
    .toBe(false);

  await testPage.goto(`/t/${task.id}`);
  const responsePromise = testPage.waitForResponse((response) =>
    response.url().endsWith(`/api/v1/tasks/${task.id}/unarchive`),
  );
  await testPage.getByTestId("task-unarchive-button").click();
  const response = await responsePromise;
  const body = (await response.json()) as {
    unarchived_ids: string[];
    workspace_recovery: Array<{ status: string }>;
  };
  expect(body.unarchived_ids).toEqual([task.id]);
  expect(body.workspace_recovery).toEqual([expect.objectContaining({ status: "restored" })]);
  expect(body).toHaveProperty("recovery");
  await expect.poll(() => fs.existsSync(artifact)).toBe(true);
  await expect(
    testPage.getByTestId("toast-message").getByText("Task unarchived", { exact: true }),
  ).toBeVisible();
});

test("unarchive warns when a quarantined workspace cannot be restored", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Unarchive storage warning", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await apiClient.archiveTask(task.id);
  const root = path.join(backend.tmpDir, ".kandev", "tasks", seedData.workspaceId, task.id);
  fs.mkdirSync(path.join(root, "node_modules", "fixture"), { recursive: true });
  fs.writeFileSync(path.join(root, "node_modules", "fixture", "index.js"), "quarantine-me");
  fs.writeFileSync(
    path.join(root, ".kandev-workspace.json"),
    JSON.stringify({
      task_id: task.id,
      workspace_id: seedData.workspaceId,
      task_dir_name: task.id,
      layout_version: 2,
      created_at: "2026-06-01T00:00:00Z",
    }),
  );
  const old = new Date(Date.now() - 8 * 24 * 60 * 60 * 1000);
  fs.utimesSync(root, old, old);

  await testPage.goto("/settings/system/storage");
  await expect(testPage.getByTestId("storage-review-open")).toBeEnabled({ timeout: 30_000 });
  await submitStorageReviewFor(testPage, ["workspaces"]);
  await expect
    .poll(() => fs.existsSync(root), { timeout: 30_000, message: "quarantined workspace removed" })
    .toBe(false);

  // An existing destination makes the quarantine restore fail while the task itself can unarchive.
  fs.mkdirSync(root, { recursive: true });
  await testPage.goto(`/t/${task.id}`);
  const unarchiveButton = testPage.getByTestId("task-unarchive-button");
  const responsePromise = testPage.waitForResponse((response) =>
    response.url().endsWith(`/api/v1/tasks/${task.id}/unarchive`),
  );
  await unarchiveButton.click();
  const response = await responsePromise;
  const body = (await response.json()) as {
    unarchived_ids: string[];
    workspace_recovery: Array<{ status: string; message?: string }>;
  };

  expect(body.unarchived_ids).toEqual([task.id]);
  expect(body.workspace_recovery).toEqual([expect.objectContaining({ status: "failed" })]);
  const toast = testPage.getByTestId("toast-message");
  await expect(toast).toContainText("Stored workspace files could not be restored.");
  await expect(toast).not.toContainText(root);
  await expect(unarchiveButton).toHaveCount(0);
  await prCapture.screenshot("task-unarchive-storage-warning", {
    locator: toast,
    caption:
      "The task stays open after unarchive and the toast names the stored-file recovery warning.",
  });
});
