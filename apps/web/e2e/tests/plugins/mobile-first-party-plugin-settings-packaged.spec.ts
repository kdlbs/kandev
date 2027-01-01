import path from "node:path";
import type { Locator, Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { installPluginArchive } from "../../helpers/plugin-fixture";

async function openPackagedPlugin(page: Page, id: string, envName: string): Promise<Locator> {
  const packagePath = process.env[envName]?.trim();
  test.skip(!packagePath, `requires a local package in ${envName}`);
  if (!packagePath) throw new Error(`Missing ${envName}`);
  await installPluginArchive(page, path.resolve(packagePath), id);
  await page.goto(`/settings/plugins/${id}`);
  return page.getByTestId(`plugin-detail-${id}`);
}

async function expectTouchTarget(locator: Locator): Promise<void> {
  await expect(locator).toBeVisible();
  expect((await locator.boundingBox())?.height).toBeGreaterThanOrEqual(44);
}

async function expectNoOverflow(page: Page): Promise<void> {
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
    ),
  ).toBe(true);
}

test("packaged Bitbucket opens its workspace connection directly", async ({
  testPage,
  seedData,
}) => {
  test.setTimeout(120_000);
  const detail = await openPackagedPlugin(
    testPage,
    "kandev-plugin-bitbucket",
    "KANDEV_E2E_BITBUCKET_PACKAGE",
  );
  const connection = detail.getByRole("link", { name: "Open workspace connection" });
  await expectTouchTarget(connection);
  await expectNoOverflow(testPage);
  await connection.tap();
  await expect(testPage).toHaveURL(
    new RegExp(`/settings/workspaces/${seedData.workspaceId}/integrations/bitbucket$`),
  );
  await expect(testPage.getByRole("heading", { name: "Bitbucket", exact: true })).toBeVisible();
});

test("packaged Slack leads with credentials and keeps fallback fields in Advanced", async ({
  testPage,
}) => {
  test.setTimeout(120_000);
  const id = "kandev-plugin-slack";
  let browserMode = false;
  await testPage.route("**/api/v1/utility/agents", (route) =>
    route.fulfill({
      json: { agents: [{ id: "example-triage", name: "Example triage agent", enabled: true }] },
    }),
  );
  await testPage.route(`**/api/plugins/${id}/webhooks/status`, (route) =>
    route.fulfill({
      json: browserMode
        ? { configured: true, ok: true, mode: "session", realtime: false, triaged: 0, recent: [] }
        : { configured: false, ok: false, mode: "", triaged: 0, recent: [] },
    }),
  );
  await testPage.route(`**/api/plugins/${id}/webhooks/test`, (route) =>
    route.fulfill({ json: { ok: true, teamName: "Example workspace" } }),
  );
  const detail = await openPackagedPlugin(testPage, id, "KANDEV_E2E_SLACK_PACKAGE");
  await expect(detail.getByRole("link", { name: "Slack setup guide" })).toBeVisible();
  await expect(detail.getByLabel("App-level token", { exact: true })).toBeVisible();
  await expect(detail.getByLabel("Bot token", { exact: true })).toBeVisible();
  const testAuth = detail.getByRole("button", { name: "Test authentication" });
  await expect(testAuth).toHaveCount(0);
  await expect(detail.getByRole("button", { name: "Scan now" })).toHaveCount(0);
  const advanced = detail.getByTestId("plugin-config-advanced").locator("summary");
  await expectTouchTarget(advanced);
  await detail.getByTestId("plugin-config-field-utility_agent").getByRole("combobox").tap();
  await testPage.getByRole("option", { name: "Example triage agent" }).tap();
  const prefix = detail.getByTestId("plugin-config-field-command_prefix").locator("input");
  await expect(prefix).toBeHidden();
  await advanced.tap();
  await prefix.fill("!example");
  const saved = waitForHttp(testPage, "PATCH", new RegExp(`/api/plugins/${id}$`), {
    predicate: (response) => response.ok(),
  });
  await testPage
    .getByTestId("settings-floating-save")
    .getByRole("button", { name: "Save changes" })
    .tap();
  await saved;

  browserMode = true;
  await testPage.reload();
  await expectTouchTarget(testAuth);
  await expectTouchTarget(detail.getByRole("button", { name: "Scan now" }));
  const tested = waitForHttp(testPage, "POST", new RegExp(`/api/plugins/${id}/webhooks/test$`));
  await testAuth.tap();
  await tested;
  await advanced.tap();
  await expect(prefix).toHaveValue("!example");
  await expectNoOverflow(testPage);
});

