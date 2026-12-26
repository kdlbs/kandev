import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdirSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { stripTypeScriptTypes } from "node:module";
import type { Locator, Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { installPluginArchive, PACKAGE_PATH } from "../../helpers/plugin-fixture";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { PrAssetCapture } from "../../helpers/pr-asset-capture";
import type { ApiClient } from "../../helpers/api-client";

const external = process.env.KANDEV_UI_KIT_ARCHIVE;
const id = external === undefined ? "ui-kit-gallery" : "ui-kit-reports";
const prefix = external === undefined ? "sample" : "report";
const preview = "Preview";

function galleryArchive() {
  const dir = test.info().outputPath("stage");
  const source = resolve(__dirname, "../../fixtures/plugins/ui-kit");
  mkdirSync(join(dir, "ui"), { recursive: true });
  const binary = execFileSync("tar", ["-tzf", PACKAGE_PATH], { encoding: "utf8" })
    .split("\n")
    .find((file) => file.startsWith("server/plugin-"));
  if (!binary) throw new Error("Missing fixture executable");
  execFileSync("tar", ["-xzf", PACKAGE_PATH, "-C", dir, binary]);
  const manifest = readFileSync(join(source, "manifest.yaml"), "utf8")
    .split("\n")
    .filter((line) => !line.includes("server/plugin-") || line.endsWith(binary));
  writeFileSync(join(dir, "manifest.yaml"), manifest.join("\n"));
  writeFileSync(
    join(dir, "ui/bundle.js"),
    stripTypeScriptTypes(readFileSync(join(source, "gallery.ts"), "utf8")),
  );
  const files = [
    "manifest.yaml",
    "ui/bundle.js",
    ...readdirSync(join(dir, "server")).map((name) => "server/" + name),
  ];
  const lines = files.map(
    (file) =>
      createHash("sha256")
        .update(readFileSync(join(dir, file)))
        .digest("hex") +
      "  " +
      file,
  );
  writeFileSync(join(dir, "checksums.txt"), lines.join("\n") + "\n");
  const archive = test.info().outputPath("gallery.tar.gz");
  execFileSync("tar", ["-czf", archive, "-C", dir, ...files, "checksums.txt"]);
  return archive;
}

async function capture(page: Page, name: string) {
  if (name === "dark-menu") {
    const assets = new PrAssetCapture(page, test.info().file);
    await assets.screenshot("preview", { caption: "Plugin gallery preview menu" });
    assets.flush();
  }
  await page.screenshot({ path: test.info().outputPath(name + ".png"), animations: "disabled" });
}

async function target(locator: Locator) {
  await expect(locator).toBeInViewport({ ratio: 1 });
  await waitForFiniteAnimations(locator.page().locator("body"));
  const box = await locator.boundingBox();
  expect(box!.height).toBeGreaterThanOrEqual(44);
  expect(box!.width).toBeGreaterThanOrEqual(44);
}

async function theme(page: Page, dark: boolean) {
  if ((await page.locator("html").evaluate((el) => el.classList.contains("dark"))) === dark) return;
  await page.keyboard.press("ControlOrMeta+k");
  await page
    .getByRole("option", { name: dark ? "Switch to Dark Mode" : "Switch to Light Mode" })
    .click();
  await expect(page.locator("html")).toHaveClass(dark ? /\bdark\b/ : /\blight\b/);
}

async function tapEdge(button: Locator, bottom: boolean) {
  await button.scrollIntoViewIfNeeded();
  await target(button);
  const box = (await button.boundingBox())!;
  // The phone action includes transparent borders outside the padding box.
  await button.page().touchscreen.tap(box.x + box.width / 2, box.y + (bottom ? box.height - 2 : 2));
}

async function inspectPhone(page: Page, button: Locator) {
  const size = page.viewportSize()!;
  await tapEdge(button, false);
  const menu = page.getByRole("menu", { name: preview });
  await expect(menu).toBeInViewport({ ratio: 1 });
  await expect(menu.getByRole("menuitem", { name: "Save" })).toHaveAttribute(
    "aria-disabled",
    "true",
  );
  await target(menu.getByRole("menuitem", { name: "Loading" }));
  await capture(page, "dark-menu");
  await page.setViewportSize({ width: size.height, height: size.width });
  await expect(menu).toBeInViewport({ ratio: 1 });
  await target(menu.getByRole("menuitem", { name: "Preview failed" }));
  await capture(page, "rotated");
  await page.setViewportSize(size);
  await page.keyboard.press("Escape");
  await expect(menu).toBeHidden();
  const last = page.getByText(prefix + "-48.ts", { exact: true });
  await last.scrollIntoViewIfNeeded();
  await expect(last).toBeInViewport();
  await capture(page, "scrolled");
  await tapEdge(button, true);
  await expect(menu).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(menu).toBeHidden();
}

async function clickAway(page: Page, button: Locator) {
  // Give either installed plugin a neighboring field without changing its bundle.
  await button.evaluate((trigger) => trigger.after(document.createElement("input")));
  const field = page.locator("section > button + input");
  await button.click();
  const menu = page.getByRole("menu", { name: preview });
  await expect(menu).toBeVisible();
  await field.click();
  await expect(menu).not.toBeAttached();
  await expect(field).toBeFocused();
  await page.keyboard.type("abc");
  await expect(field).toHaveValue("abc");
  await field.evaluate((input) => input.remove());
}

async function inspectDesktop(page: Page, button: Locator) {
  const size = page.viewportSize()!;
  for (const width of [639, 640, 767, 768]) {
    await page.setViewportSize({ width, height: 800 });
    await expect.poll(async () => (await button.boundingBox())!.height).toBe(width < 768 ? 44 : 28);
    if (width === 639) await capture(page, "narrow-fine");
  }
  await page.setViewportSize(size);
  await clickAway(page, button);
  await button.focus();
  await page.keyboard.press("Shift+Tab");
  await page.keyboard.press("Tab");
  await expect(button).toBeFocused();
  await button.press("Enter");
  await expect(page.getByRole("menuitem", { name: "Results", exact: true })).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await expect(page.getByRole("menuitem", { name: "Loading" })).toBeFocused();
  await capture(page, "dark-menu");
  await page.keyboard.press("Escape");
  await expect(button).toBeFocused();
}

// Simulate older and misconfigured consumers on a fresh page without changing host code.
async function guardStates(page: Page) {
  for (const mode of ["disabled", "unavailable"]) {
    await page.route(
      "**/api/plugins/ui-kit-gallery/bundle*",
      async (route) => {
        const response = await route.fetch();
        const source = await response.text();
        const adapter =
          mode === "disabled"
            ? "(props) => host.jsx(host.ui.ActionMenu, { ...props, items: [] })"
            : "undefined";
        const body =
          source +
          `
        const initialize = gallery.initialize;
        gallery.initialize = (registry, host) => initialize(registry, {
          ...host, ui: { ...host.ui, ActionMenu: ${adapter} }
        });
      `;
        await route.fulfill({ response, body });
      },
      { times: 1 },
    );
    await page.reload();
    if (mode === "disabled")
      await expect(page.getByRole("button", { name: preview, exact: true })).toBeDisabled();
    else await expect(page.getByText("Menu unavailable")).toBeVisible();
    await expect(page.getByText("sample-1.ts", { exact: true })).toBeVisible();
    await capture(page, mode);
  }
  await page.reload();
}

async function previews(page: Page, phone: boolean, button: Locator) {
  await expect(page.getByText(prefix + "-1.ts", { exact: true })).toBeVisible();
  await capture(page, "dismissed");
  for (const [choice, result, file] of [
    ["Loading", "Loading", "loading"],
    ["No results", "No results", "empty"],
    ["Preview failed", "Preview failed", "error"],
    ["Retry", "Results", "recovered"],
  ] as const) {
    const item = page.getByRole("menuitem", { name: choice, exact: true });
    if (phone) {
      await button.tap();
      await target(item);
      await item.tap();
    } else {
      await button.press("Enter");
      await item.press("Enter");
      await expect(button).toBeFocused();
    }
    await expect(page.getByRole("menu")).toBeHidden();
    await expect(
      page.locator('section > [role="status"]').filter({ hasText: result }),
    ).toBeVisible();
    await capture(page, file);
  }
  await expect(page.getByText(prefix + "-1.ts", { exact: true })).toBeVisible();
  await page
    .context()
    .addCookies([
      { name: "kandev_locale", value: "pt-pt", url: page.url().split("/plugins/")[0] + "/" },
    ]);
  await page.reload();
  await page.getByRole("button", { name: "Pré-visualizar" }).click();
  await expect(page.getByRole("menuitem", { name: "Resultados", exact: true })).toBeVisible();
  await capture(page, "translated-menu");
  await page.keyboard.press("Escape");
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true,
  );
}

