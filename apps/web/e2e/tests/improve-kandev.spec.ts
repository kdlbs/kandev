import type { Page } from "@playwright/test";
import { test, expect } from "../fixtures/test-base";
import { waitForHttp } from "../helpers/causal-waits";

/**
 * E2E tests for the Improve Kandev dialog. The bootstrap endpoint is mocked
 * because it would otherwise clone https://github.com/kdlbs/kandev and shell
 * out to the gh CLI. The system/health endpoint is mocked to keep the intro
 * screen out of the GhAuthMissing branch regardless of backend state.
 */

const BOOTSTRAP_URL = "**/api/v1/system/improve-kandev/bootstrap";
const BOOTSTRAP_STATUS_URL = "**/api/v1/system/improve-kandev/bootstrap/*";
const HEALTH_URL = "**/api/v1/system/health";
const BOOTSTRAP_PATH = /^\/api\/v1\/system\/improve-kandev\/bootstrap$/;
const BOOTSTRAP_STATUS_PATH = /^\/api\/v1\/system\/improve-kandev\/bootstrap\/[^/]+$/;

type ForkStatus =
  | "writable"
  | "ready"
  | "creatable"
  | "blocked_emu"
  | "blocked_managed"
  | "unknown";

type BootstrapOverrides = {
  /** Override the dedicated workspace the response points at. */
  workspaceId?: string;
  /** Override the repository id (must exist in the workspace's repo list). */
  repositoryId?: string;
  /** Override the workflow id (must belong to the workspace). */
  workflowId?: string;
  github_login?: string;
  has_write_access?: boolean;
  fork_status?: ForkStatus;
  fork_reason_code?:
    | "account_cannot_fork"
    | "app_unsupported"
    | "fork_conflict"
    | "fork_not_writable"
    | "fork_not_ready"
    | "managed_unavailable";
  issueWorkflowId?: string;
  /**
   * Fail this many status reads before returning the ready payload.
   */
  bootstrapFailures?: number;
  /**
   * When provided, the status route awaits this promise before returning the
   * ready payload. Tests use it to keep the dialog in its loading state.
   */
  bootstrapHold?: Promise<void>;
  /**
   * Issues returned by the mocked system/health endpoint. Defaults to none.
   * The dialog must only gate on issues meaning "no GitHub credential exists
   * anywhere"; anything else is scoped to something this flow never uses.
   */
  healthIssues?: Array<Record<string, string>>;
  healthAuthentication?: "available" | "not_configured" | "unusable" | "unknown";
};

function githubHealthIssue(id: string, message: string): Record<string, string> {
  return {
    id,
    category: "github",
    title: "GitHub",
    message,
    severity: "warning",
    fix_url: "/settings/integrations/github",
    fix_label: "Configure GitHub",
  };
}

async function mockImproveKandevApis(
  page: Page,
  seed: { workspaceId: string; repositoryId: string; workflowId: string },
  overrides: BootstrapOverrides = {},
): Promise<void> {
  const bundleDir = "/tmp/kandev-improve-e2e";
  const hasWrite = overrides.has_write_access ?? false;
  // Default fork_status mirrors how the backend would respond for the given
  // write-access value: writable when the user has push access, otherwise
  // unknown (the safe fall-through that lets the dialog proceed normally).
  const forkStatus: ForkStatus = overrides.fork_status ?? (hasWrite ? "writable" : "unknown");
  let nextJobID = 0;
  let failuresRemaining = overrides.bootstrapFailures ?? 0;

  await page.route(HEALTH_URL, (route) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        healthy: (overrides.healthIssues ?? []).length === 0,
        issues: overrides.healthIssues ?? [],
        ...(overrides.healthAuthentication
          ? { github_authentication: overrides.healthAuthentication }
          : {}),
      }),
    }),
  );

  await page.route(BOOTSTRAP_URL, async (route) => {
    nextJobID += 1;
    await route.fulfill({
      status: 202,
      contentType: "application/json",
      body: JSON.stringify({ job_id: `job-${nextJobID}` }),
    });
  });

  await page.route(BOOTSTRAP_STATUS_URL, async (route) => {
    if (failuresRemaining > 0) {
      failuresRemaining -= 1;
      await route.fulfill({
        status: 500,
        contentType: "application/json",
        body: JSON.stringify({ error: "Temporary bootstrap failure" }),
      });
      return;
    }
    if (overrides.bootstrapHold) {
      await overrides.bootstrapHold;
    }
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      headers: { "Cache-Control": "no-store" },
      body: JSON.stringify({
        workspace_id: overrides.workspaceId ?? seed.workspaceId,
        repository_id: overrides.repositoryId ?? seed.repositoryId,
        workflow_id: overrides.workflowId ?? seed.workflowId,
        issue_workflow_id: overrides.issueWorkflowId ?? seed.workflowId,
        branch: "main",
        bundle_dir: bundleDir,
        bundle_file: `${bundleDir}/diagnostic-bundle.zip`,
        github_login: overrides.github_login ?? "octocat",
        has_write_access: hasWrite,
        fork_status: forkStatus,
        ...(overrides.fork_reason_code ? { fork_reason_code: overrides.fork_reason_code } : {}),
      }),
    });
  });
}

