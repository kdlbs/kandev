import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import type { Page } from "@playwright/test";
import { expect, test } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import {
  openInstallDialog,
  PACKAGE_PATH,
  PLUGIN_ID,
  uninstallPluginFixture,
  uploadPackage,
} from "../tests/plugins/plugin-test-helpers";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";

const repository = "kdlbs/kandev-plugin-template";
const nextVersion = "1.1.0";

function buildPluginUpdate(dir: string) {
  mkdirSync(dir, { recursive: true });
  execFileSync("tar", ["-xzf", PACKAGE_PATH, "-C", dir]);
  const manifest = join(dir, "manifest.yaml");
  const original = readFileSync(manifest, "utf8");
  const updated = original.replace(/^version: (?:"1\.0\.0"|1\.0\.0)$/m, `version: ${nextVersion}`);
  expect(updated).not.toBe(original);
  writeFileSync(manifest, updated);
  const digest = createHash("sha256").update(readFileSync(manifest)).digest("hex");
  const checksums = join(dir, "checksums.txt");
  writeFileSync(
    checksums,
    readFileSync(checksums, "utf8").replace(/^[a-f0-9]{64}(?= {2}manifest\.yaml$)/m, digest),
  );
  const archive = join(dir, `${PLUGIN_ID}-${nextVersion}.tar.gz`);
  execFileSync("tar", [
    "-czf",
    archive,
    "-C",
    dir,
    "manifest.yaml",
    "server",
    "ui",
    "checksums.txt",
  ]);
  return archive;
}

function composeFixtureReleases(dir: string) {
  mkdirSync(join(dir, ".changelog"), { recursive: true });
  const git = (...args: string[]) => execFileSync("git", args, { cwd: dir, stdio: "pipe" });
  git("init", "-b", "main");
  git("config", "user.name", "Fixture Author");
  git("config", "user.email", "fixture@example.com");
  git("commit", "--allow-empty", "-m", "chore: initial");
  const release = (pr: number, version: string, category: string, summary: string) => {
    writeFileSync(
      join(dir, ".changelog", `pr-${pr}.json`),
      JSON.stringify({ schemaVersion: 2, summary, category }),
    );
    git("add", ".");
    git("commit", "-m", `feat: fixture (#${pr})`);
    git("tag", `v${version}`);
  };
  release(9, "1.0.0", "warning", "Large previews may take longer.");
  release(10, nextVersion, "breaking", "Open Settings to migrate saved diagrams.");
  const root = resolve(__dirname, "../../../..");
  const result = execFileSync(
    process.execPath,
    [
      join(root, "scripts/release/pr-changelog.mjs"),
      "plugin",
      PLUGIN_ID,
      repository,
      `v${nextVersion}`,
    ],
    { cwd: dir, encoding: "utf8" },
  );
  return JSON.parse(result).releases;
}

async function checkWhatsNew(page: Page, apiClient: ApiClient) {
  const prefix = "host-changelog-";
  const selector = `[data-testid^="${prefix}"]`;
  const releaseCards = page.locator(selector);
  await page.goto("/settings/changelog?product=%40host");
  await expect(releaseCards.nth(3)).toBeVisible();
  const [newest, middle, oldest, previous] = await releaseCards.evaluateAll(
    (cards, idPrefix) =>
      cards.slice(0, 4).map((card) => card.getAttribute("data-testid")?.slice(idPrefix.length)),
    prefix,
  );
  expect(previous).toBeTruthy();
  if (!previous) throw new Error("Missing the test account's previous release");
  const shipped = [newest, middle, oldest];
  await apiClient.saveUserSettings({ release_notes_last_seen_version: previous });
  await page.goto("/");

  const openWhatsNew = async () => {
    await page.getByTestId("sidebar-footer-more-button").click();
    await page.getByTestId("sidebar-release-notes-button").click();
  };
  await openWhatsNew();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByText("Open Settings to migrate saved diagrams.")).toBeVisible();
  const releases = dialog.locator(selector);
  await expect(releases).toHaveCount(3);
  for (const [index, version] of shipped.entries()) {
    await expect(releases.nth(index)).toHaveAttribute("data-testid", `host-changelog-${version}`);
  }
  await expect(dialog.getByTestId(`host-changelog-${previous}`)).toHaveCount(0);

  const releasePicker = dialog.getByLabel("Kandev release");
  await releasePicker.focus();
  await releasePicker.selectOption(previous);
  await expect(releasePicker).toBeFocused();
  await expect(releases).toHaveCount(1);
  const older = dialog.getByTestId(`host-changelog-${previous}`);
  await expect(older.getByRole("link", { name: "View on GitHub" })).toHaveAttribute(
    "href",
    `https://github.com/kdlbs/kandev/releases/tag/v${previous}`,
  );
  await older.getByRole("button", { name: "View commits" }).click();
  await expect(older.getByRole("button", { name: "View entries" })).toBeVisible();
  await releasePicker.selectOption("");
  await expect(releases).toHaveCount(3);

  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await openWhatsNew();
  await expect(releases).toHaveCount(1);
  await expect(dialog.getByTestId(`host-changelog-${shipped[0]}`)).toBeVisible();
}

