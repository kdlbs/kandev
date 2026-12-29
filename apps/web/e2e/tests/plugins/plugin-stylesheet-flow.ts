import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import type { Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import {
  installPluginArchive,
  PACKAGE_PATH,
  PLUGIN_ID,
  uninstallFixturePlugin,
  uploadPluginArchive,
} from "../../helpers/plugin-fixture";

const stylesheet = "ui/upgrade.css";

function packageWithStyle(dir: string, version: string, letterSpacing: string) {
  const stage = path.join(dir, version);
  fs.mkdirSync(stage);
  execFileSync("tar", ["-xzf", PACKAGE_PATH, "-C", stage]);
  const manifest = path.join(stage, "manifest.yaml");
  fs.writeFileSync(
    manifest,
    fs
      .readFileSync(manifest, "utf8")
      .replace(/^version:.*$/m, `version: "${version}"`)
      .replace(
        /^( +)bundle:.*$/m,
        (bundle, indent: string) => `${bundle}\n${indent}styles: ["/${stylesheet}"]`,
      ),
  );
  fs.writeFileSync(
    path.join(stage, stylesheet),
    `[data-testid="fixture-admin-settings"] h3 { letter-spacing: ${letterSpacing}; }\n`,
  );
  const checksums = path.join(stage, "checksums.txt");
  const existing = fs.readFileSync(checksums, "utf8").trimEnd().split("\n");
  const updated = ["manifest.yaml", stylesheet].map((file) => {
    const hash = createHash("sha256")
      .update(fs.readFileSync(path.join(stage, file)))
      .digest("hex");
    return `${hash}  ${file}`;
  });
  fs.writeFileSync(
    checksums,
    [...existing.filter((line) => !line.endsWith("  manifest.yaml")), ...updated].join("\n") + "\n",
  );
  const archive = path.join(dir, `${PLUGIN_ID}-${version}.tar.gz`);
  execFileSync("tar", ["-czf", archive, "-C", stage, "."]);
  return archive;
}

export async function exerciseStylesheetUpgrade(page: Page, api: ApiClient) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-plugin-styles-"));
  const link = page.locator(`link[data-plugin-id="${PLUGIN_ID}"]`);
  const heading = page.getByTestId("fixture-admin-settings").getByRole("heading");
  async function expectRelease(version: string, letterSpacing: string) {
    await expect(link).toHaveCount(1);
    const url = new URL((await link.getAttribute("href"))!, page.url());
    expect(url.pathname).toBe(`/api/plugins/${PLUGIN_ID}/ui/${stylesheet}`);
    expect(url.search).toBe(`?v=${version}`);
    await expect(heading).toBeVisible();
    await expect(heading).toHaveCSS("letter-spacing", letterSpacing);
  }

  try {
    await installPluginArchive(page, packageWithStyle(dir, "1.0.0", "1px"), PLUGIN_ID);
    const settings = page.getByTestId(`plugin-settings-link-${PLUGIN_ID}`);
    await settings.click();
    await expectRelease("1.0.0", "1px");

    await page.goBack();
    await page.locator("html").evaluate((root) => {
      root.dataset.stylesheetUpgrade = "same-document";
    });
    await uploadPluginArchive(page, packageWithStyle(dir, "2.0.0", "2px"), PLUGIN_ID);
    await settings.click();
    await expect(page.locator("html")).toHaveAttribute("data-stylesheet-upgrade", "same-document");
    await expectRelease("2.0.0", "2px");
    await page.screenshot({ path: test.info().outputPath("style-after-upgrade.png") });
    await page.reload();
    await expectRelease("2.0.0", "2px");
    await page.screenshot({ path: test.info().outputPath("style-after-reload.png") });
  } finally {
    await uninstallFixturePlugin(api);
    fs.rmSync(dir, { recursive: true, force: true });
  }
}
