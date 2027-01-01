import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import path from "node:path";
import { devices, expect, type Browser, type BrowserContext } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import { acceptInvite, createInviteToken, login, setupAdmin } from "../../helpers/auth";
import { waitForWebSocketConnected } from "../../helpers/session-store";

const admin = {
  email: "workspace-apps-owner@e2e.dev",
  password: "adminpass123",
  displayName: "Workspace owner",
};
const viewer = {
  email: "workspace-apps-viewer@e2e.dev",
  password: "viewerpass123",
  displayName: "Workspace viewer",
};

async function addViewer(
  browser: Browser,
  owner: BrowserContext,
  backend: { baseUrl: string; frontendUrl: string },
  workspaceUrl: string,
) {
  const account = await browser.newContext({ baseURL: backend.frontendUrl });
  try {
    const token = await createInviteToken(owner, backend.baseUrl, { email: viewer.email });
    await acceptInvite(account, backend.baseUrl, token, viewer);
    await login(account, backend.baseUrl, viewer);
    const directory = await owner.request.get(`${backend.baseUrl}/api/v1/users/directory`);
    expect(directory.ok()).toBe(true);
    const { users }: { users: Array<{ id: string; display_name: string }> } =
      await directory.json();
    const id = users.find(({ display_name }) => display_name === viewer.displayName)?.id;
    expect(id).toBeTruthy();
    const response = await owner.request.put(`${workspaceUrl}/members/${id}`, {
      data: { role: "viewer" },
    });
    expect(response.ok()).toBe(true);
    return { id, storageState: await account.storageState() };
  } finally {
    await account.close();
  }
}

async function checkViewerPage(
  context: BrowserContext,
  workspaceId: string,
  label: string,
  report: (page: import("@playwright/test").Page, name: string) => Promise<void>,
) {
  await context.addInitScript(() => {
    localStorage.setItem("kandev.onboarding.completed", "true");
    Object.assign(window, { __KANDEV_E2E_EXPOSE_STORE__: true });
  });
  const page = await context.newPage();
  await page.goto(`/settings/workspaces/${workspaceId}`);
  const control = page.getByTestId("workspace-kanban-switch");
  await expect(control).toBeDisabled();
  await expect(control).not.toBeChecked();
  const apps = page.getByTestId("workspace-apps-settings");
  await expect(
    apps.getByText("Only people who can configure this workspace can change this."),
  ).toBeVisible();
  await apps.scrollIntoViewIfNeeded();
  await report(page, label);
  await page.reload();
  await expect(control).not.toBeChecked();
  await page.goto("/settings/preferences/appearance");
  await expect(page.getByRole("heading", { name: "Appearance", exact: true })).toBeVisible();
  await expect(page.getByTestId("startup-page-settings-card")).toHaveCount(0);
  await page.goto("/settings/preferences/keyboard-shortcuts");
  await expect(page.getByTestId("shortcut-recorder-SEARCH")).toBeVisible();
  await expect(page.getByText("New Task", { exact: true })).toHaveCount(0);
  await page.goto(`/?workspaceId=${workspaceId}`);
  await expect(page.getByTestId("workspace-home")).toBeVisible();
  await page.route(/\/api\/v1\/agents$/, (route) => route.fulfill({ json: { agents: [] } }));
  await page.reload();
  const home = page.getByTestId("workspace-home");
  await expect(
    home.getByText("Ask someone who manages this Kandev to connect an agent."),
  ).toBeVisible();
  await expect(home.getByRole("link", { name: "Connect an agent" })).toHaveCount(0);
  await expect(home.getByTestId("quick-chat-send")).toHaveCount(0);
  await report(page, `restricted-${label}`);
  return page;
}

// @covers AC-UI-WORKSPACE-APPS-001.1
test("a viewer reads confirmed state on desktop and phone and cannot save apps", async ({
  backend,
  browser,
}, info) => {
  test.setTimeout(120_000);
  await backend.restart({
    KANDEV_FEATURES_AUTH: "true",
    ...WORKBENCH_ENV,
    KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "workspace-apps-auth.db"),
  });
  const owner = await browser.newContext({ baseURL: backend.frontendUrl });
  try {
    await setupAdmin(owner, backend.baseUrl, admin);
    await login(owner, backend.baseUrl, admin);
    const created = await owner.request.post(`${backend.baseUrl}/api/v1/workspaces`, {
      data: { name: "Shared workspace apps" },
    });
    expect(created.ok()).toBe(true);
    const { id, updated_at } = await created.json();
    const endpoint = `${backend.baseUrl}/api/v1/workspaces/${id}`;
    const viewerAccount = await addViewer(browser, owner, backend, endpoint);
    const saved = await owner.request.patch(endpoint, {
      data: {
        expected_updated_at: updated_at,
        app_preferences: { enabled: { kanban: false } },
      },
    });
    expect(saved.ok()).toBe(true);
    const current = await saved.json();

    for (const [label, settings] of [
      ["desktop", { ...devices["Desktop Chrome"], viewport: { width: 1440, height: 900 } }],
      ["phone", { ...devices["Pixel 5"], viewport: { width: 390, height: 844 } }],
    ] as const) {
      const reader = await browser.newContext({
        ...settings,
        storageState: viewerAccount.storageState,
        baseURL: backend.frontendUrl,
      });
      try {
        const page = await checkViewerPage(reader, id, label, async (page, name) => {
          await page.screenshot({
            path: info.outputPath(`viewer-${name}.png`),
            animations: "disabled",
            scale: "css",
          });
        });
        const denied = await reader.request.patch(endpoint, {
          data: {
            expected_updated_at: current.updated_at,
            app_preferences: { enabled: { kanban: true } },
          },
        });
        expect(denied.status()).toBe(403);
        if (label === "phone") {
          await waitForWebSocketConnected(page);
          const removed = await owner.request.delete(`${endpoint}/members/${viewerAccount.id}`);
          expect(removed.ok()).toBe(true);
          await expect(page.getByRole("alert")).toHaveText("Workspace not found");
          await expect(page.getByTestId("workspace-home")).toHaveCount(0);
          await page.goto("/");
          const home = page.getByTestId("workspace-home");
          await expect(
            home.getByRole("heading", { name: "Create a workspace to get started" }),
          ).toBeVisible();
          await expect(home.getByRole("link", { name: "Create workspace" })).toHaveAttribute(
            "href",
            "/settings/workspaces?new=1",
          );
          await expect(home.getByTestId("quick-chat-send")).toHaveCount(0);
          await page.screenshot({ path: info.outputPath("no-workspace-phone.png"), scale: "css" });
          await page.setViewportSize({ width: 1440, height: 900 });
          await page.reload();
          await expect(home.getByRole("link", { name: "Create workspace" })).toBeVisible();
          await page.screenshot({
            path: info.outputPath("no-workspace-desktop.png"),
            scale: "css",
          });
        }
      } finally {
        await reader.close();
      }
    }
  } finally {
    await owner.close();
    await backend.restart();
  }
});