export function testPluginChangelog() {
  test("browses independent plugin releases before and after a real package update", async ({
    testPage,
    apiClient,
    isMobile,
  }, info) => {
    test.setTimeout(120_000);
    const releases = composeFixtureReleases(info.outputPath("plugin-repository"));
    const upgrade = buildPluginUpdate(info.outputPath("upgrade"));
    let installed = "1.0.0";
    await testPage.route("**/api/plugins/marketplace", (route) =>
      route.fulfill({
        json: {
          plugins: [
            {
              id: PLUGIN_ID,
              version: nextVersion,
              changelog: releases,
              installed_version: installed,
              install_state: installed === nextVersion ? "installed" : "update_available",
            },
            {
              id: "uninstalled-plugin",
              version: nextVersion,
              install_state: "available",
              changelog: releases,
            },
          ],
          sources: [{ id: "fixture", enabled: true, healthy: true }],
        },
      }),
    );
    try {
      await openInstallDialog(testPage);
      await uploadPackage(testPage, PACKAGE_PATH);
      await expect(testPage.getByTestId(`plugin-row-${PLUGIN_ID}`)).toBeVisible();

      if (!isMobile) await checkWhatsNew(testPage, apiClient);

      await testPage.goto("/settings/changelog");
      await testPage.getByTestId("changelog-page-2").press("Enter");
      await expect(testPage).toHaveURL(/[?&]page=2/);
      const filter = testPage.getByLabel("Product");
      await expect(filter.locator(`[value="${PLUGIN_ID}"]`)).toBeAttached();
      await expect(testPage.locator('[data-testid^="host-changelog-"]').first()).toBeVisible();
      await filter.selectOption(PLUGIN_ID);
      const entry = testPage.getByTestId(`plugin-changelog-${PLUGIN_ID}-${nextVersion}`);
      await expect(entry.getByText("Installed v1.0.0")).toBeVisible();
      await expect(entry.getByText("Available v1.1.0")).toBeVisible();
      await expect(entry.getByText("Breaking change", { exact: true })).toBeVisible();
      await expect(entry.getByText("Open Settings to migrate saved diagrams.")).toBeVisible();
      await expect(entry.getByRole("link", { name: "View on GitHub" })).toHaveAttribute(
        "href",
        `https://github.com/${repository}/releases/tag/v1.1.0`,
      );
      await expect(entry.getByRole("link", { name: "PR #10" })).toHaveAttribute(
        "href",
        `https://github.com/${repository}/pull/10`,
      );
      await expect(testPage.getByText("Warning", { exact: true })).toBeVisible();
      await expect(testPage.locator('[data-testid^="host-changelog-"]')).toHaveCount(0);
      await expect(filter.locator('[value="uninstalled-plugin"]')).toHaveCount(0);
      if (isMobile) await assertNoDocumentHorizontalOverflow(testPage, "phone changelog timeline");

      await openInstallDialog(testPage);
      const upload = testPage.waitForResponse(
        (response) =>
          response.request().method() === "POST" && response.url().includes("/api/plugins/install"),
      );
      await uploadPackage(testPage, upgrade);
      const response = await upload;
      expect(response.ok(), await response.text()).toBe(true);
      installed = nextVersion;
      await testPage.goto(`/settings/changelog?product=${PLUGIN_ID}`);
      await expect(entry.getByText("Installed v1.1.0")).toBeVisible();
      await expect(entry.getByText("Available v1.1.0")).toHaveCount(0);
      await expect(entry.getByText("Open Settings to migrate saved diagrams.")).toBeVisible();
    } finally {
      await uninstallPluginFixture(apiClient);
    }
  });
}