test("packaged Provider Usage scans when empty and refreshes populated usage", async ({
  testPage,
}) => {
  test.setTimeout(120_000);
  const id = "kandev-provider-usage";
  let providers: Array<{ provider: string; via: string }> = [];
  await testPage.route(`**/api/plugins/${id}/webhooks/discovery`, (route) =>
    route.fulfill({ json: { detected_providers: providers } }),
  );
  await testPage.route(`**/api/plugins/${id}/webhooks/providers*`, (route) =>
    route.fulfill({ json: { providers: [], unavailable: [] } }),
  );
  const detail = await openPackagedPlugin(testPage, id, "KANDEV_E2E_PROVIDER_USAGE_PACKAGE");
  await expect(detail.getByText(/^No providers detected/)).toBeVisible();
  const rescan = detail.getByRole("button", { name: "Rescan providers" });
  const refresh = detail.getByRole("button", { name: "Refresh usage", exact: true });
  await expectTouchTarget(rescan);
  await expect(rescan).toHaveAttribute("data-variant", "default");
  await expect(refresh).toHaveCount(0);

  providers = [{ provider: "codex", via: "cli" }];
  const discovered = waitForHttp(
    testPage,
    "GET",
    new RegExp(`/api/plugins/${id}/webhooks/discovery$`),
  );
  await rescan.tap();
  await discovered;
  await expectTouchTarget(refresh);
  await expect(refresh).toHaveAttribute("data-variant", "default");
  const refreshed = waitForHttp(
    testPage,
    "GET",
    new RegExp(`/api/plugins/${id}/webhooks/providers$`),
    {
      predicate: (response) => new URL(response.url()).searchParams.get("refresh") === "1",
    },
  );
  await refresh.tap();
  await refreshed;
  await expectNoOverflow(testPage);
});

test("packaged GitHub Status exposes one touch notification switch", async ({ testPage }) => {
  test.setTimeout(120_000);
  const id = "kandev-plugin-github-status";
  const detail = await openPackagedPlugin(testPage, id, "KANDEV_E2E_GITHUB_STATUS_PACKAGE");
  const control = detail.getByRole("switch", { name: "Notify on status changes" });
  await expect(control).toBeChecked();
  const target = detail.locator('[data-settings-touch-target="true"]');
  await expectTouchTarget(target);
  const saved = waitForHttp(testPage, "POST", new RegExp(`/api/plugins/${id}/webhooks/settings$`), {
    predicate: (response) => response.ok(),
  });
  await target.tap();
  await saved;
  await expect(control).not.toBeChecked();
  await testPage.reload();
  await expect(control).not.toBeChecked();
  await expectNoOverflow(testPage);
});

test("packaged Session Cost puts thresholds first and saves from Advanced", async ({
  testPage,
}) => {
  test.setTimeout(120_000);
  const id = "kandev-session-cost";
  const detail = await openPackagedPlugin(testPage, id, "KANDEV_E2E_SESSION_COST_PACKAGE");
  const fields = detail.locator('[data-testid^="plugin-config-field-"]:visible');
  await expect(fields).toHaveCount(2);
  await expect(fields.nth(0)).toHaveAttribute("data-testid", "plugin-config-field-warn_threshold");
  await expect(fields.nth(1)).toHaveAttribute("data-testid", "plugin-config-field-high_threshold");
  const advanced = detail.getByTestId("plugin-config-advanced").locator("summary");
  await expectTouchTarget(advanced);
  await advanced.tap();
  const command = detail.getByLabel("tokscale command");
  await command.fill("tokscale");
  const saved = waitForHttp(testPage, "PATCH", new RegExp(`/api/plugins/${id}$`), {
    predicate: (response) => response.ok(),
  });
  await testPage
    .getByTestId("settings-floating-save")
    .getByRole("button", { name: "Save changes" })
    .tap();
  await saved;
  await testPage.reload();
  await expect(command).toBeHidden();
  await advanced.tap();
  await expect(command).toHaveValue("tokscale");
  await expectNoOverflow(testPage);
});
