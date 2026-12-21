import { test, expect } from "../../fixtures/test-base";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";
import { waitForHttp } from "../../helpers/causal-waits";
import { expectTouchControl } from "../../helpers/control-sizing";
import { interceptWorkflowSyncGit } from "../../helpers/git-sync-intercept";

const REPO_URL = "https://git.example.com/team/catalog.git";
const CONFIG_PATH = /^\/api\/v1\/workflow-sync\/config$/;
const SYNC_PATH = /^\/api\/v1\/workflow-sync\/sync$/;

test.describe("Git workflow sync on a phone", () => {
  test("configures and syncs a git source with touch input", async ({ testPage, seedData }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 390, height: 844 });
    const sync = interceptWorkflowSyncGit(testPage);
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    await testPage.getByTestId("workflow-sync-open").tap();
    const dialog = testPage.getByTestId("workflow-sync-dialog");
    await expect(dialog).toBeVisible();

    // The provider tabs stay one row inside the phone viewport.
    const tabs = dialog.getByTestId("remote-repo-provider-tabs");
    const triggers = tabs.getByRole("tab");
    await expect(triggers).toHaveCount(3);
    const boxes = await Promise.all((await triggers.all()).map((trigger) => trigger.boundingBox()));
    const rows = new Set(boxes.map((box) => Math.round(box!.y)));
    expect(rows.size).toBe(1);
    const viewportWidth = await testPage.evaluate(() => window.innerWidth);
    for (const box of boxes) {
      expect(box!.x).toBeGreaterThanOrEqual(0);
      expect(box!.x + box!.width).toBeLessThanOrEqual(viewportWidth);
    }

    await dialog.getByRole("tab", { name: "Git", exact: true }).tap();

    // The journey's inputs are touch-sized.
    const urlInput = dialog.getByTestId("workflow-sync-url-input");
    await expect(urlInput).toBeVisible();
    await expectTouchControl(urlInput, "clone URL input");
    const usernameInput = dialog.getByTestId("workflow-sync-git-username-input");
    await expect(usernameInput).toBeVisible();
    await expectTouchControl(usernameInput, "git username input");
    const tokenInput = dialog.getByTestId("workflow-sync-git-token-input");
    await expect(tokenInput).toBeVisible();
    await expectTouchControl(tokenInput, "git token input");

    await urlInput.fill(REPO_URL);
    await usernameInput.fill("sync-bot");
    await tokenInput.fill("glpat-example-token");
    const saved = waitForHttp(testPage, "POST", CONFIG_PATH);
    await dialog.getByTestId("workflow-sync-save").tap();
    expect((await saved).ok()).toBe(true);
    await expect(dialog).toHaveCount(0);
    expect(sync.savePayloads).toHaveLength(1);
    expect(sync.savePayloads[0].repo_url).toBe(REPO_URL);

    const status = testPage.getByTestId("workflow-sync-status");
    const synced = waitForHttp(testPage, "POST", SYNC_PATH);
    await status.getByTestId("workflow-sync-now").tap();
    expect((await synced).ok()).toBe(true);
    await expect(status).toHaveAttribute("data-state", "ok");

    // The settings page has no horizontal overflow.
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);
  });
});
