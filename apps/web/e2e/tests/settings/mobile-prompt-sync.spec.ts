import { test, expect } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { expectTouchControl } from "../../helpers/control-sizing";
import { replacePromptEditor } from "../../helpers/settings-prompt-editor";
import { interceptPromptSyncGit } from "../../helpers/git-sync-intercept";
import {
  CONFIG_PATH,
  blockNextPromptSyncWithQuota,
  cleanUpPromptSync,
  configureThroughDialog,
  fillSyncDialog,
  promptRow,
  saveVersions,
  saveToReview,
  seedPromptFiles,
  SYNC_PATH,
} from "../../helpers/prompt-sync";

const GIT_REPO_URL = "https://git.example.com/team/prompts.git";

test.describe("Prompt Sync on a phone", () => {
  test.afterEach(async ({ apiClient }) => {
    await cleanUpPromptSync(apiClient);
  });

  test("configures and syncs on a phone", async ({ testPage, apiClient, seedData }) => {
    await testPage.setViewportSize({ width: 390, height: 844 });
    await seedPromptFiles(
      apiClient,
      seedData.workspaceId,
      { "phone-rule.md": "Tap targets matter." },
      { first: true },
    );
    await testPage.goto("/settings/prompts");
    await configureThroughDialog(testPage, true);
    const response = waitForHttp(testPage, "POST", SYNC_PATH);
    await testPage.getByTestId("prompt-sync-now").tap();
    expect((await response).ok()).toBe(true);
    const row = promptRow(testPage, "phone-rule");
    await expect(row.getByTestId("prompt-synced-badge")).toBeVisible();
    await expect(row.getByTestId("prompt-delete-button")).toHaveCount(0);
    const view = row.getByTestId("prompt-view-button");
    const box = await view.boundingBox();
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
    await view.tap();
    await expect(row.getByTestId("prompt-view-content")).toContainText("Tap targets matter.");
    await testPage.reload();
    await expect(row.getByTestId("prompt-synced-badge")).toBeVisible();
    await expect(row.getByTestId("prompt-delete-button")).toHaveCount(0);

    const switchLabel = row.getByTestId("prompt-override-switch-label");
    expect((await switchLabel.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    await switchLabel.tap();
    await expect(row.getByTestId("prompt-unsaved-badge")).toBeVisible();
    await expect(row.getByTestId("prompt-content-input")).toHaveCount(0);
    const edit = row.getByTestId("prompt-edit-button");
    expect((await edit.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    await edit.tap();
    await expect(row.getByTestId("prompt-content-input")).toBeVisible();
    await saveVersions(testPage, { tap: true });
    await expect(row.getByTestId("prompt-override-badge")).toBeVisible();
  });

  test("configures a git source on a phone", async ({ testPage }) => {
    await testPage.setViewportSize({ width: 390, height: 844 });
    const sync = interceptPromptSyncGit(testPage);
    await testPage.goto("/settings/prompts");
    await testPage.getByTestId("prompt-sync-open").tap();
    const dialog = testPage.getByTestId("prompt-sync-dialog");
    await expect(dialog).toBeVisible();
    await dialog.getByRole("tab", { name: "Git", exact: true }).tap();

    // The journey's inputs are touch-sized.
    const urlInput = dialog.getByTestId("prompt-sync-url-input");
    await expect(urlInput).toBeVisible();
    await expectTouchControl(urlInput, "clone URL input");
    const tokenInput = dialog.getByTestId("prompt-sync-git-token-input");
    await expect(tokenInput).toBeVisible();
    await expectTouchControl(tokenInput, "git token input");

    await urlInput.fill(GIT_REPO_URL);
    await dialog.getByTestId("prompt-sync-git-username-input").fill("sync-bot");
    await tokenInput.fill("glpat-example-token");
    const saved = waitForHttp(testPage, "POST", CONFIG_PATH);
    await dialog.getByTestId("prompt-sync-save").tap();
    expect((await saved).ok()).toBe(true);
    await expect(dialog).toHaveCount(0);
    expect(sync.savePayloads).toHaveLength(1);
    expect(sync.savePayloads[0].repo_url).toBe(GIT_REPO_URL);
    expect(sync.savePayloads[0].git_token).toBe("glpat-example-token");

    // Saving ran the first sync; the section reports it as its own source.
    const status = testPage.getByTestId("prompt-sync-status");
    await expect(status).toHaveAttribute("data-state", "ok");
    await expect(status).toContainText(GIT_REPO_URL);

    // The page has no horizontal overflow with the git fields on screen.
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);
  });

  test("reports a GitHub quota block and retries on Sync now", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await testPage.setViewportSize({ width: 390, height: 844 });
    await seedPromptFiles(
      apiClient,
      seedData.workspaceId,
      { "quota-rule.md": "Quota retry." },
      { first: true },
    );
    await testPage.goto("/settings/prompts");
    await configureThroughDialog(testPage, true);
    await blockNextPromptSyncWithQuota(testPage, apiClient);

    const blocked = waitForHttp(testPage, "POST", SYNC_PATH);
    await testPage.getByTestId("prompt-sync-now").tap();
    expect((await blocked).ok()).toBe(true);
    const status = testPage.getByTestId("prompt-sync-status");
    await expect(status).toHaveAttribute("data-state", "failed");
    await expect(status).toContainText(
      "GitHub quota is unavailable. Try again after quota resets.",
    );

    const retried = waitForHttp(testPage, "POST", SYNC_PATH);
    await testPage.getByTestId("prompt-sync-now").tap();
    expect((await retried).ok()).toBe(true);
    await expect(status).toHaveAttribute("data-state", "ok");
    await expect(status).not.toContainText("GitHub quota");
  });

  test("restores an override file after removal", async ({ testPage, apiClient, seedData }) => {
    await testPage.setViewportSize({ width: 390, height: 844 });
    await seedPromptFiles(
      apiClient,
      seedData.workspaceId,
      { "recovery-rule.md": "Repository version one." },
      { first: true },
    );
    await testPage.goto("/settings/prompts");
    await configureThroughDialog(testPage, true);
    const row = promptRow(testPage, "recovery-rule");
    const versionSwitchLabel = row.getByTestId("prompt-override-switch-label");
    const versionSwitch = row.getByRole("switch", {
      name: "Use the repository version of @recovery-rule",
    });
    await versionSwitchLabel.tap();
    await row.getByTestId("prompt-edit-button").tap();
    await replacePromptEditor(
      testPage,
      row.getByTestId("prompt-content-input"),
      "My local override.",
      { touch: true },
    );
    await saveVersions(testPage, { tap: true });
    await expect(row.getByTestId("prompt-override-badge")).toBeVisible();

    await seedPromptFiles(apiClient, seedData.workspaceId, {});
    const removed = waitForHttp(testPage, "POST", SYNC_PATH);
    await testPage.getByTestId("prompt-sync-now").tap();
    expect((await removed).ok()).toBe(true);
    await expect(row.getByTestId("prompt-repository-removed")).toHaveText(
      "Removed from repository",
    );
    await expect(versionSwitchLabel).toHaveCount(0);
    await testPage.reload();
    await expect(row.getByTestId("prompt-repository-removed")).toHaveText(
      "Removed from repository",
    );
    await expect(row.getByTestId("prompt-override-badge")).toBeVisible();
    await expect(versionSwitchLabel).toHaveCount(0);
    let savedPrompts = await apiClient.listPrompts();
    expect(
      savedPrompts.prompts.find((prompt) => prompt.name === "recovery-rule")?.source_path,
    ).toBe("");
    await expect(row).toContainText("My local override.");
    await row.getByTestId("prompt-edit-button").tap();
    await replacePromptEditor(
      testPage,
      row.getByTestId("prompt-content-input"),
      "My local override after removal.",
      { touch: true },
    );
    await saveVersions(testPage, { tap: true });

    const recoveredDirectory = ".kandev/recovered-prompts";
    await seedPromptFiles(
      apiClient,
      seedData.workspaceId,
      { "recovery-rule.md": "Repository version two." },
      { path: recoveredDirectory },
    );
    await testPage.getByTestId("prompt-sync-open").tap();
    const dialog = testPage.getByTestId("prompt-sync-dialog");
    await dialog.getByTestId("prompt-sync-directory-input").fill(recoveredDirectory);
    const configSaved = waitForHttp(testPage, "POST", CONFIG_PATH);
    await dialog.getByTestId("prompt-sync-save").tap();
    expect((await configSaved).ok()).toBe(true);
    await expect(dialog).toHaveCount(0);
    await testPage.reload();
    savedPrompts = await apiClient.listPrompts();
    expect(
      savedPrompts.prompts.find((prompt) => prompt.name === "recovery-rule")?.source_path,
    ).toBe(`${recoveredDirectory}/recovery-rule.md`);
    await expect(versionSwitch).toHaveAttribute("aria-checked", "false");
    await expect(row.getByTestId("prompt-override-badge")).toBeVisible();
    await expect(row).toContainText("My local override after removal.");
    await versionSwitchLabel.tap();
    await saveVersions(testPage, { tap: true });
    await row.getByTestId("prompt-view-button").tap();
    await expect(row.getByTestId("prompt-view-content")).toContainText("Repository version two.");
  });

  // @covers AC-INTEGRATIONS-PROMPT-SYNC-008.2 AC-INTEGRATIONS-PROMPT-SYNC-008.3 AC-INTEGRATIONS-PROMPT-SYNC-009.5
  test("reviews name conflicts with touch-sized choices on a phone", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await testPage.setViewportSize({ width: 390, height: 844 });
    await apiClient.createPrompt("phone-house", "My phone rules");
    await seedPromptFiles(
      apiClient,
      seedData.workspaceId,
      { "phone-house.md": "Repository phone rules" },
      { first: true },
    );
    await testPage.goto("/settings/prompts");
    const dialog = await fillSyncDialog(testPage, true);
    await saveToReview(testPage, dialog, true);
    await dialog.getByTestId("prompt-sync-review-back").tap();
    await expect(dialog.getByTestId("prompt-sync-url-input")).toHaveValue("platform/prompts");
    await saveToReview(testPage, dialog, true);

    const choice = dialog.locator("label", { has: testPage.getByTestId("prompt-conflict-switch") });
    expect((await choice.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    await choice.tap();
    const saved = waitForHttp(testPage, "POST", CONFIG_PATH);
    await dialog.getByTestId("prompt-sync-save").tap();
    expect((await saved).ok()).toBe(true);
    await expect(dialog).toHaveCount(0);
    const row = promptRow(testPage, "phone-house");
    await expect(row.getByTestId("prompt-synced-badge")).toBeVisible();

    await testPage.getByTestId("prompt-sync-open").tap();
    await dialog.getByTestId("prompt-sync-remove").tap();
    const keepMine = dialog.getByRole("switch", {
      name: "Use the repository version of @phone-house",
    });
    await expect(keepMine).toHaveAttribute("aria-checked", "true");
    await dialog
      .locator("label", {
        has: testPage.getByRole("switch", { name: "Use the repository version of @phone-house" }),
      })
      .tap();
    await expect(keepMine).toHaveAttribute("aria-checked", "false");
    const removed = waitForHttp(testPage, "DELETE", CONFIG_PATH);
    await dialog.getByTestId("prompt-sync-removal-confirm").tap();
    expect((await removed).ok()).toBe(true);
    await expect(row).toContainText("My phone rules");
  });
});
