import type { Locator, Page } from "@playwright/test";
import { test, expect } from "../fixtures/test-base";
import type { ApiClient } from "../helpers/api-client";
import { watchWs } from "../helpers/causal-waits";
import type { AutomationRun } from "@/lib/types/automation";
import { summaryHasRun } from "../helpers/automation-summary-waits";

/**
 * The Automations section of the app sidebar.
 *
 * Automations are a background concern — they run whether or not anyone is
 * looking — so the section is folded until asked for, and must say how many it
 * is hiding while shut or it reads as empty and nobody opens it. Opened, each
 * row carries the one fact a recurring thing owes its reader: when it last
 * happened.
 *
 * Every test here seeds real automations. A section with nothing in it renders
 * no rows, no count and no times, which would satisfy most of the assertions
 * below while the feature was entirely broken.
 */

type Seed = { workspaceId: string; workflowId: string; startStepId: string };

/** The section header button — the one that toggles the accordion. */
function automationsHeader(page: Page): Locator {
  // Located by role rather than testid because the accessible name carries the
  // collapsed count ("Automations 2"), which is itself part of the contract.
  // The chevron beside it is aria-hidden, so it is not a second match.
  return page.getByTestId("app-sidebar").getByRole("button", { name: /^automations/i });
}

async function seedAutomations(apiClient: ApiClient, seed: Seed, names: string[]) {
  const created = [];
  for (const name of names) {
    created.push(
      await apiClient.seedAutomation({
        workspaceId: seed.workspaceId,
        name,
        workflowId: seed.workflowId,
        workflowStepId: seed.startStepId,
      }),
    );
  }
  return created;
}