test.describe("Improve Kandev dialog", () => {
  test("retries a failed bootstrap and keeps the contribution draft", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await apiClient.createWorkspace("Improve Kandev");
    await apiClient.saveUserSettings({ agent_generated_task_titles: false });
    await mockImproveKandevApis(testPage, seedData, { bootstrapFailures: 1 });
    await testPage.goto("/");
    await testPage.getByTestId("sidebar-footer-more-button").click();
    await testPage.getByTestId("sidebar-improve-kandev-button").click();
    const failedStatusRead = waitForHttp(testPage, "GET", BOOTSTRAP_STATUS_PATH, {
      predicate: (response) => response.status() === 500,
    });
    await testPage.getByTestId("improve-kandev-proceed").click();

    const createDialog = testPage.getByTestId("create-task-dialog");
    const title = "Retry the Improve Kandev setup";
    const description = "Keep my draft while repository setup is retried.";
    const titleInput = createDialog.getByTestId("task-title-input");
    const descriptionInput = createDialog.getByTestId("task-description-input");
    await titleInput.fill(title);
    await descriptionInput.fill(description);
    await failedStatusRead;
    await expect(
      createDialog.getByTestId("task-create-form-body").getByText("Temporary bootstrap failure"),
    ).toBeVisible();
    await expect(
      testPage.getByTestId("toast-message").filter({ hasText: "Could not prepare Improve Kandev" }),
    ).toBeVisible();
    await expect(createDialog.getByTestId("submit-start-agent")).toHaveAccessibleDescription(
      "Could not prepare Improve Kandev",
    );
    await prCapture.screenshot("desktop-bootstrap-retry", {
      caption: "Desktop Improve Kandev form with its draft preserved and inline Retry",
    });
    const retriedBootstrap = waitForHttp(testPage, "POST", BOOTSTRAP_PATH, {
      predicate: (response) => response.status() === 202,
    });
    const readyStatusRead = waitForHttp(testPage, "GET", BOOTSTRAP_STATUS_PATH, {
      predicate: (response) => response.status() === 200,
    });
    await createDialog.getByTestId("improve-kandev-retry").click();
    await Promise.all([retriedBootstrap, readyStatusRead]);

    await expect(createDialog.getByText("@octocat")).toBeVisible({ timeout: 10_000 });
    await expect(titleInput).toHaveValue(title);
    await expect(descriptionInput).toContainText(description);
    const submit = createDialog.getByTestId("submit-start-agent");
    await expect(submit).toBeEnabled({ timeout: 10_000 });
    await expect(submit).toHaveAccessibleDescription("");
    await prCapture.screenshot("recovered");
    await submit.click();
    await expect(createDialog).toBeHidden({ timeout: 10_000 });
    await expect
      .poll(async () => (await apiClient.listTasks(seedData.workspaceId)).tasks)
      .toContainEqual(expect.objectContaining({ title }));

    await testPage.reload();
    await expect(testPage.getByTestId("task-topbar-title")).toHaveText(title);
  });

  test("dismissed intro is persisted and later opens the create dialog directly", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await apiClient.createWorkspace("Improve Kandev");
    await mockImproveKandevApis(testPage, seedData);
    await testPage.goto("/");

    await testPage.getByTestId("sidebar-footer-more-button").click();
    await testPage.getByTestId("sidebar-improve-kandev-button").click();
    const introDialog = testPage.getByRole("dialog", { name: "Improve Kandev" });
    const dismissPreference = introDialog.getByTestId("improve-kandev-skip-intro");
    await expect(dismissPreference).toBeVisible();
    await dismissPreference.click();
    await expect
      .poll(() =>
        testPage.evaluate(() => window.localStorage.getItem("kandev.improveKandev.skipIntro")),
      )
      .toBe("true");

    const contribute = testPage.getByTestId("improve-kandev-proceed");
    await expect(contribute).toBeEnabled({ timeout: 10_000 });
    await contribute.click();
    await expect(testPage.getByTestId("create-task-dialog")).toBeVisible({ timeout: 10_000 });

    await testPage
      .getByTestId("create-task-dialog")
      .getByRole("button", { name: "Cancel", exact: true })
      .click();
    await expect(testPage.getByTestId("create-task-dialog")).toBeHidden();
    await testPage.getByTestId("sidebar-footer-more-button").click();
    await testPage.getByTestId("sidebar-improve-kandev-button").click();

    await expect(testPage.getByTestId("create-task-dialog")).toBeVisible({ timeout: 10_000 });
    await expect(testPage.getByText("Preparing kandev repository…")).toHaveCount(0);
    await expect(testPage.getByText(/Kandev is open source/)).toHaveCount(0);
  });

  test("Open issue creates a task in the report-only workflow", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const issueWorkflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      "Report Kandev issue",
      "simple",
    );
    const issueSteps = await apiClient.listWorkflowSteps(issueWorkflow.id);
    const issueStartStep =
      issueSteps.steps.find((step) => step.is_start_step) ?? issueSteps.steps[0];
    await apiClient.createWorkspace("Improve Kandev");
    // The upstream create dialog hides the title field when auto-generated
    // task titles are enabled; disable them so the tests can type titles.
    await apiClient.saveUserSettings({ agent_generated_task_titles: false });
    await mockImproveKandevApis(testPage, seedData, { issueWorkflowId: issueWorkflow.id });
    await testPage.goto("/");
    await testPage.getByTestId("sidebar-footer-more-button").click();
    await testPage.getByTestId("sidebar-improve-kandev-button").click();
    const contribute = testPage.getByTestId("improve-kandev-proceed");
    await expect(contribute).toBeEnabled({ timeout: 10_000 });
    await contribute.click();

    const createDialog = testPage.getByTestId("create-task-dialog");
    await expect(createDialog).toBeVisible({ timeout: 10_000 });
    const issueTab = createDialog.getByRole("tab", { name: "Open issue" });
    await expect(issueTab).toBeVisible();
    await issueTab.click();
    await expect(
      createDialog.getByText(/only create a GitHub issue.*will not implement/i),
    ).toBeVisible();

    const title = "Document task ownership in parallel sessions";
    await createDialog.getByTestId("task-title-input").fill(title);
    await createDialog
      .getByTestId("task-description-input")
      .fill("Users cannot tell which task owns a worktree when several agents run.");
    const submit = createDialog.getByTestId("submit-start-agent");
    await expect(submit).toBeEnabled({ timeout: 10_000 });
    await submit.click();
    await expect(createDialog).toBeHidden({ timeout: 10_000 });

    await expect
      .poll(async () => (await apiClient.listTasks(seedData.workspaceId)).tasks)
      .toContainEqual(
        expect.objectContaining({
          title,
          workflow_step_id: issueStartStep.id,
        }),
      );
  });

  test("improve task lands in the dedicated Improve Kandev workspace", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    // The dedicated workspace is configuration-immutable: workflows and
    // repositories cannot be created in it via the API. Seed them under a
    // temporary name, then rename the workspace to "Improve Kandev" so the
    // mocked bootstrap's workspace_id exists in the backend and the dialog
    // lists its repositories and creates the task there.
    const staging = await apiClient.createWorkspace("Improve Kandev Setup");
    const dedicatedWorkflow = await apiClient.createWorkflow(
      staging.id,
      "Improve Kandev",
      "simple",
    );
    const dedicatedRepo = await apiClient.createRepository(
      staging.id,
      seedData.repositoryPath,
      "main",
    );
    await apiClient.updateWorkspace(staging.id, { name: "Improve Kandev" });
    await apiClient.saveUserSettings({ agent_generated_task_titles: false });
    const dedicated = staging;
    let releaseBootstrap: () => void = () => {};
    const bootstrapHold = new Promise<void>((resolve) => {
      releaseBootstrap = resolve;
    });
    await mockImproveKandevApis(testPage, seedData, {
      workspaceId: dedicated.id,
      workflowId: dedicatedWorkflow.id,
      issueWorkflowId: dedicatedWorkflow.id,
      repositoryId: dedicatedRepo.id,
      bootstrapHold,
    });

    await testPage.goto("/");
    await testPage.getByTestId("sidebar-footer-more-button").click();
    await testPage.getByTestId("sidebar-improve-kandev-button").click();
    const contribute = testPage.getByTestId("improve-kandev-proceed");
    await expect(contribute).toBeEnabled({ timeout: 10_000 });
    await contribute.click();

    const createDialog = testPage.getByTestId("create-task-dialog");
    await expect(createDialog).toBeVisible({ timeout: 10_000 });
    await expect(
      createDialog.getByText(/Preparing kandev repository in background/i),
    ).toBeVisible();

    const title = "Isolate improve tasks in their own workspace";
    const titleInput = createDialog.getByTestId("task-title-input");
    const descriptionInput = createDialog.getByTestId("task-description-input");
    await titleInput.fill(title);
    await descriptionInput.fill("Improve Kandev tasks must not mix with regular work.");
    releaseBootstrap();
    const submit = createDialog.getByTestId("submit-start-agent");
    await expect(submit).toBeEnabled({ timeout: 10_000 });
    await expect(titleInput).toHaveValue(title);
    await expect(descriptionInput).toContainText(
      "Improve Kandev tasks must not mix with regular work.",
    );
    await submit.click();
    await expect(createDialog).toBeHidden({ timeout: 10_000 });

    // The task lands in the dedicated workspace…
    await expect
      .poll(async () => (await apiClient.listTasks(dedicated.id)).tasks)
      .toContainEqual(expect.objectContaining({ title }));
    // …and never in the user's active workspace.
    await expect
      .poll(async () => (await apiClient.listTasks(seedData.workspaceId)).tasks)
      .not.toContainEqual(expect.objectContaining({ title }));
  });

  test("a second bug can be filed after reopening the dialog in the dedicated workspace", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    // Seed the dedicated workspace under a temporary name (repositories and
    // workflows cannot be created in the immutable workspace via the API),
    // then rename it — same approach as the isolation test above.
    const staging = await apiClient.createWorkspace("Improve Kandev Setup");
    const dedicatedWorkflow = await apiClient.createWorkflow(
      staging.id,
      "Improve Kandev",
      "simple",
    );
    const dedicatedRepo = await apiClient.createRepository(
      staging.id,
      seedData.repositoryPath,
      "main",
    );
    await apiClient.updateWorkspace(staging.id, { name: "Improve Kandev" });
    await apiClient.saveUserSettings({ agent_generated_task_titles: false });
    const dedicated = staging;
    await mockImproveKandevApis(testPage, seedData, {
      workspaceId: dedicated.id,
      workflowId: dedicatedWorkflow.id,
      issueWorkflowId: dedicatedWorkflow.id,
      repositoryId: dedicatedRepo.id,
    });

    await testPage.goto("/");
    // Activate the dedicated workspace — the state a user is in after their
    // first contribution navigates them there.
    await testPage.getByTestId("sidebar-workspace-trigger").click();
    await testPage.getByTestId(`sidebar-workspace-item-${dedicated.id}`).click();
    await expect(testPage.getByTestId("sidebar-workspace-trigger")).toHaveText(/Improve Kandev/);

    // First bug: New Task opens the Improve dialog, dismiss the intro, submit.
    await testPage.getByTestId("create-task-button").click();
    const introDialog = testPage.getByRole("dialog", { name: "Improve Kandev" });
    await introDialog.getByTestId("improve-kandev-skip-intro").click();
    await testPage.getByTestId("improve-kandev-proceed").click();

    const createDialog = testPage.getByTestId("create-task-dialog");
    await expect(createDialog).toBeVisible({ timeout: 10_000 });
    await createDialog.getByTestId("task-title-input").fill("First contribution");
    await createDialog
      .getByTestId("task-description-input")
      .fill("First bug: column header overlap on narrow viewports.");
    const submit = createDialog.getByTestId("submit-start-agent");
    await expect(submit).toBeEnabled({ timeout: 10_000 });
    await submit.click();
    await expect(createDialog).toBeHidden({ timeout: 10_000 });
    await expect
      .poll(async () => (await apiClient.listTasks(dedicated.id)).tasks)
      .toContainEqual(expect.objectContaining({ title: "First contribution" }));

    // Second bug: reopen the dialog in the same workspace. The bootstrap probe
    // must re-run and unblock submit — regression: it stayed at the idle
    // "Preparing kandev repository in background" banner with submit disabled
    // forever because the workspace-choice gate was never re-asserted.
    await testPage.getByTestId("create-task-button").click();
    await expect(createDialog).toBeVisible({ timeout: 10_000 });
    // Contributor banner proves this is the Improve dialog with bootstrap
    // ready (the generic create dialog never renders it).
    await expect(createDialog.getByText("@octocat")).toBeVisible({ timeout: 10_000 });
    await createDialog.getByTestId("task-title-input").fill("Second contribution");
    await createDialog
      .getByTestId("task-description-input")
      .fill("Second bug: missing keyboard shortcut for marking a task Done.");
    await expect(submit).toBeEnabled({ timeout: 10_000 });
    await submit.click();
    await expect(createDialog).toBeHidden({ timeout: 10_000 });
    await expect
      .poll(async () => (await apiClient.listTasks(dedicated.id)).tasks)
      .toContainEqual(expect.objectContaining({ title: "Second contribution" }));
  });

  test("New task button opens the Improve Kandev dialog in the dedicated workspace", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const dedicated = await apiClient.createWorkspace("Improve Kandev");
    // Mock the health/bootstrap APIs so the dialog intro is reachable without
    // a real GitHub connection (same as the other tests in this file).
    await mockImproveKandevApis(testPage, seedData, {
      workspaceId: dedicated.id,
    });

    await testPage.goto("/");
    await testPage.getByTestId("sidebar-workspace-trigger").click();
    await testPage.getByTestId(`sidebar-workspace-item-${dedicated.id}`).click();
    await expect(testPage.getByTestId("kanban-board")).toBeVisible();
    await expect(testPage.getByTestId("sidebar-workspace-trigger")).toHaveText(/Improve Kandev/);

    await testPage.getByTestId("create-task-button").click();

    // Inside the dedicated workspace the New Task entry opens the Improve
    // Kandev dialog — never the generic create-task dialog.
    await expect(testPage.getByRole("dialog", { name: "Improve Kandev" })).toBeVisible();
    await expect(testPage.getByTestId("improve-kandev-proceed")).toBeEnabled();
    await expect(testPage.getByTestId("create-task-dialog")).toHaveCount(0);
  });

  test("intro → create flow shows workflow preview, useful info, and fork banner", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await apiClient.createWorkspace("Improve Kandev");
    await mockImproveKandevApis(testPage, seedData, {
      github_login: "octocat",
      has_write_access: false,
      fork_status: "creatable",
    });

    await testPage.goto("/");

    // Post-overhaul: the Improve Kandev opener moved to the AppSidebar footer.
    await testPage.getByTestId("sidebar-footer-more-button").click();
    await testPage.getByTestId("sidebar-improve-kandev-button").click();

    // Intro screen
    const introDialog = testPage.getByRole("dialog", { name: "Improve Kandev" });
    await expect(introDialog).toBeVisible();
    await expect(introDialog.getByText(/Kandev is open source/)).toBeVisible();
    await expect(introDialog.getByText(/forks .* to your GitHub account/)).toBeVisible();

    const contribute = testPage.getByTestId("improve-kandev-proceed");
    await expect(contribute).toBeEnabled({ timeout: 10_000 });
    await contribute.click();

    // Create dialog mounts after Contribute is clicked
    const createDialog = testPage.getByTestId("create-task-dialog");
    await expect(createDialog).toBeVisible({ timeout: 10_000 });

    // Bug fix / Feature request kind tabs
    await expect(createDialog.getByRole("tab", { name: "Bug fix" })).toBeVisible();
    await expect(createDialog.getByRole("tab", { name: "Feature request" })).toBeVisible();

    // Contributor banner (fork mode)
    await expect(createDialog.getByText("@octocat")).toBeVisible();
    await expect(
      createDialog.getByText(/will prepare a writable fork for this task/i),
    ).toBeVisible();

    // Workflow preview header
    await expect(createDialog.getByText("Workflow", { exact: true })).toBeVisible();

    // Useful info collapsible expands and lists shell + skill commands
    const usefulInfoTrigger = createDialog.getByRole("button", { name: /useful commands/i });
    await expect(usefulInfoTrigger).toBeVisible();
    await usefulInfoTrigger.click();
    await expect(createDialog.getByText("make install && make dev")).toBeVisible();
    await expect(createDialog.getByText("/commit", { exact: true })).toBeVisible();
    await expect(createDialog.getByText("/pr-fixup", { exact: true })).toBeVisible();

    // The shared repository picker is hidden because the repository is locked to kandev.
    await expect(createDialog.getByTestId("add-repository")).toHaveCount(0);
  });

  test("contributor banner shows direct-push copy when user has write access", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await apiClient.createWorkspace("Improve Kandev");
    await mockImproveKandevApis(testPage, seedData, {
      github_login: "kandev-maint",
      has_write_access: true,
    });

    await testPage.goto("/");
    // Post-overhaul: the Improve Kandev opener moved to the AppSidebar footer.
    await testPage.getByTestId("sidebar-footer-more-button").click();
    await testPage.getByTestId("sidebar-improve-kandev-button").click();

    const contribute = testPage.getByTestId("improve-kandev-proceed");
    await expect(contribute).toBeEnabled({ timeout: 10_000 });
    await contribute.click();

    const createDialog = testPage.getByTestId("create-task-dialog");
    await expect(createDialog).toBeVisible({ timeout: 10_000 });
    await expect(createDialog.getByText("@kandev-maint")).toBeVisible();
    await expect(
      createDialog.getByText(/push directly to a branch on the upstream repo/i),
    ).toBeVisible();
  });

  test("blocks implementation but allows issue reporting for an Enterprise Managed User", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await apiClient.createWorkspace("Improve Kandev");
    await apiClient.saveUserSettings({ agent_generated_task_titles: false });
    await mockImproveKandevApis(testPage, seedData, {
      github_login: "alice_corp",
      has_write_access: false,
      fork_status: "blocked_emu",
      fork_reason_code: "account_cannot_fork",
    });

    await testPage.goto("/");
    // Post-overhaul: the Improve Kandev opener moved to the AppSidebar footer.
    await testPage.getByTestId("sidebar-footer-more-button").click();
    await testPage.getByTestId("sidebar-improve-kandev-button").click();

    const contribute = testPage.getByTestId("improve-kandev-proceed");
    await expect(contribute).toBeEnabled({ timeout: 10_000 });
    await contribute.click();

    const createDialog = testPage.getByTestId("create-task-dialog");
    await expect(createDialog).toBeVisible({ timeout: 10_000 });
    const reason = "This GitHub account cannot fork kdlbs/kandev.";
    await expect(createDialog.getByTestId("task-create-form-body").getByText(reason)).toBeVisible();
    await expect(
      createDialog.getByTestId("task-create-dialog-footer").getByRole("status"),
    ).toHaveText(reason);
    await createDialog.getByTestId("task-title-input").fill("EMU contribution");
    await createDialog.getByTestId("task-description-input").fill("Describe the problem");
    await expect(createDialog.getByTestId("submit-start-agent")).toBeDisabled();

    await createDialog.getByRole("tab", { name: "Open issue" }).click();
    await expect(createDialog.getByTestId("submit-start-agent")).toBeEnabled({ timeout: 10_000 });
  });

  test("blocks implementation but keeps issue reporting available when managed fork setup is blocked", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await apiClient.createWorkspace("Improve Kandev");
    await apiClient.saveUserSettings({ agent_generated_task_titles: false });
    await mockImproveKandevApis(testPage, seedData, {
      github_login: "automation",
      has_write_access: false,
      fork_status: "blocked_managed",
      fork_reason_code: "managed_unavailable",
    });

    await testPage.goto("/");
    await testPage.getByTestId("sidebar-footer-more-button").click();
    await testPage.getByTestId("sidebar-improve-kandev-button").click();
    await testPage.getByTestId("improve-kandev-proceed").click();

    const createDialog = testPage.getByTestId("create-task-dialog");
    await expect(createDialog).toBeVisible({ timeout: 10_000 });
    const reason =
      "Managed GitHub access could not prepare a verified fork for this task. Check the workspace GitHub connection or open an issue instead.";
    await expect(createDialog.getByTestId("task-create-form-body").getByText(reason)).toBeVisible();
    await expect(
      createDialog.getByTestId("task-create-dialog-footer").getByRole("status"),
    ).toHaveText(reason);
    await createDialog.getByTestId("task-title-input").fill("Managed fork recovery");
    await createDialog.getByTestId("task-description-input").fill("Describe the problem");
    await expect(createDialog.getByTestId("submit-start-agent")).toBeDisabled();

    await createDialog.getByRole("tab", { name: "Open issue" }).click();
    await expect(createDialog.getByTestId("submit-start-agent")).toBeEnabled({ timeout: 10_000 });
  });

  test("locked mode hides workflow picker and source-mode switch (URL / None)", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await apiClient.createWorkspace("Improve Kandev");
    // Add a second workflow to the seeded workspace so the create dialog
    // would normally render the workflow selector (workflows.length > 1).
    // The locked-fields path in WorkflowSection must still suppress it.
    await apiClient.createWorkflow(seedData.workspaceId, "Extra Workflow", "simple");

    await mockImproveKandevApis(testPage, seedData);

    await testPage.goto("/");
    // Post-overhaul: the Improve Kandev opener moved to the AppSidebar footer.
    await testPage.getByTestId("sidebar-footer-more-button").click();
    await testPage.getByTestId("sidebar-improve-kandev-button").click();

    const contribute = testPage.getByTestId("improve-kandev-proceed");
    await expect(contribute).toBeEnabled({ timeout: 10_000 });
    await contribute.click();

    const createDialog = testPage.getByTestId("create-task-dialog");
    await expect(createDialog).toBeVisible({ timeout: 10_000 });

    // The workflow selector trigger must not render — it would let the user
    // switch away from the kandev contribution workflow that the bootstrap
    // probe already locked in.
    await expect(createDialog.getByTestId("workflow-selector-trigger")).toHaveCount(0);

    // The repository picker and row-management controls stay hidden when the
    // repository is locked, so the dialog can only submit against the
    // bootstrapped kandev repo.
    await expect(createDialog.getByTestId("add-repository")).toHaveCount(0);
    await expect(createDialog.getByTestId("remove-repo-chip")).toHaveCount(0);
  });

  test("submit button stays disabled with bootstrap reason while bootstrap is in flight", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await apiClient.createWorkspace("Improve Kandev");
    await apiClient.saveUserSettings({ agent_generated_task_titles: false });
    let releaseBootstrap: () => void = () => {};
    const bootstrapHold = new Promise<void>((resolve) => {
      releaseBootstrap = resolve;
    });

    await mockImproveKandevApis(testPage, seedData, { bootstrapHold });

    await testPage.goto("/");
    // Post-overhaul: the Improve Kandev opener moved to the AppSidebar footer.
    await testPage.getByTestId("sidebar-footer-more-button").click();
    await testPage.getByTestId("sidebar-improve-kandev-button").click();

    const contribute = testPage.getByTestId("improve-kandev-proceed");
    await expect(contribute).toBeEnabled({ timeout: 10_000 });
    await contribute.click();

    const createDialog = testPage.getByTestId("create-task-dialog");
    await expect(createDialog).toBeVisible({ timeout: 10_000 });

    // Banner that explains why the form is partially blocked.
    await expect(
      createDialog.getByText(/Preparing kandev repository in background/i),
    ).toBeVisible();

    // Fill in title and description so every other submit-blocking reason is
    // satisfied — the only remaining blocker should be the pending bootstrap.
    await createDialog.getByTestId("task-title-input").fill("Fix overlapping header");
    await createDialog
      .getByTestId("task-description-input")
      .fill("Steps to reproduce: open kanban on a narrow viewport.");

    const submit = createDialog.getByTestId("submit-start-agent");
    await expect(submit).toBeDisabled();

    await expect(submit).toHaveAccessibleDescription(/Preparing kandev repository/i);
    await expect(
      createDialog.getByTestId("task-create-dialog-footer").getByRole("status"),
    ).toContainText(/Preparing kandev repository/i);
    await prCapture.screenshot("preparing");

    // Pressing the Cmd/Ctrl+Enter shortcut must also be gated by the bootstrap
    // guard — if it bypassed guardedHandleSubmit, the dialog would close and
    // a task would be created with an empty repositoryId.
    await createDialog.getByTestId("task-description-input").focus();
    await testPage.keyboard.press("ControlOrMeta+Enter");
    await expect(createDialog).toBeVisible();
    await expect(
      createDialog.getByText(/Preparing kandev repository in background/i),
    ).toBeVisible();

    // Releasing the bootstrap response transitions the dialog to "ready" and
    // the submit button must become actionable.
    releaseBootstrap();
    await expect(submit).toBeEnabled({ timeout: 10_000 });
  });

  test("offers creating the dedicated workspace when it does not exist", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    // Deterministic precondition: the dedicated workspace must not exist.
    const existing = (await apiClient.listWorkspaces()).workspaces.filter(
      (w) => w.name === "Improve Kandev",
    );
    for (const workspace of existing) {
      await apiClient.deleteWorkspace(workspace.id, "Improve Kandev");
    }
    await mockImproveKandevApis(testPage, seedData);
    await testPage.goto("/");

    await testPage.getByTestId("sidebar-footer-more-button").click();
    await testPage.getByTestId("sidebar-improve-kandev-button").click();
    const introDialog = testPage.getByRole("dialog", { name: "Improve Kandev" });
    const choice = introDialog.getByTestId("improve-kandev-create-workspace");
    await expect(choice).toBeVisible({ timeout: 10_000 });
    await expect(choice.getByRole("checkbox")).toBeChecked();

    await testPage.getByTestId("improve-kandev-proceed").click();
    await expect(testPage.getByTestId("create-task-dialog")).toBeVisible({ timeout: 10_000 });
  });

  test("skip-intro users confirm workspace creation before the create form", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const existing = (await apiClient.listWorkspaces()).workspaces.filter(
      (w) => w.name === "Improve Kandev",
    );
    for (const workspace of existing) {
      await apiClient.deleteWorkspace(workspace.id, "Improve Kandev");
    }
    await mockImproveKandevApis(testPage, seedData);
    // The preference must exist before the dialog component mounts (the
    // footer mounts it on page load), so seed it via an init script.
    await testPage.addInitScript(() =>
      window.localStorage.setItem("kandev.improveKandev.skipIntro", "true"),
    );
    await testPage.goto("/");

    await testPage.getByTestId("sidebar-footer-more-button").click();
    await testPage.getByTestId("sidebar-improve-kandev-button").click();

    // The dedicated workspace does not exist: the choice panel gates the
    // create form even for users who dismissed the intro.
    const choicePanel = testPage.getByTestId("improve-kandev-create-workspace-confirm");
    await expect(choicePanel).toBeVisible();
    await expect(testPage.getByTestId("create-task-dialog")).toHaveCount(0);

    await choicePanel.click();
    await expect(testPage.getByTestId("create-task-dialog")).toBeVisible({ timeout: 10_000 });
  });

  test("workflows settings are read-only in the dedicated workspace", async ({
    testPage,
    apiClient,
  }) => {
    const dedicated = await apiClient.createWorkspace("Improve Kandev");

    await testPage.goto(`/settings/workspaces/${dedicated.id}/workflows`);

    await expect(testPage.getByText(/cannot be changed/i)).toBeVisible({ timeout: 15_000 });
    await expect(testPage.getByTestId("add-workflow-button")).toHaveCount(0);
  });

  test("repositories settings are read-only in the dedicated workspace", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    // Repositories cannot be created in the immutable workspace, so seed under
    // a temporary name and rename (the rename itself is not guarded).
    const staging = await apiClient.createWorkspace("Improve Kandev Setup");
    await apiClient.createRepository(staging.id, seedData.repositoryPath, "main");
    await apiClient.updateWorkspace(staging.id, { name: "Improve Kandev" });
    await apiClient.saveUserSettings({ agent_generated_task_titles: false });
    const dedicated = staging;

    await testPage.goto(`/settings/workspaces/${dedicated.id}/repositories`);

    await expect(testPage.getByText(/cannot be changed/i)).toBeVisible({ timeout: 15_000 });
    await expect(testPage.getByRole("button", { name: /Add repository/i })).toHaveCount(0);
  });

  // The gate must ask "is there any GitHub credential at all", not "is every
  // workspace's connection healthy". A user on GitHub in one workspace and a
  // different code host in others carries the unhealthy issue permanently, and
  // it used to lock this dialog behind a warning about workspaces the flow
  // never touches.
  test("an unhealthy connection in another workspace does not block the intro", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await apiClient.createWorkspace("Improve Kandev");
    await mockImproveKandevApis(testPage, seedData, {
      healthIssues: [
        githubHealthIssue(
          "github_workspace_connections_unhealthy",
          "1 of 2 configured GitHub workspace connections need attention " +
            "(1 invalid, 0 suspended, 0 revoked).",
        ),
      ],
    });

    await testPage.goto("/");
    await testPage.getByTestId("sidebar-footer-more-button").click();
    await testPage.getByTestId("sidebar-improve-kandev-button").click();

    await expect(testPage.getByRole("dialog", { name: "Improve Kandev" })).toBeVisible();
    await expect(testPage.getByText(/Kandev is open source/)).toBeVisible();
    await expect(testPage.getByTestId("improve-kandev-proceed")).toBeEnabled();
    await expect(testPage.getByText(/needs the/)).toHaveCount(0);

    await prCapture.screenshot("intro-reachable-with-unrelated-connection-issue", {
      caption: "Intro is reachable when an unrelated workspace's connection is unhealthy",
    });
  });

  // The catalog string interpolates the CLI name inside its <code> element, so
  // a values object missing `binary` renders the literal placeholder to users.
  test("the gh-auth notice renders the CLI name, not a raw placeholder", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await apiClient.createWorkspace("Improve Kandev");
    await mockImproveKandevApis(testPage, seedData, {
      healthIssues: [
        githubHealthIssue(
          "github_not_authenticated",
          "Configure a GitHub connection for a workspace.",
        ),
      ],
    });

    await testPage.goto("/");
    await testPage.getByTestId("sidebar-footer-more-button").click();
    await testPage.getByTestId("sidebar-improve-kandev-button").click();

    const dialog = testPage.getByRole("dialog", { name: "Improve Kandev" });
    await expect(dialog.getByText(/GitHub CLI not authenticated/i)).toBeVisible();
    await expect(dialog.locator("code", { hasText: /^gh$/ })).toBeVisible();
    await expect(dialog.getByText(/\{\{/)).toHaveCount(0);
    await expect(testPage.getByTestId("improve-kandev-proceed")).toHaveCount(0);

    await prCapture.screenshot("gh-auth-notice", {
      caption: "The gh-auth notice renders the CLI name instead of {{binary}}",
    });
  });

  test("saved skip-intro recovers after GitHub setup is completed", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    for (const workspace of (await apiClient.listWorkspaces()).workspaces.filter(
      (item) => item.name === "Improve Kandev",
    )) {
      await apiClient.deleteWorkspace(workspace.id, "Improve Kandev");
    }
    await apiClient.createWorkspace("Improve Kandev");
    await mockImproveKandevApis(testPage, seedData, {
      healthAuthentication: "not_configured",
    });
    await testPage.addInitScript(() =>
      window.localStorage.setItem("kandev.improveKandev.skipIntro", "true"),
    );
    let healthAuthentication: "available" | "not_configured" = "not_configured";
    await testPage.unroute(HEALTH_URL);
    await testPage.route(HEALTH_URL, (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          healthy: healthAuthentication === "available",
          issues: [],
          checks: [],
          github_authentication: healthAuthentication,
        }),
      }),
    );
    let bootstrapRequests = 0;
    testPage.on("request", (request) => {
      if (request.method() === "POST" && BOOTSTRAP_PATH.test(new URL(request.url()).pathname)) {
        bootstrapRequests += 1;
      }
    });

    await testPage.goto("/");
    await testPage.getByTestId("sidebar-footer-more-button").click();
    await testPage.getByTestId("sidebar-improve-kandev-button").click();

    const dialog = testPage.getByRole("dialog", { name: "Improve Kandev" });
    await expect(dialog.getByText("Configure a GitHub connection for a workspace.")).toBeVisible();
    const configure = dialog.getByRole("link", { name: "Configure GitHub" });
    await expect(configure).toBeVisible();
    await expect(dialog.getByTestId("improve-kandev-proceed")).toHaveCount(0);
    expect(bootstrapRequests).toBe(0);
    await prCapture.screenshot("skip-intro-github-setup-required", {
      caption: "Saved skip-intro opens the GitHub setup recovery guidance",
    });

    await configure.click();
    await expect(testPage).toHaveURL(/\/settings\/integrations\/github$/);

    healthAuthentication = "available";
    await testPage.goto("/");
    await testPage.getByTestId("sidebar-footer-more-button").click();
    await testPage.getByTestId("sidebar-improve-kandev-button").click();

    const recoveredDialog = testPage.getByTestId("create-task-dialog");
    await expect(recoveredDialog).toBeVisible({ timeout: 10_000 });
    await recoveredDialog.getByTestId("task-title-input").fill("GitHub setup recovery");
    await recoveredDialog
      .getByTestId("task-description-input")
      .fill("Confirm Improve Kandev resumes after GitHub setup.");
    await expect(recoveredDialog.getByTestId("submit-start-agent")).toBeEnabled({
      timeout: 10_000,
    });
    await expect.poll(() => bootstrapRequests).toBe(1);
  });
});
