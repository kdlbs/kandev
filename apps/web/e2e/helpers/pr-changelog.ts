import { execFileSync } from "node:child_process";
import { readFileSync, mkdirSync, writeFileSync } from "node:fs";
import { delimiter, join, resolve } from "node:path";
import { expect, test } from "../fixtures/test-base";
import { seedReviewThread } from "./review-thread-context";
import { SessionPage } from "../pages/session-page";
import { assertNoDocumentHorizontalOverflow, requireBox } from "./layout-assertions";
import { switchMobileTaskView } from "./mobile-task-views";

export function testPRChangelog() {
  test("saves and reviews one PR changelog entry and publishes its category and release link", async ({
    testPage,
    apiClient,
    seedData,
    isMobile,
  }, testInfo) => {
    test.setTimeout(120_000);
    const task = await seedReviewThread(apiClient, seedData);
    const dir = testInfo.outputPath("repository");
    mkdirSync(dir, { recursive: true });
    const root = resolve(__dirname, "../../../..");
    const git = (...args: string[]) =>
      execFileSync("git", args, { cwd: dir, encoding: "utf8" }).trim();
    git("init", "-b", "main");
    git("config", "user.name", "Fixture Author");
    git("config", "user.email", "fixture@example.com");
    writeFileSync(join(dir, "CHANGELOG.md"), "# Changelog\n\n## 1.0.0\n\n- Prior change\n");
    git("add", ".");
    git("commit", "-m", "chore: initial");
    git("tag", "v1.0.0");
    git("checkout", "-b", "fixture-pr");
    writeFileSync(join(dir, "auth.ts"), "export const retries = 3;\n");
    writeFileSync(join(dir, "another.ts"), "export const debug = false;\n");
    git("add", "auth.ts", "another.ts");
    git("commit", "-m", "fix: token exchange");

    await apiClient.mockGitHubAddPRFiles("testorg", "testrepo", 821, [
      {
        filename: "auth.ts",
        status: "added",
        additions: 1,
        deletions: 0,
        patch: "@@ -0,0 +1 @@\n+export const retries = 3;",
      },
      {
        filename: "another.ts",
        status: "added",
        additions: 1,
        deletions: 0,
        patch: "@@ -0,0 +1 @@\n+export const debug = false;",
      },
    ]);
    await apiClient.mockGitHubAddPRs([
      {
        number: 821,
        title: "Correct token exchange",
        state: "open",
        head_branch: "fix/token",
        head_sha: git("rev-parse", "HEAD"),
        base_branch: "main",
        author_login: "test-user",
        repo_owner: "testorg",
        repo_name: "testrepo",
        html_url: "https://github.com/testorg/testrepo/pull/821",
      },
    ]);
    await apiClient.mockGitHubAddRepoFiles("testorg", "testrepo", [
      { path: ".github/pr-changelog", content: "1\n" },
    ]);
    await apiClient.mockGitHubSetAppRegistration({
      id: "pr-changelog-app",
      display_name: "PR Changelog Fixture",
      app_id: 321,
    });
    await apiClient.mockGitHubSetWorkspaceConnection(seedData.workspaceId, {
      source: "github_app_installation",
      status: "active",
      app_registration_id: "pr-changelog-app",
      installation_id: 123,
      installation_account_login: "testorg",
      installation_account_type: "Organization",
    });
    await apiClient.mockGitHubSetPersonalConnection(seedData.workspaceId, {
      login: "test-user",
      status: "active",
      github_user_id: 11,
    });
    await testPage.route(
      "https://raw.githubusercontent.com/testorg/testrepo/main/settings.gif",
      (route) =>
        route.fulfill({
          contentType: "image/gif",
          body: Buffer.from("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7", "base64"),
        }),
    );
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    if (isMobile) {
      await switchMobileTaskView(testPage, "Review");
    } else {
      await session.prTopbarButton().click();
    }
    await testPage.getByTestId("pr-changelog-open").click();
    const pane = testPage.getByTestId("pr-changelog-pane");
    await pane.getByRole("button", { name: "Add notes" }).click();
    await pane.getByLabel("Changelog entry").fill("Reconnects remote agents.");
    await pane.getByLabel("Entry type").selectOption("breaking");
    await pane
      .getByLabel("Screenshot or GIF URL (optional)")
      .fill("https://raw.githubusercontent.com/testorg/testrepo/main/settings.gif");
    await pane.getByLabel("Image description").fill("Settings screen");
    const save = testPage.waitForResponse(
      (response) =>
        response.request().method() === "PUT" &&
        new URL(response.url()).pathname === "/api/v1/github/prs/testorg/testrepo/821/changelog",
    );
    await pane.getByRole("button", { name: "Save to PR" }).click();
    const response = await save;
    expect(response.ok(), await response.text()).toBe(true);
    const saved = await response.json();
    expect(saved.path).toBe(".changelog/pr-821.json");
    expect(saved.head).not.toBe(git("rev-parse", "HEAD"));
    mkdirSync(join(dir, ".changelog"), { recursive: true });
    writeFileSync(join(dir, saved.path), JSON.stringify(saved.fragment));
    git("add", saved.path);
    git("commit", "-m", "docs: update PR changelog");
    await testPage.reload();
    const changelogButton = testPage.getByTestId("pr-changelog-open");
    const reviewButton = isMobile
      ? testPage.getByTestId("mobile-task-views-trigger")
      : session.prTopbarButton();
    await expect(changelogButton.or(reviewButton).filter({ visible: true }).first()).toBeVisible();
    if (!(await changelogButton.isVisible())) {
      if (isMobile) await switchMobileTaskView(testPage, "Review");
      else await reviewButton.click();
    }
    await changelogButton.click();
    await expect(pane.getByText("Reconnects remote agents.", { exact: true })).toBeVisible();
    await expect(pane.getByText("Breaking change", { exact: true })).toBeVisible();
    await expect(pane.getByRole("img", { name: "Settings screen" })).toHaveAttribute(
      "src",
      /settings\.gif$/,
    );
    if (isMobile) {
      await assertNoDocumentHorizontalOverflow(testPage, "phone PR changelog");
      const action = pane.getByRole("button", { name: "Edit notes" });
      expect((await requireBox(action, "phone edit action")).height).toBeGreaterThanOrEqual(44);
    }

    git("checkout", "main");
    git("merge", "--squash", "fixture-pr");
    git("commit", "-m", "fix: token exchange (#821)");
    const config = readFileSync(join(root, "cliff.toml"), "utf8");
    writeFileSync(
      join(dir, "cliff.toml"),
      config.replace(/^\[remote\.github\][\s\S]*?(?=^\[git\])/m, ""),
    );
    const notes = execFileSync(
      process.execPath,
      [join(root, "scripts/release/pr-changelog.mjs"), "compose", "v1.0.1", "v1.0.0", "HEAD"],
      {
        cwd: dir,
        encoding: "utf8",
        env: {
          ...process.env,
          PATH: [join(root, "apps/web/node_modules/.bin"), process.env.PATH].join(delimiter),
        },
      },
    );
    expect(notes.match(/\/pull\/821\)/g)).toHaveLength(1);
    expect(notes).toContain("**Breaking change** · Reconnects remote agents\\.");
    expect(notes).toContain("/releases/tag/v1.0.1");
    expect(notes).toContain("settings.gif");
  });
}
