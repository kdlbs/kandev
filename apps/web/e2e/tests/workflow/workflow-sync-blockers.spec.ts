import { test, expect } from "../../fixtures/test-base";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";
import type { ApiClient } from "../../helpers/api-client";

const GITLAB_PROJECT = "platform/workflow-sync-blockers";
const SYNC_DIR = ".kandev/workflows";

const OLD_YAML = `version: 1
type: kandev_workflow
workflows:
  - name: Build
    description: Old build definition
    steps:
      - name: Review
        position: 0
        color: bg-blue-500
        is_start_step: true
        allow_manual_move: true
      - name: Check release
        position: 1
        color: bg-green-500
        allow_manual_move: true`;

const REPLACED_YAML = `version: 1
type: kandev_workflow
workflows:
  - name: Build
    description: Replacement build definition
    steps:
      - name: Ship
        position: 0
        color: bg-blue-500
        is_start_step: true
        allow_manual_move: true
        events:
          on_enter:
            - type: auto_start_agent`;

const PLACEHOLDER_YAML = `version: 1
type: kandev_workflow
workflows:
  - name: Legacy placeholder
    steps:
      - name: Archive
        position: 0
        color: bg-gray-500
        is_start_step: true
        allow_manual_move: true`;

async function configureSync(apiClient: ApiClient, workspaceId: string) {
  await apiClient.configureGitLab(workspaceId);
  const configured = await apiClient.rawRequest(
    "POST",
    `/api/v1/workflow-sync/config?workspace_id=${encodeURIComponent(workspaceId)}`,
    {
      provider: "gitlab",
      project_path: GITLAB_PROJECT,
      branch: "main",
      path: SYNC_DIR,
      interval_seconds: 300,
      poll_enabled: false,
    },
  );
  expect(configured.ok).toBe(true);
}

async function seedFiles(
  apiClient: ApiClient,
  workspaceId: string,
  files: Array<{ path: string; content: string }>,
) {
  await apiClient.mockGitLabAddRepoFiles(workspaceId, GITLAB_PROJECT, "main", files);
}

async function forceSync(apiClient: ApiClient, workspaceId: string) {
  const response = await apiClient.rawRequest(
    "POST",
    `/api/v1/workflow-sync/sync?workspace_id=${encodeURIComponent(workspaceId)}`,
  );
  expect(response.ok).toBe(true);
  return (await response.json()) as {
    config: { last_warnings?: string[]; last_blocked_workflows?: unknown[] };
    result: { warnings: string[] };
  };
}

async function findSyncedWorkflow(apiClient: ApiClient, workspaceId: string, sourcePath: string) {
  const { workflows } = await apiClient.listWorkflows(workspaceId);
  return workflows.find(
    (workflow) => workflow.name === "Build" && workflow.source_path === sourcePath,
  );
}