test.describe("Automations section in the app sidebar", () => {
  test("starts folded and says how many automations it is hiding", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const [first, second] = await seedAutomations(apiClient, seedData, [
      "Nightly drift",
      "Dependency audit",
    ]);

    await testPage.goto("/");
    const header = automationsHeader(testPage);
    await expect(header).toBeVisible({ timeout: 15_000 });

    // Folded: the accordion reports itself shut and no row is mounted.
    await expect(header).toHaveAttribute("aria-expanded", "false");
    await expect(testPage.getByTestId(`sidebar-automation-${first.id}`)).toHaveCount(0);
    await expect(testPage.getByTestId(`sidebar-automation-${second.id}`)).toHaveCount(0);
    await expect(testPage.getByTestId("automations-all-runs")).toHaveCount(0);

    // …but it still says how much is behind it, or it reads as an empty section.
    await expect(testPage.getByTestId("sidebar-section-collapsed-summary")).toHaveText("2", {
      timeout: 15_000,
    });
  });

  test("opens to the workspace's automations and drops the count", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const [first, second] = await seedAutomations(apiClient, seedData, [
      "Nightly drift",
      "Dependency audit",
    ]);

    await testPage.goto("/");
    const header = automationsHeader(testPage);
    await expect(testPage.getByTestId("sidebar-section-collapsed-summary")).toBeVisible({
      timeout: 15_000,
    });

    await header.click();
    await expect(header).toHaveAttribute("aria-expanded", "true");

    const firstRow = testPage.getByTestId(`sidebar-automation-${first.id}`);
    await expect(firstRow).toBeVisible({ timeout: 15_000 });
    await expect(firstRow).toHaveAttribute("href", `/automations/${first.id}`);
    await expect(testPage.getByTestId(`sidebar-automation-${second.id}`)).toBeVisible();

    // Once the rows are on screen they speak for themselves; the count is noise.
    await expect(testPage.getByTestId("sidebar-section-collapsed-summary")).toHaveCount(0);
    const all = testPage.locator("#sidebar-section-automations").getByRole("link", {
      name: "Open automations",
    });
    await expect(all).toHaveText("Open automations");
    await all.click();
    await expect(testPage).toHaveURL(/\/automations$/);
    await expect(all).toHaveAttribute("aria-current", "page");
  });

  test("opens the active workspace editor from the sidebar and overview with one automation", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const [automation] = await seedAutomations(apiClient, seedData, ["Nightly drift"]);
    const newHref = `/settings/workspaces/${seedData.workspaceId}/automations/new`;
    const ws = watchWs(testPage);
    const definitionsLoaded = ws.waitForResponse("automation.list", {
      where: (rows) => Array.isArray(rows) && rows.some((row) => row.id === automation.id),
    });

    await testPage.goto("/");
    await definitionsLoaded;
    const header = automationsHeader(testPage);
    await expect(header).toBeVisible();
    await header.click();
    const sidebarCreate = testPage
      .locator("#sidebar-section-automations")
      .getByRole("link", { name: "New Automation", exact: true });
    await expect(sidebarCreate).toBeVisible();
    await expect(sidebarCreate).toHaveAttribute("href", newHref);
    const row = testPage.getByTestId(`sidebar-automation-${automation.id}`);
    await expect(row).toBeVisible();
    await expect(row).toHaveAttribute("href", `/automations/${automation.id}`);
    await sidebarCreate.click();
    await expect(testPage.getByTestId("automation-editor")).toBeVisible();
    await expect(testPage).toHaveURL(/\/settings\/workspaces\/[^/]+\/automations\/new$/);

    await testPage.goto("/automations");
    const overviewCreate = testPage.getByTestId("runs-new-automation");
    await expect(overviewCreate).toBeVisible();
    await expect(overviewCreate).toHaveAttribute("aria-label", "New Automation");
    await expect(overviewCreate).toHaveAttribute("href", newHref);
    await expect(overviewCreate.getByText("New Automation", { exact: true })).toBeVisible();
    await expect(overviewCreate.getByText("New", { exact: true })).toBeHidden();
    await overviewCreate.click();
    await expect(testPage.getByTestId("automation-editor")).toBeVisible();
    await expect(testPage).toHaveURL(/\/settings\/workspaces\/[^/]+\/automations\/new$/);
  });

  test("shows how long ago each automation last ran", async ({ testPage, apiClient, seedData }) => {
    const [ran, neverRan] = await seedAutomations(apiClient, seedData, [
      "Nightly drift",
      "Dependency audit",
    ]);
    // A real run, so the age comes from a row the server reported rather than
    // from a placeholder the row could render for anything.
    const task = await apiClient.createTask(seedData.workspaceId, "Nightly drift run", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    await apiClient.seedAutomationRun(ran.id, "succeeded", task.id);

    await testPage.goto("/");
    await automationsHeader(testPage).click();

    const age = testPage.getByTestId(`sidebar-automation-last-run-${ran.id}`);
    await expect(age).toBeVisible({ timeout: 15_000 });
    // The runs rail's own phrasing, so the two surfaces cannot describe the
    // same age differently. Just-seeded, so it is seconds or minutes old.
    await expect(age).toHaveText(/^(just now|\d+[smh] ago)$/);

    // An automation that has never run says nothing rather than "never".
    await expect(testPage.getByTestId(`sidebar-automation-${neverRan.id}`)).toBeVisible();
    await expect(testPage.getByTestId(`sidebar-automation-last-run-${neverRan.id}`)).toHaveCount(0);
  });

  test("refreshes an open row when a run starts without navigation", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const [automation] = await seedAutomations(apiClient, seedData, ["Nightly drift"]);
    const ws = watchWs(testPage);

    await testPage.goto("/");
    const header = automationsHeader(testPage);
    await expect(header).toBeVisible({ timeout: 15_000 });

    const initialSummary = ws.waitForResponse("automation.summaries");
    await header.click();
    await initialSummary;

    const row = testPage.getByTestId(`sidebar-automation-${automation.id}`);
    await expect(row).toBeVisible();
    await expect(row.getByTestId(`sidebar-automation-running-${automation.id}`)).toHaveCount(0);
    const urlBeforeRun = testPage.url();

    const liveSummary = ws.waitForResponse("automation.summaries");
    await apiClient.seedAutomationRun(automation.id, "triggered");
    await liveSummary;

    const runningIndicator = row.getByTestId(`sidebar-automation-running-${automation.id}`);
    await expect(runningIndicator).toBeVisible();
    await expect(runningIndicator).toHaveClass(/animate-spin/);
    await expect(runningIndicator).toHaveAttribute("aria-hidden", "true");
    await expect(row.getByText("Running.")).toBeAttached();
    await expect(testPage).toHaveURL(urlBeforeRun);
    await prCapture.screenshot("automation-sidebar-running", {
      caption: "Expanded desktop Automations sidebar with a running automation indicator",
    });
  });
});

// @covers AC-OFFICE-AUTOMATION-RUNS-001.10 AC-OFFICE-AUTOMATION-RUNS-001.12
test("external definitions update the mounted builtin after create, rename, and delete", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const ws = watchWs(testPage);
  await testPage.goto("/");
  await automationsHeader(testPage).click();
  const section = testPage.locator("#sidebar-section-automations");
  await expect(section.getByRole("link", { name: "New Automation", exact: true })).toBeVisible();
  const original = await section.elementHandle();
  const url = testPage.url();
  const timeOrigin = await testPage.evaluate(() => performance.timeOrigin);
  const layout = (await apiClient.getUserSettings()).settings.sidebar_layouts_by_workspace?.[
    seedData.workspaceId
  ];

  const createdRead = ws.waitForResponse("automation.list", {
    where: (rows) => Array.isArray(rows) && rows.some((row) => row.name === "External definition"),
  });
  const created = await apiClient.wsRequest<{ id: string }>("automation.create", {
    workspace_id: seedData.workspaceId,
    name: "External definition",
    enabled: false,
    repository_mode: "none",
  });
  const row = testPage.getByTestId(`sidebar-automation-${created.id}`);
  await createdRead;
  await expect(row).toContainText("External definition");
  await expect(row).toHaveAttribute("href", `/automations/${created.id}`);

  const renamedRead = ws.waitForResponse("automation.list", {
    where: (rows) =>
      Array.isArray(rows) &&
      rows.some((row) => row.id === created.id && row.name === "External rename"),
  });
  await apiClient.wsRequest("automation.update", { id: created.id, name: "External rename" });
  await renamedRead;
  await expect(row).toContainText("External rename");

  const deletedRead = ws.waitForResponse("automation.list", {
    where: (rows) =>
      rows === null || (Array.isArray(rows) && rows.every((row) => row.id !== created.id)),
  });
  await apiClient.wsRequest("automation.delete", { id: created.id });
  await deletedRead;
  await expect(row).toHaveCount(0);
  await expect(section.getByRole("link", { name: "New Automation", exact: true })).toBeVisible();
  await expect(automationsHeader(testPage)).toHaveAttribute("aria-expanded", "true");
  expect(await section.evaluate((element, previous) => element === previous, original)).toBe(true);
  expect(await testPage.evaluate(() => performance.timeOrigin)).toBe(timeOrigin);
  await expect(testPage).toHaveURL(url);
  expect(
    (await apiClient.getUserSettings()).settings.sidebar_layouts_by_workspace?.[
      seedData.workspaceId
    ],
  ).toEqual(layout);
  await original?.dispose();
});

