import { test, expect } from "../../fixtures/office-fixture";
import { AppSidebarPage } from "../../pages/app-sidebar-page";

test.describe("Sidebar live agent indicator", () => {
  test("CEO row shows static status dot (no 'live' badge) when idle", async ({
    testPage,
    officeSeed: _,
  }) => {
    await testPage.goto("/office");

    // The CEO agent appears in the unified AppSidebar's Agents section
    // (`<aside data-testid="app-sidebar">`). That section is a COLLAPSIBLE
    // `AppSidebarSection` that defaults to collapsed on `/office`, so expand it
    // before asserting the row. With no active task sessions the row should
    // render the static AgentStatusDot, NOT the emerald pulsing dot +
    // "{N} live" badge (LiveAgentIndicator).
    const sidebar = new AppSidebarPage(testPage);
    await sidebar.expandSection("Agents");
    await expect(sidebar.root.getByText("CEO").first()).toBeVisible({ timeout: 10_000 });
    await expect(sidebar.root.getByText(/\d+ live/)).toHaveCount(0);
  });

  test("CEO row shows '1 live' badge when a session is RUNNING", async ({
    testPage,
    apiClient,
    officeSeed,
  }) => {
    const task = await apiClient.createTask(officeSeed.workspaceId, "Sidebar Live Indicator Task", {
      workflow_id: officeSeed.workflowId,
    });
    expect(task.id).toBeTruthy();

    await testPage.goto("/office");
    const sidebar = new AppSidebarPage(testPage);
    await sidebar.expandSection("Agents");
    const chat = sidebar.root.getByRole("link", { name: "CEO Chat", exact: true });
    await expect(chat).toBeVisible();
    const idleX = await chat.evaluate((el) => el.getBoundingClientRect().x);

    await apiClient.seedTaskSession(task.id, {
      state: "RUNNING",
      agentProfileId: officeSeed.agentId,
      startedAt: new Date().toISOString(),
    });
    const badge = sidebar.root.getByText("1 live", { exact: true });
    await expect(badge).toBeVisible();
    expect(await badge.evaluate((el) => el.getBoundingClientRect().right)).toBeLessThan(idleX);
    expect(await chat.evaluate((el) => el.getBoundingClientRect().x)).toBe(idleX);
  });
});
