import path from "node:path";
import { type Page, expect } from "@playwright/test";
import type { ApiClient } from "./api-client";

export const PLUGIN_ID = "kandev-plugin-e2e";
export const PACKAGE_PATH = path.resolve(
  __dirname,
  "../../../backend/.build/kandev-plugin-e2e-1.0.0.tar.gz",
);

export async function uninstallFixturePlugin(apiClient: ApiClient): Promise<void> {
  await apiClient.rawRequest("DELETE", `/api/plugins/${PLUGIN_ID}`).catch(() => undefined);
}

export async function installFixturePlugin(page: Page): Promise<void> {
  await installPluginArchive(page, PACKAGE_PATH, PLUGIN_ID);
}

export async function installPluginArchive(
  page: Page,
  packagePath: string,
  pluginId: string,
): Promise<void> {
  await page.goto("/settings/plugins");
  await uploadPluginArchive(page, packagePath, pluginId);
  // The install button leaves the pointer at the bottom of a phone screen, where
  // a resting mouse would close submenus of bottom sheets opened later.
  await page.mouse.move(0, 0);
}

export async function uploadPluginArchive(
  page: Page,
  packagePath: string,
  pluginId: string,
): Promise<void> {
  await page.getByTestId("install-plugin-trigger").click();
  await expect(page.getByTestId("install-plugin-dialog")).toBeVisible();
  await page.getByTestId("install-plugin-tab-upload").click();
  await page.getByTestId("install-plugin-file-input").setInputFiles(packagePath);
  await page.getByTestId("install-plugin-upload-submit").click();
  // The plugin row is inserted before the UI bundle finishes loading. The
  // controlled dialog closes only after loadPlugins resolves, so use that
  // transition as the fixture's readiness boundary before navigating to a
  // surface that consumes the plugin's registrations.
  await expect(page.getByTestId("install-plugin-dialog")).toBeHidden({ timeout: 30_000 });
  const row = page.getByTestId(`plugin-row-${pluginId}`);
  await expect(row).toBeVisible({ timeout: 30_000 });
  await expect(row.getByText("Active", { exact: true })).toBeVisible({ timeout: 30_000 });
}