// @covers AC-OFFICE-AUTOMATION-RUNS-001.9 AC-OFFICE-AUTOMATION-RUNS-001.19 AC-OFFICE-AUTOMATION-RUNS-001.20 AC-OFFICE-AUTOMATION-RUNS-001.21
test("latest failed run is red and recovers after a newer success", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const [automation, paused] = await seedAutomations(apiClient, seedData, [
    "PR tagging",
    "Paused monitor",
  ]);
  await apiClient.seedTrigger({
    automationId: automation.id,
    type: "scheduled",
    config: { cron_expression: "0 0 * * *" },
  });
  await apiClient.wsRequest("automation.update", { id: paused.id, enabled: false });
  const failed = await apiClient.seedAutomationRun(automation.id, "failed");
  await apiClient.seedAutomationRun(paused.id, "failed");
  const ws = watchWs(testPage);
  await testPage.goto("/");
  const loaded = ws.waitForResponse("automation.summaries", {
    where: (payload) => summaryHasRun(payload, failed.id),
  });
  await automationsHeader(testPage).click();
  await loaded;
  const row = testPage.getByTestId(`sidebar-automation-${automation.id}`);
  await expect(row.locator(".bg-red-500")).toBeVisible();
  await expect(row.getByTestId(`sidebar-automation-last-run-${automation.id}`)).toHaveText(
    /^Failed, (just now|\d+[smh] ago)$/,
  );
  const pausedRow = testPage.getByTestId(`sidebar-automation-${paused.id}`);
  await expect(pausedRow.locator(".bg-muted-foreground\\/50")).toBeVisible();
  await expect(pausedRow).toContainText("Failed");
  await expect(pausedRow).toContainText("Paused");
  await prCapture.screenshot("automation-latest-failure-desktop", {
    caption: "UI-01: newest failure and paused-gray failure in the expanded desktop sidebar",
  });
  await row.click();
  const detail = testPage.getByTestId(`run-row-${failed.id}`);
  await expect(detail).toContainText("Failed");
  await expect(detail.locator(".bg-red-500")).toBeVisible();
  await testPage.getByTestId("automations-all-runs").click();
  const agenda = testPage.getByTestId(`agenda-row-${automation.id}`);
  await expect(agenda.locator(".bg-red-500")).toBeVisible();
  await expect(agenda).toContainText("Failed");
  await expect(agenda.getByTestId("automation-next-run")).toContainText("~");
  await expect(agenda).not.toContainText("ago");
  await prCapture.screenshot("automation-latest-failure-agenda", {
    caption: "UI-02: failure is separate from the next-firing datum",
  });
  const mountedRow = await row.elementHandle();
  const runs = await apiClient.wsRequest<AutomationRun[]>("automation.runs.list", {
    automation_id: automation.id,
  });
  await expect.poll(() => Date.now()).toBeGreaterThan(Date.parse(runs[0].created_at) + 1000);
  let successId = "";
  const refreshed = ws.waitForResponse("automation.summaries", {
    where: (payload) => summaryHasRun(payload, successId, "succeeded"),
  });
  successId = (await apiClient.seedAutomationRun(automation.id, "succeeded")).id;
  await refreshed;
  await expect(row.locator(".bg-emerald-500")).toBeVisible();
  await expect(row.getByTestId(`sidebar-automation-last-run-${automation.id}`)).toHaveText(
    /^(just now|\d+[smh] ago)$/,
  );
  await expect(row).not.toContainText("Failed");
  expect(await row.evaluate((element, original) => element === original, mountedRow)).toBe(true);
  const newest = await apiClient.wsRequest<AutomationRun[]>("automation.runs.list", {
    automation_id: automation.id,
  });
  expect(newest[0].id).toBe(successId);
  expect(Date.parse(newest[0].created_at)).toBeGreaterThan(Date.parse(runs[0].created_at));
  await mountedRow?.dispose();
});
