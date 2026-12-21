import { test, expect } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { cleanUpPromptSync, CONFIG_PATH, SYNC_PATH } from "../../helpers/prompt-sync";
import { interceptPromptSyncGit } from "../../helpers/git-sync-intercept";

const REPO_URL = "https://git.example.com/team/prompts.git";
const PLAIN_HTTP_URL = "http://git.example.com/team/prompts.git";

test.describe("Git prompt sync", () => {
  test.afterEach(async ({ apiClient }) => {
    await cleanUpPromptSync(apiClient);
  });

  test("configures, syncs, and reads back a git prompt source", async ({ testPage, seedData }) => {
    const sync = interceptPromptSyncGit(testPage, {
      syncResult: { created: [], updated: [], deleted: [], warnings: [], unchanged: true },
    });
    await testPage.goto("/settings/prompts");
    await testPage.getByTestId("prompt-sync-open").click();
    const dialog = testPage.getByTestId("prompt-sync-dialog");
    await expect(dialog).toBeVisible();
    await dialog.getByRole("tab", { name: "Git", exact: true }).click();

    // The workspace keeps its authorization role for git even though the
    // provider connection is never consulted.
    await expect(dialog.getByTestId("prompt-sync-workspace-select")).toContainText("E2E Workspace");

    // A plain http:// URL blocks the save with the inline error.
    await dialog.getByTestId("prompt-sync-url-input").fill(PLAIN_HTTP_URL);
    await expect(dialog.getByTestId("prompt-sync-url-invalid")).toBeVisible();
    await expect(dialog.getByTestId("prompt-sync-save")).toBeDisabled();

    // A half-typed credential blocks the save until both fields are filled.
    await dialog.getByTestId("prompt-sync-url-input").fill(REPO_URL);
    await expect(dialog.getByTestId("prompt-sync-url-invalid")).toHaveCount(0);
    await dialog.getByTestId("prompt-sync-git-username-input").fill("sync-bot");
    await expect(dialog.getByTestId("prompt-sync-git-credential-incomplete")).toBeVisible();
    await expect(dialog.getByTestId("prompt-sync-save")).toBeDisabled();
    await dialog.getByTestId("prompt-sync-git-token-input").fill("glpat-example-token");
    await expect(dialog.getByTestId("prompt-sync-git-credential-incomplete")).toHaveCount(0);
    await expect(dialog.getByTestId("prompt-sync-save")).toBeEnabled();

    // Saving checks the source first, then saves with the typed credential.
    const saved = waitForHttp(testPage, "POST", CONFIG_PATH);
    await dialog.getByTestId("prompt-sync-save").click();
    expect((await saved).ok()).toBe(true);
    await expect(dialog).toHaveCount(0);

    expect(sync.checkCount).toBe(1);
    expect(sync.savePayloads).toHaveLength(1);
    const payload = sync.savePayloads[0];
    expect(payload.provider).toBe("git");
    expect(payload.repo_url).toBe(REPO_URL);
    expect(payload.workspace_id).toBe(seedData.workspaceId);
    expect(payload.git_username).toBe("sync-bot");
    expect(payload.git_token).toBe("glpat-example-token");

    // The save ran the first sync; Sync now runs another.
    const status = testPage.getByTestId("prompt-sync-status");
    await expect(status).toHaveAttribute("data-state", "ok");
    await expect(status).toContainText(REPO_URL);
    const synced = waitForHttp(testPage, "POST", SYNC_PATH);
    await status.getByTestId("prompt-sync-now").click();
    expect((await synced).ok()).toBe(true);
    expect(sync.syncCount).toBe(2);
    await expect(status).toHaveAttribute("data-state", "ok");

    // Readback: the credential shows as configured, never as a token, and an
    // edit that does not retype it sends no credential fields.
    await testPage.getByTestId("prompt-sync-open").click();
    await expect(dialog).toBeVisible();
    await expect(dialog.getByTestId("prompt-sync-url-input")).toHaveValue(REPO_URL);
    await expect(dialog.getByTestId("prompt-sync-git-credential-configured")).toBeVisible();
    await expect(dialog.getByTestId("prompt-sync-git-username-input")).toHaveValue("");
    await expect(dialog.getByTestId("prompt-sync-git-token-input")).toHaveValue("");
    await dialog.getByTestId("prompt-sync-branch-input").fill("release");
    const savedAgain = waitForHttp(testPage, "POST", CONFIG_PATH);
    await dialog.getByTestId("prompt-sync-save").click();
    expect((await savedAgain).ok()).toBe(true);
    await expect(dialog).toHaveCount(0);

    expect(sync.savePayloads).toHaveLength(2);
    expect(sync.savePayloads[1].git_username).toBeUndefined();
    expect(sync.savePayloads[1].git_token).toBeUndefined();

    // The stored credential survives the credential-free edit.
    await testPage.getByTestId("prompt-sync-open").click();
    await expect(dialog.getByTestId("prompt-sync-git-credential-configured")).toBeVisible();
  });
});
