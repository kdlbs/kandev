import type { Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";
import { waitForHttp } from "../../helpers/causal-waits";
import { interceptPromptSyncGit, interceptWorkflowSyncGit } from "../../helpers/git-sync-intercept";

const REPO_URL = "https://git.example.com/team/catalog.git";
const SSH_URL = "ssh://git@git.example.com:2222/team/catalog.git";
const PLAIN_HTTP_URL = "http://git.example.com/team/catalog.git";
const CONFIG_PATH = /^\/api\/v1\/workflow-sync\/config$/;
const SYNC_PATH = /^\/api\/v1\/workflow-sync\/sync$/;
const PROMPT_CONFIG_PATH = /^\/api\/v1\/prompt-sync\/config$/;
const PROMPT_SYNC_PATH = /^\/api\/v1\/prompt-sync\/sync$/;

async function openDialogOnGitTab(testPage: Page) {
  await testPage.getByTestId("workflow-sync-open").click();
  const dialog = testPage.getByTestId("workflow-sync-dialog");
  await expect(dialog).toBeVisible();
  await dialog.getByRole("tab", { name: "Git", exact: true }).click();
  return dialog;
}

test.describe("Git workflow sync", () => {
  test("configures, syncs, and reads back a git source", async ({ testPage, seedData }) => {
    const sync = interceptWorkflowSyncGit(testPage);
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    const dialog = await openDialogOnGitTab(testPage);
    // The git source's optional HTTPS credential fields render for git only.
    await expect(dialog.getByTestId("workflow-sync-git-username-input")).toBeVisible();

    // A plain http:// URL is not a valid clone URL: inline error, save blocked.
    await dialog.getByTestId("workflow-sync-url-input").fill(PLAIN_HTTP_URL);
    await expect(dialog.getByTestId("workflow-sync-url-invalid")).toBeVisible();
    await expect(dialog.getByTestId("workflow-sync-save")).toBeDisabled();

    // An HTTPS URL saves with provider=git, repo_url, and the typed credential.
    await dialog.getByTestId("workflow-sync-url-input").fill(REPO_URL);
    await expect(dialog.getByTestId("workflow-sync-url-invalid")).toHaveCount(0);
    await dialog.getByTestId("workflow-sync-git-username-input").fill("sync-bot");
    await dialog.getByTestId("workflow-sync-git-token-input").fill("glpat-example-token");
    const saved = waitForHttp(testPage, "POST", CONFIG_PATH);
    await dialog.getByTestId("workflow-sync-save").click();
    expect((await saved).ok()).toBe(true);
    await expect(dialog).toHaveCount(0);

    expect(sync.savePayloads).toHaveLength(1);
    const payload = sync.savePayloads[0];
    expect(payload.provider).toBe("git");
    expect(payload.repo_url).toBe(REPO_URL);
    expect(payload.git_username).toBe("sync-bot");
    expect(payload.git_token).toBe("glpat-example-token");
    // Other providers' coordinates never ride along.
    expect(payload.repo_owner).toBeUndefined();
    expect(payload.repo_name).toBeUndefined();
    expect(payload.project_path).toBeUndefined();

    // The status banner shows the git source and syncs on demand.
    const status = testPage.getByTestId("workflow-sync-status");
    await expect(status).toContainText(REPO_URL);
    const synced = waitForHttp(testPage, "POST", SYNC_PATH);
    await status.getByTestId("workflow-sync-now").click();
    expect((await synced).ok()).toBe(true);
    await expect(status).toHaveAttribute("data-state", "ok");
    expect(sync.syncCount).toBe(1);

    // An ssh:// URL saves too. The reopened form carries no credential, and
    // saving without re-typing it sends no credential fields.
    const reopened = await openDialogOnGitTab(testPage);
    await expect(reopened.getByTestId("workflow-sync-url-input")).toHaveValue(REPO_URL);
    // Readback reports the stored credential as configured, never as a token.
    await expect(reopened.getByTestId("workflow-sync-git-credential-configured")).toBeVisible();
    await expect(reopened.getByTestId("workflow-sync-git-username-input")).toHaveValue("");
    await expect(reopened.getByTestId("workflow-sync-git-token-input")).toHaveValue("");

    await reopened.getByTestId("workflow-sync-url-input").fill(SSH_URL);
    const savedAgain = waitForHttp(testPage, "POST", CONFIG_PATH);
    await reopened.getByTestId("workflow-sync-save").click();
    expect((await savedAgain).ok()).toBe(true);
    await expect(reopened).toHaveCount(0);

    expect(sync.savePayloads).toHaveLength(2);
    const second = sync.savePayloads[1];
    expect(second.repo_url).toBe(SSH_URL);
    expect(second.git_username).toBeUndefined();
    expect(second.git_token).toBeUndefined();

    // The stored credential survives an edit that does not retype it, and
    // switching providers warns about the replacement.
    const readback = await openDialogOnGitTab(testPage);
    await expect(readback.getByTestId("workflow-sync-url-input")).toHaveValue(SSH_URL);
    await expect(readback.getByTestId("workflow-sync-git-credential-configured")).toBeVisible();
    await readback.getByRole("tab", { name: "GitHub" }).click();
    await expect(readback.getByTestId("workflow-sync-provider-switch-warning")).toBeVisible();
  });

  test("keeps Workflow Sync and Prompt Sync on independent git sources", async ({
    testPage,
    seedData,
  }) => {
    const workflowRepo = "https://git.example.com/team/catalog.git";
    const promptRepo = "ssh://git@git.example.com:2222/team/prompts.git";
    const workflowSync = interceptWorkflowSyncGit(testPage, {
      syncResult: {
        created: [],
        updated: [],
        deleted: [],
        warnings: ["one workflow kept its local copy"],
        unchanged: false,
      },
    });
    const promptSync = interceptPromptSyncGit(testPage, {
      syncResult: { created: [], updated: [], deleted: [], warnings: [], unchanged: true },
    });

    // Workflow Sync reads its own source and reports its own status.
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);
    const dialog = await openDialogOnGitTab(testPage);
    await dialog.getByTestId("workflow-sync-url-input").fill(workflowRepo);
    const saved = waitForHttp(testPage, "POST", CONFIG_PATH);
    await dialog.getByTestId("workflow-sync-save").click();
    expect((await saved).ok()).toBe(true);
    const status = testPage.getByTestId("workflow-sync-status");
    const synced = waitForHttp(testPage, "POST", SYNC_PATH);
    await status.getByTestId("workflow-sync-now").click();
    expect((await synced).ok()).toBe(true);
    await expect(status).toHaveAttribute("data-state", "ok");
    await expect(status.getByTestId("workflow-sync-warnings")).toContainText(
      "one workflow kept its local copy",
    );

    // Prompt Sync reads a different source: its save runs one sync, Sync now
    // adds another, and neither service sees the other's entries or warnings.
    await testPage.goto("/settings/prompts");
    await testPage.getByTestId("prompt-sync-open").click();
    const promptDialog = testPage.getByTestId("prompt-sync-dialog");
    await expect(promptDialog).toBeVisible();
    await promptDialog.getByRole("tab", { name: "Git", exact: true }).click();
    await promptDialog.getByTestId("prompt-sync-url-input").fill(promptRepo);
    const promptSaved = waitForHttp(testPage, "POST", PROMPT_CONFIG_PATH);
    await promptDialog.getByTestId("prompt-sync-save").click();
    expect((await promptSaved).ok()).toBe(true);
    await expect(promptDialog).toHaveCount(0);

    const promptStatus = testPage.getByTestId("prompt-sync-status");
    await expect(promptStatus).toHaveAttribute("data-state", "ok");
    await expect(promptStatus).toContainText(promptRepo);
    await expect(promptStatus).not.toContainText(workflowRepo);
    await expect(promptStatus.getByTestId("prompt-sync-warnings")).toHaveCount(0);
    const promptSynced = waitForHttp(testPage, "POST", PROMPT_SYNC_PATH);
    await promptStatus.getByTestId("prompt-sync-now").click();
    expect((await promptSynced).ok()).toBe(true);

    // Each service kept its own source, payload, and sync count.
    expect(workflowSync.savePayloads).toHaveLength(1);
    expect(workflowSync.savePayloads[0].repo_url).toBe(workflowRepo);
    expect(workflowSync.syncCount).toBe(1);
    expect(promptSync.savePayloads).toHaveLength(1);
    expect(promptSync.savePayloads[0].repo_url).toBe(promptRepo);
    expect(promptSync.syncCount).toBe(2);

    // Navigating back leaves Workflow Sync's own status in place.
    await page.goto(seedData.workspaceId);
    await expect(testPage.getByTestId("workflow-sync-status")).toContainText(workflowRepo);
    await expect(testPage.getByTestId("workflow-sync-status")).not.toContainText(promptRepo);
  });
});
