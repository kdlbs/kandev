import type { Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import {
  installFixturePlugin,
  PLUGIN_ID,
  uninstallFixturePlugin,
} from "../../helpers/plugin-fixture";

const SETTINGS_ROUTE_CHUNK_PATH = /^\/assets\/settings-routes-[A-Za-z0-9_-]+\.js$/;
const PLUGIN_LIST_PATH = /^\/api\/plugins$/;

/**
 * The plugin detail page renders after the lazily loaded Settings route chunk
 * and the plugin list have both been fetched. Both reads are armed before
 * `navigate` starts, so the assertions that follow only budget for the render.
 */
async function openPluginDetail(page: Page, navigate: () => Promise<unknown>) {
  await Promise.all([
    waitForHttp(page, "GET", SETTINGS_ROUTE_CHUNK_PATH),
    waitForHttp(page, "GET", PLUGIN_LIST_PATH),
    navigate(),
  ]);
}

// @covers AC-PLUGINS-REPOSITORY-TASK-CREATION-002.2, AC-PLUGINS-REPOSITORY-TASK-CREATION-002.3, AC-PLUGINS-REPOSITORY-TASK-CREATION-002.4, AC-PLUGINS-REPOSITORY-TASK-CREATION-002.6
test("plugin insecure HTTP opt-in gates HTTP repository registration", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const repositoryURL = "http://forge-fixture.internal:3000/team/http-repo";
  try {
    await installFixturePlugin(testPage);
    await openPluginDetail(testPage, () => testPage.goto(`/settings/plugins/${PLUGIN_ID}`));

    const toggle = testPage.getByTestId("plugin-allow-insecure-http");
    const warning = testPage.getByTestId("plugin-insecure-http-warning");
    await expect(testPage.getByTestId("plugin-repository-transport-card")).toBeVisible();
    await expect(toggle).toHaveAttribute("aria-checked", "false");
    await expect(warning).toContainText("cleartext over HTTP");
    await testPage.getByTestId("plugin-repository-transport-card").scrollIntoViewIfNeeded();
    await prCapture.screenshot("desktop-repository-transport", {
      caption:
        "Plugin repository transport setting with insecure HTTP disabled and its cleartext warning",
    });

    const rejected = await apiClient.rawRequest(
      "POST",
      `/api/v1/workspaces/${seedData.workspaceId}/repositories/remote`,
      { remote_url: repositoryURL },
    );
    expect(rejected.status).toBe(400);
    const rejectedBody = (await rejected.json()) as { error_code?: string };
    expect(rejectedBody.error_code).toBe("repository_selection_insecure_http");

    // The same rejection must render a localized actionable message in the
    // workspace registration UI. Drive the real dialog with a GitHub picker
    // row, then rewrite only the registration body to the HTTP plugin URL so
    // the real backend policy response reaches the browser surface.
    const githubOwner = "plugin-http-owner";
    const githubName = "http-repo";
    const githubFullName = `${githubOwner}/${githubName}`;
    await apiClient.mockGitHubReset();
    await apiClient.mockGitHubSetUser(githubOwner);
    await apiClient.mockGitHubAddRepos(githubOwner, [
      { full_name: githubFullName, owner: githubOwner, name: githubName, private: false },
    ]);
    await apiClient.mockGitHubAddBranches(githubOwner, githubName, [{ name: "main" }]);
    await testPage.goto(`/settings/workspaces/${seedData.workspaceId}/repositories`);
    await testPage.getByRole("button", { name: "Add repository" }).click();
    const reposListed = testPage.waitForResponse(
      (response) =>
        response.url().includes("/api/v1/github/repos") &&
        response.request().method() === "GET" &&
        response.ok(),
    );
    await testPage.getByRole("menuitem", { name: "Remote repository" }).click();
    const dialog = testPage.getByRole("dialog", { name: "Add Remote Repository" });
    await expect(dialog).toBeVisible();
    await reposListed;
    await dialog.getByTestId("remote-repo-chip-trigger").click();
    const option = testPage.getByTestId("remote-repo-option").filter({ hasText: githubFullName });
    await expect(option).toHaveCount(1);
    await option.click();
    const confirm = dialog.getByRole("button", { name: "Add to workspace" });
    await expect(confirm).toBeEnabled();
    const registrationRoute = "**/api/v1/workspaces/*/repositories/remote";
    await testPage.route(registrationRoute, async (route) => {
      if (route.request().method() !== "POST") return route.continue();
      const response = await route.fetch({
        postData: JSON.stringify({ remote_url: repositoryURL }),
      });
      await route.fulfill({ response });
    });
    await confirm.click();
    await expect(dialog.getByRole("alert")).toContainText(
      "This plugin repository requires HTTPS. Enable insecure HTTP for the plugin in Settings > Plugins to allow it.",
    );
    await prCapture.screenshot("desktop-insecure-http-error", {
      caption: "Workspace registration dialog showing the localized insecure HTTP policy error",
    });
    await testPage.unroute(registrationRoute);
    await dialog.getByRole("button", { name: "Cancel", exact: true }).click();

    await openPluginDetail(testPage, () => testPage.goto(`/settings/plugins/${PLUGIN_ID}`));
    await toggle.click();
    await expect(toggle).toHaveAttribute("aria-checked", "true");
    await expect(warning).toContainText("Insecure HTTP is enabled");

    await openPluginDetail(testPage, () => testPage.reload());
    await expect(testPage.getByTestId("plugin-allow-insecure-http")).toHaveAttribute(
      "aria-checked",
      "true",
    );

    const accepted = await apiClient.rawRequest(
      "POST",
      `/api/v1/workspaces/${seedData.workspaceId}/repositories/remote`,
      { remote_url: repositoryURL },
    );
    expect(accepted.ok).toBe(true);
    const repository = (await accepted.json()) as {
      provider_host?: string;
      remote_url?: string;
    };
    expect(repository.provider_host).toBe("http://forge-fixture.internal:3000");
    expect(repository.remote_url).toBe("http://forge-fixture.internal:3000/team/http-repo.git");

    await testPage.getByTestId("plugin-allow-insecure-http").click();
    await expect(testPage.getByTestId("plugin-allow-insecure-http")).toHaveAttribute(
      "aria-checked",
      "false",
    );
    if (prCapture.capturing) {
      await testPage.setViewportSize({ width: 393, height: 851 });
      await openPluginDetail(testPage, () => testPage.goto(`/settings/plugins/${PLUGIN_ID}`));
      await expect(testPage.getByTestId("plugin-repository-transport-card")).toBeVisible();
      await testPage.getByTestId("plugin-repository-transport-card").scrollIntoViewIfNeeded();
      await prCapture.screenshot("mobile-repository-transport", {
        caption: "Phone plugin repository transport setting with its cleartext warning",
      });
    }
  } finally {
    await uninstallFixturePlugin(apiClient);
  }
});
