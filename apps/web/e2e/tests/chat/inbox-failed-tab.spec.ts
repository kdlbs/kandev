// @covers AC-UI-INBOX-TRIAGE-001.1, AC-UI-INBOX-TRIAGE-001.5, AC-UI-INBOX-TRIAGE-002.4
import { test, expect } from "../../fixtures/test-base";
import { injectLatency } from "../../helpers/causal-waits";
import { seedFailedInboxTask } from "./inbox-triage.helpers";

const INBOX_READ_URL = /\/api\/v1\/inbox\?/;

async function seedFailedTask(
  apiClient: Parameters<typeof seedFailedInboxTask>[0],
  seedData: Parameters<typeof seedFailedInboxTask>[1],
  title: string,
) {
  return seedFailedInboxTask(apiClient, seedData, title, `Simulated failure for ${title}`);
}

test.describe("Inbox Needs you workspace eligibility", () => {
  test("includes failed tasks once and maps the saved Failed link to Needs you", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(60_000);
    const title = "Inbox Failed Task Fixture";
    const reason = `Simulated failure for ${title}`;
    const { taskId } = await seedFailedTask(apiClient, seedData, title);

    await testPage.goto("/needs-you-inbox?tab=failed");

    const row = testPage.getByTestId("failed-inbox-row").filter({ hasText: title });
    await expect(row).toBeVisible({ timeout: 30_000 });
    await expect(row).toContainText(reason);
    await expect(testPage.getByRole("tab", { name: /Needs you/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await expect(testPage.getByTestId("inbox-tab-needs-you-badge")).toHaveText("1");

    const sidebarInbox = testPage.getByTestId("sidebar-needs-you-inbox");
    await expect(sidebarInbox).toContainText("1");
    await row.getByTestId("failed-inbox-open-task").click();
    await expect(testPage).toHaveURL((url) => url.pathname === `/t/${taskId}`);
  });

  test("clears the stale count while a re-visited workspace refreshes", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(60_000);
    const title = "Workspace Switch Back Fixture";
    await seedFailedTask(apiClient, seedData, title);
    const workspaceB = await apiClient.createWorkspace("Inbox Switch Target");

    try {
      await testPage.goto("/needs-you-inbox");
      await expect(testPage.getByTestId("inbox-tab-needs-you-badge")).toHaveText("1", {
        timeout: 30_000,
      });

      await testPage.getByTestId("sidebar-workspace-trigger").click();
      await testPage.getByTestId(`sidebar-workspace-item-${workspaceB.id}`).click();
      await expect(testPage).toHaveURL((url) => url.pathname === "/");
      await testPage.getByTestId("sidebar-needs-you-inbox").click();
      await expect(testPage).toHaveURL(/\/needs-you-inbox$/);
      await expect(testPage.getByRole("tab", { name: /Needs you/ })).toBeVisible();
      await expect(testPage.getByTestId("inbox-tab-needs-you-badge")).toHaveCount(0);

      let delayNextWorkspaceRead = true;
      let resolveReadStarted!: () => void;
      const readStarted = new Promise<void>((resolve) => {
        resolveReadStarted = resolve;
      });
      await testPage.route(INBOX_READ_URL, async (route) => {
        const url = new URL(route.request().url());
        if (
          delayNextWorkspaceRead &&
          url.searchParams.get("workspace_id") === seedData.workspaceId &&
          url.searchParams.get("view") === "needs-you"
        ) {
          delayNextWorkspaceRead = false;
          resolveReadStarted();
          await injectLatency(1500, "observe the re-visited workspace loading state");
        }
        await route.continue();
      });

      await testPage.getByTestId("sidebar-workspace-trigger").click();
      await testPage.getByTestId(`sidebar-workspace-item-${seedData.workspaceId}`).click();
      await expect(testPage).toHaveURL((url) => url.pathname === "/");
      await readStarted;
      await expect(testPage.getByTestId("sidebar-needs-you-inbox")).not.toContainText("1");

      await testPage.getByTestId("sidebar-needs-you-inbox").click();
      await expect(testPage).toHaveURL(/\/needs-you-inbox$/);
      const badge = testPage.getByTestId("inbox-tab-needs-you-badge");
      await expect(badge).not.toHaveText("1");
      await expect(
        testPage.getByTestId("needs-you-inbox-row").filter({ hasText: title }),
      ).toHaveCount(0);
      await expect(badge).toHaveText("1", { timeout: 15_000 });
    } finally {
      await apiClient.deleteWorkspace(workspaceB.id, workspaceB.name);
    }
  });

  test("clears a stale count after switching workspaces while Inbox is closed", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(60_000);
    const title = "Inbox Closed Workspace Switch Fixture";
    await seedFailedTask(apiClient, seedData, title);
    const workspaceB = await apiClient.createWorkspace("Inbox Closed Switch Target");

    try {
      await testPage.goto("/needs-you-inbox");
      await expect(testPage.getByTestId("inbox-tab-needs-you-badge")).toHaveText("1", {
        timeout: 30_000,
      });
      await testPage
        .getByTestId("app-sidebar")
        .getByRole("link", { name: "Home", exact: true })
        .click();
      await expect(testPage).toHaveURL((url) => url.pathname === "/");

      await testPage.getByTestId("sidebar-workspace-trigger").click();
      const workspaceTrigger = testPage.getByTestId("sidebar-workspace-trigger");
      const itemB = testPage.getByTestId(`sidebar-workspace-item-${workspaceB.id}`);
      await itemB.click();
      await expect(itemB).toHaveCount(0);
      await expect(workspaceTrigger).toHaveAttribute("aria-expanded", "false");

      let delayNextWorkspaceRead = true;
      let resolveReadStarted!: () => void;
      const readStarted = new Promise<void>((resolve) => {
        resolveReadStarted = resolve;
      });
      await testPage.route(INBOX_READ_URL, async (route) => {
        const url = new URL(route.request().url());
        if (
          delayNextWorkspaceRead &&
          url.searchParams.get("workspace_id") === seedData.workspaceId &&
          url.searchParams.get("view") === "needs-you"
        ) {
          delayNextWorkspaceRead = false;
          resolveReadStarted();
          await injectLatency(1500, "observe the re-visited workspace loading state");
        }
        await route.continue();
      });

      const itemA = testPage.getByTestId(`sidebar-workspace-item-${seedData.workspaceId}`);
      await workspaceTrigger.click();
      await itemA.click();
      await expect(itemA).toHaveCount(0);
      await expect(testPage).toHaveURL((url) => url.pathname === "/");
      await readStarted;
      await expect(testPage.getByTestId("sidebar-needs-you-inbox")).not.toContainText("1");

      await testPage.getByTestId("sidebar-needs-you-inbox").click();
      await expect(testPage).toHaveURL(/\/needs-you-inbox$/);
      const badge = testPage.getByTestId("inbox-tab-needs-you-badge");
      await expect(badge).not.toHaveText("1");
      await expect(
        testPage.getByTestId("needs-you-inbox-row").filter({ hasText: title }),
      ).toHaveCount(0);
      await expect(badge).toHaveText("1", { timeout: 15_000 });
    } finally {
      await apiClient.deleteWorkspace(workspaceB.id, workspaceB.name);
    }
  });
});