test.describe("workflow sync blockers", () => {
  test("resolves a replaced workflow", async ({ testPage, apiClient, seedData }) => {
    const workspaceId = seedData.workspaceId;
    const oldSourcePath = `${SYNC_DIR}/old-build.yml`;
    const newSourcePath = `${SYNC_DIR}/new-build.yml`;
    await configureSync(apiClient, workspaceId);
    await seedFiles(apiClient, workspaceId, [
      { path: oldSourcePath, content: OLD_YAML },
      { path: `${SYNC_DIR}/placeholder.yml`, content: PLACEHOLDER_YAML },
      { path: newSourcePath, content: REPLACED_YAML },
    ]);
    await forceSync(apiClient, workspaceId);

    const oldWorkflow = await findSyncedWorkflow(apiClient, workspaceId, oldSourcePath);
    expect(oldWorkflow).toBeDefined();
    const { steps } = await apiClient.listWorkflowSteps(oldWorkflow!.id);
    const review = steps.find((step) => step.name === "Review");
    expect(review).toBeDefined();

    const first = await apiClient.createTask(workspaceId, "Review logs", {
      workflow_id: oldWorkflow!.id,
      workflow_step_id: review!.id,
    });
    const second = await apiClient.createTask(workspaceId, "Check release", {
      workflow_id: oldWorkflow!.id,
      workflow_step_id: review!.id,
    });

    // Replace the old definition in place with a different workflow and add
    // the same-name replacement at a new source path. The old Build workflow
    // must be retained because it still owns tasks.
    await seedFiles(apiClient, workspaceId, [
      {
        path: `${SYNC_DIR}/old-build.yml`,
        content: PLACEHOLDER_YAML.replace("Legacy placeholder", "Moved placeholder"),
      },
      { path: newSourcePath, content: REPLACED_YAML },
    ]);

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(workspaceId);
    const status = testPage.getByTestId("workflow-sync-status");
    const syncResponse = testPage.waitForResponse(
      (response) =>
        response.url().includes("/api/v1/workflow-sync/sync") &&
        response.request().method() === "POST",
    );
    await status.getByTestId("workflow-sync-now").click();
    expect((await syncResponse).ok()).toBe(true);
    const warning = status.getByTestId("workflow-sync-warnings");
    await expect(warning).toBeVisible();
    await expect(warning).toContainText("This workflow was removed from the sync source.");
    await expect(warning.getByTestId(`workflow-sync-blocker-${oldWorkflow!.id}`)).toBeVisible();
    await expect(warning.getByTestId(`workflow-sync-blocker-task-${first.id}`)).toBeVisible();

    const newWorkflow = await findSyncedWorkflow(apiClient, workspaceId, newSourcePath);
    expect(newWorkflow).toBeDefined();
    expect(newWorkflow!.id).not.toBe(oldWorkflow!.id);
    await expect(warning.getByTestId(`workflow-sync-blocker-${newWorkflow!.id}`)).toHaveCount(0);

    // Reload keeps the warning, identity and live titles.
    await testPage.reload();
    await expect(warning.getByTestId(`workflow-sync-blocker-${oldWorkflow!.id}`)).toBeVisible();

    // Follow a title to its task and come back.
    await warning.getByRole("link", { name: "Review logs" }).click();
    await expect(testPage).toHaveURL(new RegExp(`/t/${first.id}`));
    await testPage.goBack();
    await expect(warning.getByRole("link", { name: "Review logs" })).toBeVisible();

    // Cancel archive first; cancellation leaves the task in place.
    await warning.getByTestId(`workflow-sync-blocker-archive-${first.id}`).click();
    const archiveDialog = testPage.getByRole("alertdialog", { name: "Archive task?" });
    await expect(archiveDialog).toBeVisible();
    await archiveDialog.getByRole("button", { name: "Cancel" }).click();
    await expect(warning.getByTestId(`workflow-sync-blocker-task-${first.id}`)).toBeVisible();

    // Archive one blocker and wait for the row refresh.
    const refreshAfterArchive = testPage.waitForResponse(
      (response) =>
        response.url().includes("/api/v1/workflow-sync/config") &&
        response.request().method() === "GET",
    );
    await warning.getByTestId(`workflow-sync-blocker-archive-${first.id}`).click();
    await testPage.getByTestId(`workflow-sync-blocker-archive-confirm-${first.id}`).click();
    expect((await refreshAfterArchive).ok()).toBe(true);
    await expect(warning.getByTestId(`workflow-sync-blocker-task-${first.id}`)).toHaveCount(0);
    await expect(warning.getByTestId(`workflow-sync-blocker-task-${second.id}`)).toBeVisible();

    const sessionsBefore = await apiClient.listTaskSessions(second.id);
    expect(sessionsBefore.sessions).toHaveLength(0);

    // Move the remaining blocker to the same-name replacement without starting
    // the agent. The destination step auto-starts by default.
    await warning.getByTestId(`workflow-sync-blocker-move-${second.id}`).click();
    const moveDialog = testPage.getByTestId("change-workflow-dialog");
    await expect(moveDialog).toBeVisible();
    await expect(moveDialog).toContainText(oldSourcePath);
    await moveDialog.getByTestId("change-workflow-destination").click();
    await testPage.getByRole("option", { name: "Build" }).click();
    await moveDialog.getByTestId("change-workflow-step").click();
    await testPage.getByRole("option", { name: "Ship" }).click();
    await expect(moveDialog.getByTestId("change-workflow-skip-step-prompt")).toBeChecked();
    const refreshAfterMove = testPage.waitForResponse(
      (response) =>
        response.url().includes("/api/v1/workflow-sync/config") &&
        response.request().method() === "GET",
    );
    await moveDialog.getByTestId("change-workflow-submit").click();
    await expect(moveDialog).not.toBeVisible();
    expect((await refreshAfterMove).ok()).toBe(true);
    await expect(
      warning.getByTestId(`workflow-sync-blocker-resolved-${oldWorkflow!.id}`),
    ).toBeVisible();

    const moved = await apiClient.getTask(second.id);
    expect(moved.workflow_id).toBe(newWorkflow!.id);
    expect(moved.workflow_step_id).toBe(
      (await apiClient.listWorkflowSteps(newWorkflow!.id)).steps.find(
        (step) => step.name === "Ship",
      )?.id,
    );
    expect((await apiClient.listTaskSessions(second.id)).sessions).toHaveLength(0);

    // The next sync removes the now-unblocked old workflow and clears its warning.
    const resync = testPage.waitForResponse(
      (response) =>
        response.url().includes("/api/v1/workflow-sync/sync") &&
        response.request().method() === "POST",
    );
    await status.getByTestId("workflow-sync-now").click();
    expect((await resync).ok()).toBe(true);
    await expect(status.getByTestId("workflow-sync-warnings")).toHaveCount(0);
    const { workflows } = await apiClient.listWorkflows(workspaceId);
    expect(workflows.some((workflow) => workflow.id === oldWorkflow!.id)).toBe(false);
    expect(workflows.some((workflow) => workflow.id === newWorkflow!.id)).toBe(true);
  });
});