export async function journey(page: Page, client: ApiClient, phone: boolean) {
  test.setTimeout(120000);
  const nav = page.getByTestId((phone ? "mobile-" : "") + "plugin-nav-item-" + id);
  await page.goto("/");
  if (phone) await page.getByTestId("app-nav-trigger").click();
  else await expect(page.getByTestId("app-sidebar")).toBeVisible();
  await expect(nav).toHaveCount(0);
  await capture(page, "native");
  try {
    await installPluginArchive(page, external ?? galleryArchive(), id);
    await page.goto("/");
    if (phone) await page.getByTestId("app-nav-trigger").click();
    await nav.click();
    await expect(page).toHaveURL(new RegExp("/plugins/" + id + "$"));
    const button = page.getByRole("button", { name: preview, exact: true });
    await expect(button).toBeVisible();
    if (external === undefined) await guardStates(page);
    await theme(page, false);
    await capture(page, "light-results");
    await theme(page, true);
    if (phone) await inspectPhone(page, button);
    else await inspectDesktop(page, button);
    await previews(page, phone, button);
  } finally {
    const removed = await client.rawRequest("DELETE", "/api/plugins/" + id);
    expect(removed.ok || removed.status === 404).toBe(true);
  }
  await page.goto("/");
  if (phone) await page.getByTestId("app-nav-trigger").click();
  else await expect(page.getByTestId("app-sidebar")).toBeVisible();
  await expect(nav).toHaveCount(0);
  await capture(page, "removed");
}
