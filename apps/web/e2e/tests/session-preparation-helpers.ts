import { expect, type Page, type TestInfo } from "@playwright/test";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "../helpers/api-client";
import type { PrAssetCapture } from "../helpers/pr-asset-capture";
import { routeGatewayNotifications } from "../helpers/ws-capture";

export async function checkPreparation(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  info: TestInfo,
  prCapture: PrAssetCapture,
) {
  const notifications = await routeGatewayNotifications(page);
  const task = await api.createTask(seed.workspaceId, "Preparation progress", {
    workflow_id: seed.workflowId,
    workflow_step_id: seed.startStepId,
  });
  const attempt = { preparation_id: "first", preparation_started_at: "2100-01-01T00:00:00Z" };
  const { session_id } = await api.seedTaskSession(task.id, {
    state: "IDLE",
    agentProfileId: seed.agentProfileId,
    metadata: { prepare_attempt: { ...attempt, stage: "repository_clone" } },
  });
  await page.goto(`/t/${task.id}`);
  const panel = page.getByTestId("prepare-progress-panel");
  const label = panel.getByTestId("prepare-progress-toggle");
  await expect(label).toContainText("Cloning repository");
  if (prCapture.capturing) {
    await prCapture.screenshot("loading", {
      caption: "The repository clone stage appears before the agent starts.",
      locator: panel,
    });
  }
  await panel.screenshot({ path: info.outputPath("loading.png") });
  const previousSocketGeneration = notifications.connectionGeneration();
  await page.reload();
  await expect(label).toContainText("Cloning repository");
  await expect
    .poll(() => notifications.hasLiveConnectionAfter(previousSocketGeneration))
    .toBe(true);
  const common = {
    task_id: task.id,
    session_id,
    execution_id: "checkout",
    timestamp: new Date().toISOString(),
    ...attempt,
  };
  const step = {
    ...common,
    step_name: "Clone repository",
    step_kind: "repository_clone",
    step_index: 0,
    total_steps: 1,
    status: "running",
  };
  notifications.send("executor.prepare.progress", {
    ...step,
    sequence: 2,
    transfer: { percent: 42, bytes: 18874368 },
  });
  await expect(label).toContainText("42% 18.0 MB");
  await expect(panel).toHaveCount(1);
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    .toBe(true);
  if (prCapture.capturing) {
    await prCapture.screenshot("transfer", {
      caption: "The active clone stage shows measured transfer progress.",
      locator: panel,
    });
  }
  await panel.screenshot({ path: info.outputPath("transfer.png") });
  const details = panel.getByRole("button", { name: "Show preparation details" });
  if (info.project.name === "mobile-chrome") {
    expect((await details.boundingBox())?.height).toBeGreaterThanOrEqual(44);
    await details.tap();
  } else {
    await details.click();
  }
  await expect(label).toContainText("42%");
  await expect(panel).toHaveAttribute("data-expanded", "true");
  notifications.send("executor.prepare.completed", {
    ...common,
    success: false,
    steps: [
      { kind: "repository_clone", name: "Clone repository", status: "completed" },
      {
        kind: "repository_fetch",
        name: "Fetch repository",
        status: "failed",
        failure_code: "authentication",
      },
    ],
  });
  await expect(label).toContainText("Check repository access");
  await expect(panel.getByText("Fetching repository updates", { exact: true })).toBeVisible();
  if (prCapture.capturing) {
    await prCapture.screenshot("error", {
      caption: "Authentication failure remains visible with recovery guidance.",
      locator: panel,
    });
  }
  await panel.screenshot({ path: info.outputPath("error.png") });
  const retry = {
    ...step,
    preparation_id: "retry",
    preparation_started_at: "2100-01-02T00:00:00Z",
    step_kind: "worktree_create",
    step_name: "Create worktree",
  };
  notifications.send("executor.prepare.progress", retry);
  await expect(label).toContainText("Creating worktree");
  if ((await panel.getAttribute("data-expanded")) !== "true") {
    const showDetails = panel.getByRole("button", { name: "Show preparation details" });
    if (info.project.name === "mobile-chrome") {
      await showDetails.tap();
    } else {
      await showDetails.click();
    }
  }
  await expect(panel.getByText("Fetching repository updates", { exact: true })).toHaveCount(0);
  if (prCapture.capturing) {
    await prCapture.screenshot("worktree-creation", {
      caption: "The retry reports worktree creation after checkout refresh is complete.",
      locator: panel,
    });
  }
  notifications.send("executor.prepare.completed", {
    ...retry,
    success: true,
    steps: [{ name: "Create worktree", kind: "worktree_create", status: "completed" }],
  });
  notifications.send("executor.prepare.progress", step);
  await expect(label).toContainText("Environment prepared");

  const unsupportedAttempt = {
    ...step,
    preparation_id: "unsupported-filter",
    preparation_started_at: "2100-01-03T00:00:00Z",
  };
  notifications.send("executor.prepare.progress", unsupportedAttempt);
  notifications.send("executor.prepare.completed", {
    ...unsupportedAttempt,
    success: false,
    steps: [
      {
        kind: "repository_clone",
        name: "Clone repository",
        status: "failed",
        failure_code: "unsupported_filter",
      },
    ],
  });
  await expect(label).toContainText("This Git server does not support on-demand downloads");
  if (prCapture.capturing) {
    await prCapture.screenshot("unsupported-filter-recovery", {
      caption: "Recovery guidance for a Git server without on-demand clone support.",
      locator: panel,
    });
  }

  const finalRetry = {
    ...retry,
    preparation_id: "final-retry",
    preparation_started_at: "2100-01-04T00:00:00Z",
  };
  notifications.send("executor.prepare.progress", finalRetry);
  await expect(label).toContainText("Creating worktree");
  notifications.send("executor.prepare.completed", {
    ...finalRetry,
    success: true,
    steps: [{ name: "Create worktree", kind: "worktree_create", status: "completed" }],
  });
  notifications.send("executor.prepare.progress", unsupportedAttempt);
  await expect(label).toContainText("Environment prepared");
  await expect(panel).toHaveCount(1);
  if (prCapture.capturing) {
    await prCapture.screenshot("recovered", {
      caption: "A completed preparation remains settled after an older progress update.",
      locator: panel,
    });
  }
  await panel.screenshot({ path: info.outputPath("recovered.png") });
}
