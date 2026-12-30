import { createServer } from "node:http";
import { expect, test, type Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { waitForFiniteAnimations } from "../../helpers/pr-capture";
import { buildThemeRelease } from "./theme-package-fixture";

const id = "theme-study";
const tab = "/settings/plugins?tab=themes";
const appearance = "/settings/preferences/appearance";
const selection = "theme:theme-study/night";
const prepare = /\/api\/plugins\/themes\/prepare$/;
const commit = /\/api\/plugins\/themes\/commit$/;
const card = (page: Page) => page.getByTestId("marketplace-entry-theme-study");
const choice = (page: Page) => page.evaluate(() => localStorage.getItem("theme"));
const canvasColor = (page: Page) =>
  page.evaluate(() => document.documentElement.style.getPropertyValue("--background"));

async function fixture(api: ApiClient) {
  let release = buildThemeRelease(id, "1.0.0");
  const other = buildThemeRelease("paper-ink", "1.1.0");
  let corrupt = true;
  let url = "";
  const server = createServer((req, res) => {
    if (req.url === "/theme.tar.gz") {
      res.end(release.archive);
      return;
    }
    if (req.url === "/paper.tar.gz") {
      res.end(other.archive);
      return;
    }
    res.setHeader("Content-Type", "application/json");
    res.end(
      JSON.stringify({
        schema_version: 1,
        plugins: [
          {
            id,
            kind: "theme",
            name: "Monokai study",
            description: "A dark editor palette and a light paper variant.",
            version: release.version,
            author: "Kandev contributors",
            repo_url: "https://github.com/kdlbs/kandev",
            stars: 12,
            license: "MIT",
            categories: ["theme"],
            package_url: url + "/theme.tar.gz",
            package_sha256: corrupt ? "0".repeat(64) : release.digest,
          },
          {
            id: "paper-ink",
            kind: "theme",
            name: corrupt
              ? "Paper and ink for daylight reading and evening work sessions"
              : "Paper and ink",
            description: "A soft light palette for reading and a dark option for evenings.",
            version: other.version,
            author: "Studio",
            license: "MIT",
            repo_url: "https://github.com/kdlbs/kandev",
            categories: ["theme"],
            stars: 5,
            package_url: url + "/paper.tar.gz",
            package_sha256: other.digest,
          },
        ],
      }),
    );
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  url = `http://127.0.0.1:${(server.address() as { port: number }).port}`;
  let sourceId = "";
  const close = async () => {
    await api.rawRequest("DELETE", "/api/plugins/" + id).catch(() => undefined);
    if (sourceId)
      await api
        .rawRequest("DELETE", "/api/plugins/marketplace/sources/" + sourceId)
        .catch(() => undefined);
    await new Promise<void>((resolve) => server.close(() => resolve()));
  };
  try {
    const response = await api.rawRequest("POST", "/api/plugins/marketplace/sources", {
      name: "Studio",
      url: url + "/index.json",
    });
    expect(response.ok).toBe(true);
    const source = await response.json();
    sourceId = source.id ?? source.source?.id;
    return {
      close,
      async publish(version: string) {
        corrupt = false;
        if (release.version !== version) release = buildThemeRelease(id, version);
        expect((await api.rawRequest("POST", "/api/plugins/marketplace/refresh", {})).ok).toBe(
          true,
        );
        return { id, url: url + "/theme.tar.gz", version, digest: release.digest };
      },
    };
  } catch (error) {
    await close();
    throw error;
  }
}

async function shot(page: Page, name: string) {
  if (!process.env.CAPTURE_PR_ASSETS) return;
  await waitForFiniteAnimations(page.locator("body"));
  await page.screenshot({ path: test.info().outputPath(name + ".png") });
}

async function heldAction(page: Page, endpoint: RegExp, label: string, state: string) {
  const button = card(page).getByRole("button", { name: label, exact: true });
  await expect(button).toBeEnabled();
  const gate = Promise.withResolvers<void>();
  let count = 0;
  await page.route(endpoint, async (route) => {
    count++;
    await gate.promise;
    await route.continue();
  });
  const result = page.waitForResponse(endpoint);
  try {
    if (test.info().project.name === "mobile-chrome") {
      await button.tap({ position: { x: 3, y: 12 } });
    } else {
      await button.press("Enter");
    }
    await expect(button).toHaveAttribute("aria-busy", "true");
    await button.press("Enter");
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await shot(page, state);
  } finally {
    gate.resolve();
  }
  const response = await result;
  await page.unroute(endpoint);
  expect(count).toBe(1);
  expect(response.ok(), await response.text()).toBe(true);
  return response;
}

async function browse(page: Page) {
  await page.goto(tab);
  const install = card(page).getByRole("button", { name: "Install", exact: true });
  await expect(install).toBeEnabled();
  await expect(card(page)).toContainText("Studio");
  await expect(card(page)).toContainText("MIT");
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  if (test.info().project.name === "mobile-chrome")
    expect((await install.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await shot(page, "available");
  const input = page.getByTestId("marketplace-search");
  await input.focus();
  await input.press("Tab");
  await expect(page.getByTestId("marketplace-sort")).toBeFocused();
  await input.fill("no-such-theme-937");
  await expect(page.getByText("No themes match your search.")).toBeVisible();
  await input.clear();
  await expect(page.getByTestId("marketplace-entry-paper-ink")).toBeVisible();
  await input.fill("Monokai");
  await expect(page.getByTestId("marketplace-entry-paper-ink")).toHaveCount(0);
  const failed = page.waitForResponse(prepare);
  await install.click();
  expect((await failed).ok()).toBe(false);
  await expect(page.getByRole("alert").filter({ hasText: "Could not install" })).toBeVisible();
  await expect(input).toHaveValue("Monokai");
  await shot(page, "error");
}

async function apply(page: Page) {
  await page.goto(appearance);
  await page.locator("#theme").click();
  await expect(page.getByRole("option", { name: /Monokai study.*Paper/ })).toBeVisible();
  await page.getByRole("option", { name: /Monokai study.*Night/ }).click();
  await expect.poll(() => canvasColor(page)).toBe("#272822");
  await page.getByRole("button", { name: "Save changes", exact: true }).click();
  await expect.poll(() => choice(page)).toBe(selection);
  await page.reload();
  await expect(page.locator("#theme")).toContainText("Night");
  await shot(page, "appearance");
}

async function inventory(api: ApiClient) {
  const response = await api.rawRequest("GET", "/api/plugins/themes");
  expect(response.ok).toBe(true);
  const data = await response.json();
  return data.themes.filter((theme: { package_id: string }) => theme.package_id === id).length;
}

async function recover(page: Page, api: ApiClient) {
  await page.goto(appearance);
  await expect(
    page.getByRole("status").filter({ hasText: "Saved theme unavailable" }),
  ).toBeVisible();
  expect(await choice(page)).toBe(selection);
  await expect.poll(() => canvasColor(page)).toBe("");
  await shot(page, "fallback");
  await page.locator("#theme").click();
  await expect(page.getByRole("option", { name: /Monokai study/ })).toHaveCount(0);
  await page.goto(tab);
  // Lose the response after the server commits, then fail the first catalog read.
  const install = card(page).getByRole("button", { name: "Install", exact: true });
  await expect(install).toBeEnabled();
  const gate = Promise.withResolvers<void>();
  const reading = Promise.withResolvers<void>();
  let writes = 0;
  await page.route(commit, async (route) => {
    writes++;
    expect((await route.fetch()).ok()).toBe(true);
    await page.route(
      /\/api\/plugins\/marketplace\?/,
      async (read) => {
        reading.resolve();
        await gate.promise;
        await read.fulfill({ status: 503, json: { error: "Catalog unavailable" } });
      },
      { times: 1 },
    );
    await route.abort();
  });
  await install.press("Enter");
  try {
    await reading.promise;
    const action = card(page).getByRole("button");
    await expect(action).toBeDisabled();
    await expect(action).toBeFocused();
    await action.press("Enter");
  } finally {
    gate.resolve();
  }
  const retry = card(page).getByRole("button", { name: "Try again", exact: true });
  await expect(retry).toBeEnabled();
  await expect(retry).toBeFocused();
  await shot(page, "retry");
  await retry.press("Enter");
  const remove = card(page).getByRole("button", { name: "Remove", exact: true });
  await expect(remove).toBeEnabled();
  await expect(remove).toBeFocused();
  expect(await inventory(api)).toBe(2);
  await expect.poll(() => canvasColor(page)).toBe("#272822");
  expect(writes).toBe(1);
  await expect(card(page).getByRole("alert")).toHaveCount(0);
  await shot(page, "restored");
}

async function showMemberView(page: Page) {
  await page.evaluate(() => {
    const store = (
      window as unknown as { __KANDEV_E2E_STORE__: { setState: (state: unknown) => void } }
    ).__KANDEV_E2E_STORE__;
    store.setState({
      auth: {
        mode: "enabled",
        authenticated: true,
        user: {
          id: "reader",
          role: "member",
          display_name: "Reader",
          email: "reader@example.invalid",
          status: "active",
        },
      },
    });
  });
  await expect(card(page).getByText("Installed", { exact: true })).toBeVisible();
  await expect(page.getByTestId("theme-import-trigger")).toHaveCount(0);
  await expect(page.getByRole("button", { name: /^(Install|Remove)$/ })).toHaveCount(0);
  await shot(page, "read-only");
}

export async function themeJourney(page: Page, api: ApiClient, prCapture: PrAssetCapture) {
  test.setTimeout(120000);
  watchWs(page);
  const market = await fixture(api);
  try {
    await browse(page);
    const before = await choice(page);
    const release = await market.publish("1.0.0");
    const fresh = page.waitForResponse(
      (r) => r.url().includes("/api/plugins/marketplace?") && r.url().includes("kind=theme"),
    );
    await page.getByRole("button", { name: "Refresh", exact: true }).click();
    await fresh;
    const committed = waitForHttp(page, "POST", commit, { timeout: 45_000 });
    const prepared = await heldAction(page, prepare, "Install", "installing");
    expect(prepared.request().postDataJSON()).toEqual(release);
    const result = await committed;
    expect(result.request().postDataJSON()).toEqual({
      id: (await prepared.json()).id,
      create_only: true,
    });
    const installationID = (await result.json()).plugin.installation_id;
    expect(installationID).toBeTruthy();
    await expect(card(page).getByRole("button", { name: "Remove", exact: true })).toBeVisible();
    await expect(page.getByTestId("marketplace-search")).toHaveValue("Monokai");
    expect(await choice(page)).toBe(before);
    expect(await inventory(api)).toBe(2);
    await shot(page, "installed");
    await apply(page);
    await page.goto(tab);
    await expect(card(page).getByRole("button", { name: "Remove", exact: true })).toBeVisible();
    await expect(
      page
        .getByTestId("marketplace-entry-paper-ink")
        .getByRole("button", { name: "Install", exact: true }),
    ).toBeVisible();
    await prCapture.screenshot("themes", {
      caption: "Installed and available themes with Remove and Install actions",
    });
    await market.publish("2.0.0");
    await page.reload();
    await expect(card(page)).toContainText("Update available");
    await shot(page, "update-available");
    const deleted = await heldAction(page, /\/themes\/theme-study\?version=/, "Remove", "removing");
    expect(new URL(deleted.url()).searchParams.get("version")).toBe("1.0.0");
    expect(new URL(deleted.url()).searchParams.get("installation_id")).toBe(installationID);
    await expect(card(page).getByRole("button", { name: "Install", exact: true })).toBeVisible();
    expect(await inventory(api)).toBe(0);
    await recover(page, api);
    await showMemberView(page);
  } finally {
    await market.close();
  }
}
