import { expect, test } from "../../fixtures/office-fixture";
import type { ApiClient } from "../../helpers/api-client";

type OfficeSeed = {
  workspaceId: string;
  agentId: string;
  workflowId: string;
};

async function seedFailedRun(
  apiClient: ApiClient,
  officeSeed: OfficeSeed,
  taskTitle: string,
  errorMessage: string,
) {
  const task = await apiClient.createTask(officeSeed.workspaceId, taskTitle, {
    workflow_id: officeSeed.workflowId,
  });
  await apiClient.rawRequest("PATCH", `/api/v1/office/tasks/${task.id}`, {
    assignee_agent_profile_id: officeSeed.agentId,
  });
  return apiClient.seedAgentFailure({
    taskId: task.id,
    agentProfileId: officeSeed.agentId,
    errorMessage,
  });
}

test("mobile run observation keeps identity visible without document overflow", async ({
  testPage,
  apiClient,
  officeSeed,
}) => {
  const run = await apiClient.seedRun({
    agentProfileId: officeSeed.agentId,
    status: "finished",
    reason: "routine_dispatch_manual",
  });

  await testPage.goto(`/office/agents/${officeSeed.agentId}/runs/${run.run_id}`);
  await expect(testPage.getByTestId("run-header")).toBeVisible();
  await expect(testPage.getByTestId("run-agent-name")).toHaveText("CEO");
  expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
    await testPage.evaluate(() => document.documentElement.clientWidth),
  );
});

test("mobile Office navigation reaches a failed run through Agents and Runs", async ({
  testPage,
  apiClient,
  officeSeed,
}) => {
  const errorMessage = "mobile run failed";
  const { run_id: runId } = await seedFailedRun(
    apiClient,
    officeSeed,
    "Mobile failed run",
    errorMessage,
  );

  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.goto("/office/tasks");
  await testPage.getByTestId("app-nav-trigger").tap();

  const navigation = testPage.getByTestId("app-nav-sheet");
  await navigation.getByRole("link", { name: "Agents", exact: true }).tap();
  await expect(testPage).toHaveURL(/\/office\/agents$/);
  await testPage.getByRole("link", { name: /CEO/ }).tap();

  const runsTab = testPage.getByTestId("agent-tab-runs");
  await expect(runsTab).toBeVisible();
  await runsTab.tap();

  const failedRun = testPage.getByTestId(`agent-run-row-${runId}`);
  await expect(failedRun).toBeVisible();
  const runPath = `/office/agents/${officeSeed.agentId}/runs/${runId}`;
  const runDetail = testPage.waitForResponse((response) =>
    response.url().includes(`/api/v1${runPath}`),
  );
  await failedRun.getByRole("link").first().tap();
  await runDetail;

  await expect(testPage).toHaveURL(new URL(runPath, testPage.url()).href);
  await expect(testPage.getByTestId("run-error-message")).toHaveText(errorMessage);
});

test("coarse-pointer sidebar error badges keep a 44px active target above the row link", async ({
  testPage,
  apiClient,
  officeSeed,
}) => {
  const errorMessage = "tablet run failed";
  const { run_id: runId } = await seedFailedRun(
    apiClient,
    officeSeed,
    "Tablet failed run",
    errorMessage,
  );

  await testPage.setViewportSize({ width: 900, height: 900 });
  expect(await testPage.evaluate(() => matchMedia("(pointer: coarse)").matches)).toBe(true);
  await testPage.goto("/office/inbox");

  const runPath = `/office/agents/${officeSeed.agentId}/runs/${runId}`;
  const badge = testPage.locator(`a[href="${runPath}"]`);
  await expect(badge).toBeVisible({ timeout: 10_000 });
  const box = await badge.boundingBox();
  expect(box).not.toBeNull();
  expect(box!.height).toBeGreaterThanOrEqual(44);
  expect(
    await badge.evaluate((element) => {
      const box = element.getBoundingClientRect();
      const hit = document.elementFromPoint(box.x + box.width / 2, box.y + 1);
      return hit === element || element.contains(hit);
    }),
  ).toBe(true);

  const runDetail = testPage.waitForResponse((response) =>
    response.url().includes(`/api/v1${runPath}`),
  );
  await badge.tap({ position: { x: box!.width / 2, y: 1 } });
  await runDetail;

  await expect(testPage.getByTestId("run-error-message")).toHaveText(errorMessage);
});
