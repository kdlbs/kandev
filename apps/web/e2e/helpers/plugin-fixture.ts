import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdirSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import path from "node:path";
import { type Page, expect } from "@playwright/test";
import type { ApiClient } from "./api-client";

export const PLUGIN_ID = "kandev-plugin-e2e";
export const PACKAGE_PATH = path.resolve(
  __dirname,
  "../../../backend/.build/kandev-plugin-e2e-1.0.0.tar.gz",
);

export function managedFixtureArchive(outputDir: string, version: "0.1.0" | "0.1.1"): string {
  const stage = path.join(outputDir, version);
  const output = path.join(outputDir, `${PLUGIN_ID}-${version}.tar.gz`);
  mkdirSync(stage, { recursive: true });
  execFileSync("tar", ["-xzf", PACKAGE_PATH, "-C", stage]);
  const manifest = path.join(stage, "manifest.yaml");
  const original = readFileSync(manifest, "utf8");
  const updated = original.replace(/^version: .+$/m, `version: "${version}"`);
  if (updated === original) throw new Error("Missing fixture manifest version");
  writeFileSync(manifest, updated);
  const files = readdirSync(stage, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile() && entry.name !== "checksums.txt")
    .map((entry) => path.relative(stage, path.join(entry.parentPath, entry.name)))
    .sort();
  const checksums = files.map((name) => {
    const digest = createHash("sha256")
      .update(readFileSync(path.join(stage, name)))
      .digest("hex");
    return `${digest}  ${name}\n`;
  });
  writeFileSync(path.join(stage, "checksums.txt"), checksums.join(""));
  execFileSync(
    "tar",
    [
      "--mtime=@0",
      "--owner=0",
      "--group=0",
      "--numeric-owner",
      "-czf",
      output,
      ...files,
      "checksums.txt",
    ],
    { cwd: stage },
  );
  return output;
}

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
