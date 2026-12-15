import { test, expect } from "../../fixtures/test-base";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";
import type { ApiClient } from "../../helpers/api-client";

const GITLAB_PROJECT = "platform/workflow-sync-blockers-mobile";
const SYNC_DIR = ".kandev/workflows";

const OLD_YAML = `version: 1
type: kandev_workflow
workflows:
  - name: Build
    steps:
      - name: Review
        position: 0
        color: bg-blue-500
        is_start_step: true
        allow_manual_move: true`;

const REPLACED_YAML = `version: 1
type: kandev_workflow
workflows:
  - name: Build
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

async function forceSync(apiClient: ApiClient, workspaceId: string) {
  const response = await apiClient.rawRequest(
    "POST",
    `/api/v1/workflow-sync/sync?workspace_id=${encodeURIComponent(workspaceId)}`,
  );
  expect(response.ok).toBe(true);
}

test.describe("workflow sync blockers on mobile", () => {
  test("resolves blockers on phone", async ({ testPage, apiClient, seedData }) => {
    test.setTimeout(120_000);
    const workspaceId = seedData.workspaceId;
    const oldSourcePath = `${SYNC_DIR}/old-build.yml`;
    const newSourcePath = `${SYNC_DIR}/new-build.yml`;
    const longTitle = "Review the production release checklist and every blocker";

    await configureSync(apiClient, workspaceId);
    await apiClient.mockGitLabAddRepoFiles(workspaceId, GITLAB_PROJECT, "main", [
      { path: oldSourcePath, content: OLD_YAML },
      { path: `${SYNC_DIR}/placeholder.yml`, content: PLACEHOLDER_YAML },
      { path: newSourcePath, content: REPLACED_YAML },
    ]);
    await forceSync(apiClient, workspaceId);

    let { workflows } = await apiClient.listWorkflows(workspaceId);
    const oldWorkflow = workflows.find(
      (workflow) => workflow.name === "Build" && workflow.source_path === oldSourcePath,
    );
    expect(oldWorkflow).toBeDefined();
    const review = (await apiClient.listWorkflowSteps(oldWorkflow!.id)).steps.find(
      (step) => step.name === "Review",
    );
    expect(review).toBeDefined();

    const failedArchive = await apiClient.createTask(workspaceId, longTitle, {
      workflow_id: oldWorkflow!.id,
      workflow_step_id: review!.id,
    });
    const moved = await apiClient.createTask(workspaceId, "Move to the replacement", {
      workflow_id: oldWorkflow!.id,
      workflow_step_id: review!.id,
    });
    const remainder = await apiClient.createTask(workspaceId, "Archive the remainder", {
      workflow_id: oldWorkflow!.id,
      workflow_step_id: review!.id,
    });

    await apiClient.mockGitLabAddRepoFiles(workspaceId, GITLAB_PROJECT, "main", [
      {
        path: oldSourcePath,
        content: PLACEHOLDER_YAML.replace("Legacy placeholder", "Moved placeholder"),
      },
      { path: newSourcePath, content: REPLACED_YAML },
    ]);
    // The warning is already persisted by the poll/force sync before the page
    // loads, which is what the settings card must render.
    await forceSync(apiClient, workspaceId);
    ({ workflows } = await apiClient.listWorkflows(workspaceId));
    const newWorkflow = workflows.find(
      (workflow) => workflow.name === "Build" && workflow.source_path === newSourcePath,
    );
    expect(newWorkflow).toBeDefined();

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(workspaceId);
    const status = testPage.getByTestId("workflow-sync-status");
    const warning = status.getByTestId("workflow-sync-warnings");
    await expect(warning).toBeVisible();
    await expect(warning.getByTestId(`workflow-sync-blocker-${oldWorkflow!.id}`)).toBeVisible();
    await expect(warning.getByTestId(`workflow-sync-blocker-${newWorkflow!.id}`)).toHaveCount(0);

    // Long titles wrap inside the phone viewport and keep both actions reachable.
    const longLink = warning.getByRole("link", { name: longTitle });
    await expect(longLink).toBeVisible();
    const viewportWidth = await testPage.evaluate(() => window.innerWidth);
    const linkBox = await longLink.boundingBox();
    expect(linkBox).not.toBeNull();
    expect(linkBox!.x).toBeGreaterThanOrEqual(0);
    expect(linkBox!.x + linkBox!.width).toBeLessThanOrEqual(viewportWidth);
    for (const id of [failedArchive.id, moved.id, remainder.id]) {
      for (const action of ["move", "archive"]) {
        const box = await warning
          .getByTestId(`workflow-sync-blocker-${action}-${id}`)
          .boundingBox();
        expect(box).not.toBeNull();
        expect(box!.height).toBeGreaterThanOrEqual(44);
        expect(box!.x + box!.width).toBeLessThanOrEqual(viewportWidth);
      }
    }
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);

    // A failed archive reports an error and keeps the row so the user can retry.
    await testPage.route(`**/api/v1/tasks/${failedArchive.id}/archive*`, (route) =>
      route.fulfill({
        status: 500,
        contentType: "application/json",
        body: JSON.stringify({ error: "archive failed" }),
      }),
    );
    await warning.getByTestId(`workflow-sync-blocker-archive-${failedArchive.id}`).tap();
    await testPage.getByTestId(`workflow-sync-blocker-archive-confirm-${failedArchive.id}`).tap();
    await expect(
      warning.getByTestId(`workflow-sync-blocker-error-${failedArchive.id}`),
    ).toBeVisible();
    await testPage.unroute(`**/api/v1/tasks/${failedArchive.id}/archive*`);

    await warning.getByTestId(`workflow-sync-blocker-archive-${failedArchive.id}`).tap();
    await testPage.getByTestId(`workflow-sync-blocker-archive-confirm-${failedArchive.id}`).tap();
    await expect(warning.getByTestId(`workflow-sync-blocker-task-${failedArchive.id}`)).toHaveCount(
      0,
    );

    // Move another blocker to the same-name replacement with the idle option.
    await warning.getByTestId(`workflow-sync-blocker-move-${moved.id}`).tap();
    const moveDrawer = testPage.getByTestId("change-workflow-drawer");
    await expect(moveDrawer).toBeVisible();
    await moveDrawer.getByTestId("change-workflow-destination").tap();
    await testPage.getByRole("option", { name: "Build" }).tap();
    await moveDrawer.getByTestId("change-workflow-step").tap();
    await testPage.getByRole("option", { name: "Ship" }).tap();
    await expect(moveDrawer.getByTestId("change-workflow-skip-step-prompt")).toBeChecked();
    const idleRow = moveDrawer.getByTestId("change-workflow-skip-step-prompt-row");
    await expect(idleRow).toBeInViewport({ ratio: 1 });
    const idleBox = await idleRow.boundingBox();
    expect(idleBox).not.toBeNull();
    expect(idleBox!.height).toBeGreaterThanOrEqual(44);
    const refreshAfterMove = testPage.waitForResponse(
      (response) =>
        response.url().includes("/api/v1/workflow-sync/config") &&
        response.request().method() === "GET",
    );
    await moveDrawer.getByTestId("change-workflow-submit").tap();
    await expect(moveDrawer).not.toBeVisible();
    expect((await refreshAfterMove).ok()).toBe(true);
    await expect(warning.getByTestId(`workflow-sync-blocker-task-${moved.id}`)).toHaveCount(0);

    const movedTask = await apiClient.getTask(moved.id);
    expect(movedTask.workflow_id).toBe(newWorkflow!.id);
    expect((await apiClient.listTaskSessions(moved.id)).sessions).toHaveLength(0);

    // Archive the remainder, then resync to remove the old workflow.
    await warning.getByTestId(`workflow-sync-blocker-archive-${remainder.id}`).tap();
    await testPage.getByTestId(`workflow-sync-blocker-archive-confirm-${remainder.id}`).tap();
    await expect(
      warning.getByTestId(`workflow-sync-blocker-resolved-${oldWorkflow!.id}`),
    ).toBeVisible();

    const resync = testPage.waitForResponse(
      (response) =>
        response.url().includes("/api/v1/workflow-sync/sync") &&
        response.request().method() === "POST",
    );
    await status.getByTestId("workflow-sync-now").tap();
    expect((await resync).ok()).toBe(true);
    await expect(status.getByTestId("workflow-sync-warnings")).toHaveCount(0);
    const remaining = await apiClient.listWorkflows(workspaceId);
    expect(remaining.workflows.some((workflow) => workflow.id === oldWorkflow!.id)).toBe(false);
  });
});
