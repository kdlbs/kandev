import { devices, expect } from "@playwright/test";
import path from "node:path";
import { backendFixture as test } from "../../fixtures/backend";
import { login, setupAdmin } from "../../helpers/auth";
import { installFixturePlugin, PLUGIN_ID } from "../../helpers/plugin-fixture";
import { GATING_ADMIN } from "./data-storage-gating-helpers";

export function testExecutorPolicySettings(phone = false) {
  test("saves a reversible executor restriction and preserves the deployment lock", async ({
    backend,
    browser,
  }) => {
    const startup = {
      KANDEV_FEATURES_AUTH: "true",
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "executor-policy.db"),
      KANDEV_DISABLED_EXECUTOR_TYPES: "ssh",
    };
    await backend.restart(startup);
    const context = await browser.newContext({
      ...(phone ? devices["Pixel 5"] : devices["Desktop Chrome"]),
      baseURL: backend.frontendUrl,
    });
    try {
      await setupAdmin(context, backend.baseUrl, GATING_ADMIN);
      await login(context, backend.baseUrl, GATING_ADMIN);
      const page = await context.newPage();
      if (phone) expect((await page.viewportSize())?.width).toBe(393);
      await page.goto("/settings/system/executor-policy");
      const worktree = page.getByTestId("executor-policy-worktree");
      const save = page
        .getByTestId("settings-floating-save")
        .getByRole("button", { name: "Save changes" });
      await expect(page.getByTestId("executor-policy-ssh")).toBeDisabled();
      await expect(page.getByTestId("executor-policy-ssh")).toHaveAttribute(
        "aria-checked",
        "false",
      );
      await expect(worktree).toHaveAttribute("aria-checked", "true");
      await worktree.click();
      const response = page.waitForResponse(
        (res) =>
          res.url().endsWith("/api/v1/instance/executor-policy") &&
          res.request().method() === "PUT",
      );
      await save.click();
      await expect((await response).ok()).toBe(true);
      await expect(save).toBeHidden();
      await page.reload();
      await expect(worktree).toHaveAttribute("aria-checked", "false");
      await expect(page.getByTestId("executor-policy-local")).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await worktree.click();
      const reversal = page.waitForResponse(
        (res) =>
          res.url().endsWith("/api/v1/instance/executor-policy") &&
          res.request().method() === "PUT",
      );
      await save.click();
      await expect((await reversal).ok()).toBe(true);
      await expect(save).toBeHidden();
      await page.reload();
      await expect(worktree).toHaveAttribute("aria-checked", "true");
      const shellPath = `${backend.baseUrl}/api/v1/host-shell/start`;
      const shell = await context.request.post(shellPath, { data: {} });
      expect(shell.ok()).toBe(true);
      const shellSession = await shell.json();
      expect(shellSession.session_id).toBeTruthy();
      const activation = page.waitForResponse(
        (res) =>
          res.url().endsWith("/api/v1/instance/executor-policy") &&
          res.request().method() === "PUT",
      );
      await page.getByTestId("executor-policy-local").click();
      await expect(worktree).toBeDisabled();
      await expect(worktree).toHaveAttribute("aria-checked", "false");
      await save.click();
      expect((await (await activation).json()).status).toBe("active");
      const stopped = await context.request.get(
        `${backend.baseUrl}/api/v1/agent-login/sessions/${shellSession.session_id}/status`,
      );
      expect(stopped.status()).toBe(404);
      await backend.restart(startup);
      await login(context, backend.baseUrl, GATING_ADMIN);
      await page.reload();
      await expect(page.getByTestId("executor-policy-local")).toHaveAttribute(
        "aria-checked",
        "false",
      );
      await expect(worktree).toBeDisabled();
      const denied = await context.request.post(shellPath, { data: {} });
      expect(denied.status()).toBe(403);
      expect((await denied.json()).error_code).toBe("host_execution_disabled");
    } finally {
      await context.close();
      await backend.restart();
    }
  });

  test("edits executor policy from Executors with authentication off", async ({
    backend,
    browser,
  }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "false",
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "single-user-executor-policy.db"),
      KANDEV_DISABLED_EXECUTOR_TYPES: "ssh",
    });
    const context = await browser.newContext({
      ...(phone ? devices["Pixel 5"] : devices["Desktop Chrome"]),
      baseURL: backend.frontendUrl,
    });
    try {
      const page = await context.newPage();
      await installFixturePlugin(page);
      const catalog = await context.request.get(`${backend.baseUrl}/api/v1/executors`);
      const { executors } = await catalog.json();
      const provider = executors.find(
        (item: { provider?: { plugin_id: string } }) => item.provider?.plugin_id === PLUGIN_ID,
      );
      expect(provider).toBeDefined();
      await page.goto("/settings/executors");
      const policyLink = page.getByTestId("executor-policy-link");
      await expect(policyLink).toHaveAccessibleName("Executor policy");
      await policyLink.click();
      await expect(page).toHaveURL(/\/settings\/executors\/executor-policy$/);
      await expect(page.getByTestId("executor-policy-ssh")).toBeDisabled();
      await expect(page.getByText("Disabled by deployment")).toBeVisible();
      const providerSwitch = page.getByTestId(`executor-policy-${provider.id}`);
      await expect(providerSwitch).toHaveAccessibleName(`Allow ${provider.name}`);
      const row = page.locator("[data-settings-row]").filter({ has: providerSwitch });
      const content = page.getByTestId("executor-policy-page");
      const rowBox = await row.boundingBox();
      const contentBox = await content.boundingBox();
      const card = row.locator('xpath=ancestor::*[@data-settings-group-card="true"]');
      const cardBox = await card.boundingBox();
      expect(rowBox!.x).toBeGreaterThanOrEqual(contentBox!.x);
      expect(rowBox!.x + rowBox!.width).toBeLessThanOrEqual(contentBox!.x + contentBox!.width + 1);
      expect(rowBox!.x).toBeGreaterThanOrEqual(cardBox!.x + 15);
      expect(rowBox!.x + rowBox!.width).toBeLessThanOrEqual(cardBox!.x + cardBox!.width - 15);
      const switchBox = await providerSwitch.boundingBox();
      expect(switchBox!.x).toBeGreaterThanOrEqual(rowBox!.x);
      expect(switchBox!.x + switchBox!.width).toBeLessThanOrEqual(rowBox!.x + rowBox!.width + 1);
      await expect(page.getByTestId("executor-policy-plugin_remote")).toHaveAttribute(
        "aria-checked",
        "true",
      );
      const allProviders = page.getByTestId("executor-policy-plugin_remote");
      await allProviders.click();
      await expect(providerSwitch).toBeDisabled();
      await expect(row).toContainText("Disabled because all plugin executors are disabled");
      await allProviders.click();
      await expect(providerSwitch).toBeEnabled();
      const worktree = page.getByTestId("executor-policy-worktree");
      await expect(
        page
          .locator("[data-settings-row]")
          .filter({ has: worktree })
          .locator("svg.tabler-icon-folders"),
      ).toBeVisible();
      const save = page
        .getByTestId("settings-floating-save")
        .getByRole("button", { name: "Save changes" });
      for (const checked of [true, false]) {
        await worktree.click();
        await providerSwitch.click();
        const saved = page.waitForResponse(
          (res) =>
            res.url().endsWith("/api/v1/instance/executor-policy") &&
            res.request().method() === "PUT",
        );
        await save.click();
        expect((await saved).ok()).toBe(true);
        await expect(save).toBeHidden();
        await page.reload();
        await expect(worktree).toHaveAttribute("aria-checked", String(!checked));
        await expect(providerSwitch).toHaveAttribute("aria-checked", String(!checked));
        await expect(page.getByTestId("executor-policy-plugin_remote")).toHaveAttribute(
          "aria-checked",
          "true",
        );
        await expect(page.getByTestId("executor-policy-ssh")).toBeDisabled();
      }
    } finally {
      await context.close();
      await backend.restart();
    }
  });
}
