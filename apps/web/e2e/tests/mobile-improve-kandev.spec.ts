import { test, expect } from "../fixtures/test-base";
import { waitForHttp } from "../helpers/causal-waits";

const BOOTSTRAP_URL = "**/api/v1/system/improve-kandev/bootstrap";
const BOOTSTRAP_STATUS_URL = "**/api/v1/system/improve-kandev/bootstrap/*";
const HEALTH_URL = "**/api/v1/system/health";
const BOOTSTRAP_PATH = /^\/api\/v1\/system\/improve-kandev\/bootstrap$/;
const BOOTSTRAP_STATUS_PATH = /^\/api\/v1\/system\/improve-kandev\/bootstrap\/[^/]+$/;

test.describe("Improve Kandev on mobile", () => {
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
    let healthAuthentication: "available" | "not_configured" = "not_configured";
    await testPage.route(HEALTH_URL, (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          healthy: true,
          issues: [],
          checks: [],
          github_authentication: healthAuthentication,
        }),
      }),
    );
    await testPage.route(BOOTSTRAP_URL, (route) =>
      route.fulfill({
        status: 202,
        contentType: "application/json",
        body: JSON.stringify({ job_id: "mobile-recovery-job" }),
      }),
    );
    await testPage.route(BOOTSTRAP_STATUS_URL, (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        headers: { "Cache-Control": "no-store" },
        body: JSON.stringify({
          workspace_id: seedData.workspaceId,
          repository_id: seedData.repositoryId,
          workflow_id: seedData.workflowId,
          issue_workflow_id: seedData.workflowId,
          branch: "main",
          bundle_dir: "/tmp/kandev-improve-mobile-e2e",
          bundle_file: "/tmp/kandev-improve-mobile-e2e/diagnostic-bundle.zip",
          github_login: "octocat",
          has_write_access: false,
          fork_status: "unknown",
        }),
      }),
    );
    await testPage.addInitScript(() =>
      window.localStorage.setItem("kandev.improveKandev.skipIntro", "true"),
    );
    let bootstrapRequests = 0;
    testPage.on("request", (request) => {
      if (request.method() === "POST" && BOOTSTRAP_PATH.test(new URL(request.url()).pathname)) {
        bootstrapRequests += 1;
      }
    });

    await testPage.goto("/");
    await testPage.getByTestId("app-nav-trigger").tap();
    await testPage.getByTestId("mobile-improve-kandev-button").tap();

    const dialog = testPage.getByRole("dialog", { name: "Improve Kandev" });
    await expect(dialog.getByText("Configure a GitHub connection for a workspace.")).toBeVisible();
    await dialog.evaluate(async (element) => {
      const animations = element.getAnimations({ subtree: true }).filter((animation) => {
        if (animation.playState !== "running") return false;
        const iterations = animation.effect?.getComputedTiming().iterations;
        return typeof iterations === "number" && Number.isFinite(iterations);
      });
      await Promise.all(animations.map((animation) => animation.finished.catch(() => undefined)));
    });
    const configure = dialog.getByRole("link", { name: "Configure GitHub" });
    await expect(configure).toBeVisible();
    expect((await configure.boundingBox())?.height).toBeGreaterThanOrEqual(44);
    await expect(dialog.getByTestId("improve-kandev-proceed")).toHaveCount(0);
    expect(bootstrapRequests).toBe(0);
    await prCapture.screenshot("phone-skip-intro-github-setup-required", {
      caption: "Phone Improve Kandev keeps saved skip-intro behind GitHub setup",
    });

    await configure.tap();
    await expect(testPage).toHaveURL(/\/settings\/integrations\/github$/);

    healthAuthentication = "available";
    await testPage.goto("/");
    await testPage.getByTestId("app-nav-trigger").tap();
    await testPage.getByTestId("mobile-improve-kandev-button").tap();

    const recoveredDialog = testPage.getByTestId("create-task-dialog");
    await expect(recoveredDialog).toBeVisible({ timeout: 10_000 });
    await recoveredDialog.getByTestId("task-title-input").fill("Mobile GitHub setup recovery");
    await recoveredDialog
      .getByTestId("task-description-input")
      .fill("Confirm Improve Kandev resumes after GitHub setup.");
    const submit = recoveredDialog.getByTestId("submit-start-agent");
    await expect(submit).toBeEnabled({ timeout: 10_000 });
    await expect.poll(() => bootstrapRequests).toBe(1);
  });

  test("dismisses the intro and reaches the issue-only task option without overflow", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await testPage.setViewportSize({
      width: process.env.CAPTURE_PR_ASSETS ? 390 : 700,
      height: 900,
    });
    await apiClient.saveUserSettings({ agent_generated_task_titles: false });
    await testPage.route(HEALTH_URL, (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ healthy: true, issues: [], github_authentication: "available" }),
      }),
    );
    await testPage.route(BOOTSTRAP_URL, (route) =>
      route.fulfill({
        status: 202,
        contentType: "application/json",
        body: JSON.stringify({ job_id: "mobile-job-1" }),
      }),
    );
    let firstStatusRead = true;
    await testPage.route(BOOTSTRAP_STATUS_URL, (route) => {
      if (firstStatusRead) {
        firstStatusRead = false;
        return route.fulfill({
          status: 500,
          contentType: "application/json",
          body: JSON.stringify({ error: "Temporary bootstrap failure" }),
        });
      }
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        headers: { "Cache-Control": "no-store" },
        body: JSON.stringify({
          workspace_id: seedData.workspaceId,
          repository_id: seedData.repositoryId,
          workflow_id: seedData.workflowId,
          issue_workflow_id: seedData.workflowId,
          branch: "main",
          bundle_dir: "/tmp/kandev-improve-mobile-e2e",
          bundle_file: "/tmp/kandev-improve-mobile-e2e/diagnostic-bundle.zip",
          github_login: "octocat",
          has_write_access: false,
          fork_status: "blocked_managed",
          fork_reason_code: "managed_unavailable",
        }),
      });
    });

    await testPage.goto("/");
    await testPage.getByTestId("app-nav-trigger").tap();
    const improveButton = testPage.getByTestId("mobile-improve-kandev-button");
    await expect(improveButton).toBeVisible();
    await improveButton.tap();

    const preference = testPage.getByTestId("improve-kandev-skip-intro");
    await expect(preference).toBeVisible();
    const preferenceBox = await preference.boundingBox();
    expect(preferenceBox?.height).toBeGreaterThanOrEqual(44);
    await preference.tap();
    const failedStatusRead = waitForHttp(testPage, "GET", BOOTSTRAP_STATUS_PATH, {
      predicate: (response) => response.status() === 500,
    });
    await testPage.getByTestId("improve-kandev-proceed").tap();

    const createDialog = testPage.getByTestId("create-task-dialog");
    await expect(createDialog).toBeVisible({ timeout: 10_000 });
    const title = "Mobile issue fallback";
    const description = "Describe the problem";
    await createDialog.getByTestId("task-title-input").fill(title);
    await createDialog.getByTestId("task-description-input").fill(description);
    await failedStatusRead;
    const retry = createDialog.getByTestId("improve-kandev-retry");
    await expect(retry).toBeVisible({ timeout: 10_000 });
    expect((await retry.boundingBox())?.height).toBeGreaterThanOrEqual(44);
    await expect(
      createDialog.getByTestId("task-create-form-body").getByText("Temporary bootstrap failure"),
    ).toBeVisible();
    await expect(
      testPage.getByTestId("toast-message").filter({ hasText: "Could not prepare Improve Kandev" }),
    ).toBeVisible();
    await prCapture.screenshot("phone-bootstrap-retry", {
      caption: "Phone Improve Kandev form with its draft preserved and touch-sized inline Retry",
    });
    const retryAdmission = waitForHttp(testPage, "POST", BOOTSTRAP_PATH, {
      predicate: (response) => response.status() === 202,
    });
    const readyStatusRead = waitForHttp(testPage, "GET", BOOTSTRAP_STATUS_PATH, {
      predicate: (response) => response.status() === 200,
    });
    await retry.tap();
    await Promise.all([retryAdmission, readyStatusRead]);
    const reason =
      "Managed GitHub access could not prepare a verified fork for this task. Check the workspace GitHub connection or open an issue instead.";
    const status = createDialog.getByTestId("task-create-dialog-footer").getByRole("status");
    const start = createDialog.getByTestId("submit-start-agent");
    await expect(createDialog.getByTestId("task-create-form-body").getByText(reason)).toBeVisible({
      timeout: 10_000,
    });
    await expect(status).toHaveText(reason);
    await expect(status).toBeVisible();
    await expect(start).toHaveAccessibleDescription(reason);
    await expect(createDialog.getByTestId("task-title-input")).toHaveValue(title);
    await expect(createDialog.getByTestId("task-description-input")).toContainText(description);
    await expect(start).toBeDisabled();
    await createDialog.getByRole("tab", { name: "Open issue" }).tap();
    await expect(
      createDialog.getByText(/only create a GitHub issue.*will not implement/i),
    ).toBeVisible();
    await expect(start).toBeEnabled({ timeout: 10_000 });
    await expect(status).toBeEmpty();
    await expect(start).not.toHaveAttribute("aria-describedby");
    expect(
      await testPage.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).toBe(true);
  });
});
