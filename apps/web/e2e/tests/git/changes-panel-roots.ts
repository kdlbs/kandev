import { waitForDiffText } from "./diff-update-helpers";
import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import { expect, type SeedData } from "../../fixtures/test-base";
import type { Locator, Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import fs from "node:fs";
import path from "node:path";
import { GitHelper, makeGitEnv } from "../../helpers/git-helper";
import { SessionPage } from "../../pages/session-page";
import { watchWs } from "../../helpers/causal-waits";
import {
  checkNarrowDockCommitGeometry,
  resizeChangesDockToWidth,
} from "./changes-panel-narrow-dock";

type Context = {
  testPage: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  backend: { tmpDir: string };
  prCapture: PrAssetCapture;
};
const sharedPath = "src/usage/history.ts";
const header = "changes-repo-header";
const staged = "staged-files-section";
const unstaged = "unstaged-files-section";
const groupId = "changes-repo-group";
const plugin = "session-cost-reporting-plugin";
const title = "Review usage history";

type Resources = { taskId?: string; repositoryId?: string; dir?: string };

async function settleFrame(page: Page) {
  await page.evaluate(
    () =>
      new Promise<void>((resolve) =>
        requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
      ),
  );
}

async function expectFullWidthHeader(toggle: Locator, scrollOwner: Locator) {
  const panel = await scrollOwner.locator("..").boundingBox();
  const band = toggle.locator("..");
  const box = await band.boundingBox();
  if (!box || !panel) throw new Error("Missing repository heading or Changes panel");
  expect(box.x).toBeCloseTo(panel.x, 0);
  expect(box.width).toBeCloseTo(panel.width, 0);
  expect(box.y).toBeCloseTo(panel.y, 0);
  const centers = await band
    .locator("button svg, button span, a, a svg, a span")
    .evaluateAll((parts) =>
      parts.map((part) => {
        const rect = part.getBoundingClientRect();
        return rect.top + rect.height / 2;
      }),
    );
  for (const center of centers) expect(center).toBeCloseTo(box.y + box.height / 2, 0);
}

async function expectFlushHeaders(first: Locator, second: Locator) {
  const [firstBox, secondBox] = await Promise.all([
    first.locator("xpath=..").boundingBox(),
    second.locator("xpath=..").boundingBox(),
  ]);
  expect(firstBox).not.toBeNull();
  expect(secondBox).not.toBeNull();
  expect(secondBox!.y - (firstBox!.y + firstBox!.height)).toBeCloseTo(0, 0);
}

async function intersectsScrollViewport(target: Locator, scrollOwner: Locator) {
  if (!(await target.isVisible())) return false;
  const [targetBox, viewportBox] = await Promise.all([
    target.boundingBox(),
    scrollOwner.boundingBox(),
  ]);
  return Boolean(
    targetBox &&
    viewportBox &&
    targetBox.y < viewportBox.y + viewportBox.height &&
    targetBox.y + targetBox.height > viewportBox.y,
  );
}

async function scrollUntilVisible(page: Page, scrollOwner: Locator, target: Locator) {
  await expect
    .poll(
      async () => {
        if (await intersectsScrollViewport(target, scrollOwner)) return true;
        await scrollOwner.evaluate((element) => {
          element.scrollTop = Math.min(
            element.scrollTop + Math.max(100, element.clientHeight * 0.4),
            element.scrollHeight,
          );
        });
        await settleFrame(page);
        return intersectsScrollViewport(target, scrollOwner);
      },
      { timeout: 20_000 },
    )
    .toBe(true);
}

async function readCommitGeometry(row: Locator, nextRow: Locator, scrollOwner: Locator) {
  const [rowBox, nextBox, scrollTop] = await Promise.all([
    row.boundingBox(),
    nextRow.boundingBox(),
    scrollOwner.evaluate((element) => element.scrollTop),
  ]);
  if (!rowBox || !nextBox) throw new Error("Expected adjacent commit rows to be rendered");
  return { rowHeight: rowBox.height, nextRowTop: nextBox.y, scrollTop };
}

async function expectCommitOwnsHitPoint(row: Locator) {
  await row.scrollIntoViewIfNeeded();
  const ownsHitPoint = await row.evaluate((element) => {
    const bounds = element.getBoundingClientRect();
    const target = document.elementFromPoint(
      bounds.x + bounds.width / 2,
      bounds.y + bounds.height / 2,
    );
    return target?.closest('[data-testid^="commit-row-"]') === element;
  });
  expect(ownsHitPoint).toBe(true);
}

async function checkCommitHover(context: Context, primary: Locator, panel: Locator) {
  const { testPage, prCapture } = context;
  const commitRows = primary.locator('[data-testid^="commit-row-"]');
  await expect.poll(() => commitRows.count()).toBeGreaterThanOrEqual(2);
  const rowIds = await commitRows.evaluateAll((elements) =>
    elements.map((element) => element.getAttribute("data-testid")),
  );
  expect(new Set(rowIds).size).toBe(rowIds.length);
  const scrollOwner = panel.getByTestId("changes-panel-scroll-owner");
  for (const index of [0, 1]) {
    const row = commitRows.nth(index);
    const nextRow = commitRows.nth(index + 1);
    expect(await row.getAttribute("data-testid")).toMatch(/^commit-row-[a-f0-9]{7}$/);
    expect(await nextRow.getAttribute("data-testid")).not.toBe(
      await row.getAttribute("data-testid"),
    );
    await row.scrollIntoViewIfNeeded();
    const actions = row.getByRole("button", { name: /reset to this commit/i });
    const actionGroup = actions.locator("xpath=..");
    const time = row.locator('span[class~="group-hover:flex"][class~="text-muted-foreground"]');
    const stats = row.getByTestId("commit-stats");
    await expect(stats).toHaveCount(1);
    await expect(time).toHaveCount(1);
    await expect(actionGroup).toHaveCSS("opacity", "0");
    await expect(actionGroup).toHaveCSS("pointer-events", "none");
    await expect(time).toBeHidden();
    await expect(stats).toBeVisible();
    const before = await readCommitGeometry(row, nextRow, scrollOwner);
    await prCapture.screenshot(`commit-${index}-rest`, {
      caption: `Commit ${index === 0 ? "latest" : "older"} row before hover.`,
    });
    await row.hover();
    await expect(actionGroup).toHaveCSS("opacity", "1");
    await expect(actionGroup).toHaveCSS("pointer-events", "auto");
    await expect(time).toBeVisible();
    await expect(stats).toBeHidden();
    const during = await readCommitGeometry(row, nextRow, scrollOwner);
    expect(Math.abs(during.rowHeight - before.rowHeight)).toBeLessThanOrEqual(1);
    expect(Math.abs(during.nextRowTop - before.nextRowTop)).toBeLessThanOrEqual(1);
    expect(Math.abs(during.scrollTop - before.scrollTop)).toBeLessThanOrEqual(0.5);
    await prCapture.screenshot(`commit-${index}-hover`, {
      caption: `Commit ${index === 0 ? "latest" : "older"} row actions and time on hover.`,
    });
    await testPage.mouse.move(0, 0);
    await expect(actionGroup).toHaveCSS("opacity", "0");
    await expect(actionGroup).toHaveCSS("pointer-events", "none");
    await expect(time).toBeHidden();
    await expect(stats).toBeVisible();
    const after = await readCommitGeometry(row, nextRow, scrollOwner);
    expect(Math.abs(after.rowHeight - before.rowHeight)).toBeLessThanOrEqual(1);
    expect(Math.abs(after.nextRowTop - before.nextRowTop)).toBeLessThanOrEqual(1);
    expect(Math.abs(after.scrollTop - before.scrollTop)).toBeLessThanOrEqual(0.5);
    await prCapture.screenshot(`commit-${index}-leave`, {
      caption: `Commit ${index === 0 ? "latest" : "older"} row after pointer leaves.`,
    });
  }
}

async function checkTimelineLayout(
  context: Context,
  panel: Locator,
  primary: Locator,
  secondary: Locator,
  mobile: boolean,
) {
  const { testPage, prCapture } = context;
  const scrollOwner = panel.getByTestId("changes-panel-scroll-owner");
  const primaryHeader = primary.getByTestId(header);
  const secondaryHeader = secondary.getByTestId(header);
  await expect
    .poll(() => scrollOwner.evaluate((element) => element.scrollHeight > element.clientHeight))
    .toBe(true);
  await scrollOwner.evaluate((element) => {
    element.scrollTop = 0;
  });
  await settleFrame(testPage);
  await expectFullWidthHeader(primaryHeader, scrollOwner);
  const initialHeader = await primaryHeader.boundingBox();
  expect(initialHeader).not.toBeNull();
  await scrollOwner.evaluate((element) => {
    element.scrollTop = 45;
  });
  await settleFrame(testPage);
  const scrolledHeader = await primaryHeader.boundingBox();
  const scrolledBy = await scrollOwner.evaluate((element) => element.scrollTop);
  expect(scrolledBy).toBeGreaterThan(40);
  expect(scrolledHeader).not.toBeNull();
  expect(Math.abs(scrolledHeader!.y - initialHeader!.y + scrolledBy)).toBeLessThanOrEqual(1);
  await prCapture.screenshot(mobile ? "timeline-phone-scrolled" : "timeline-desktop-scrolled", {
    caption: `${mobile ? "Phone" : "Desktop"} Changes headings scroll with their repository contents.`,
  });
  await scrollUntilVisible(testPage, scrollOwner, secondaryHeader);
  expect(await intersectsScrollViewport(primaryHeader, scrollOwner)).toBe(false);
  expect(await intersectsScrollViewport(secondaryHeader, scrollOwner)).toBe(true);
  await scrollOwner.evaluate((element) => {
    element.scrollTop = 0;
  });
  await settleFrame(testPage);
  for (const root of [primary, secondary]) {
    const firstCommit = root.locator('[data-testid^="commit-row-"]').first();
    await scrollUntilVisible(testPage, scrollOwner, firstCommit);
    await expectCommitOwnsHitPoint(firstCommit);
  }
  await scrollOwner.evaluate((element) => {
    element.scrollTop = 0;
  });
  await settleFrame(testPage);
  await expect(primaryHeader).toBeVisible();
  const keyboardToggle = primary.getByTestId(header);
  await keyboardToggle.press("Enter");
  await expect(keyboardToggle).toHaveAttribute("aria-expanded", "false");
  await keyboardToggle.press("Enter");
  await expect(keyboardToggle).toHaveAttribute("aria-expanded", "true");
  await expect(keyboardToggle).toBeFocused();
  const focusedStart = await keyboardToggle.boundingBox();
  expect(focusedStart).not.toBeNull();
  await scrollOwner.evaluate((element) => {
    element.scrollTop = 45;
  });
  await settleFrame(testPage);
  const focusedScrolled = await keyboardToggle.boundingBox();
  const focusedScroll = await scrollOwner.evaluate((element) => element.scrollTop);
  expect(focusedScrolled).not.toBeNull();
  expect(Math.abs(focusedScrolled!.y - focusedStart!.y + focusedScroll)).toBeLessThanOrEqual(1);
  await expect(keyboardToggle).toBeFocused();
  await scrollOwner.evaluate((element) => {
    element.scrollTop = 0;
  });
  await settleFrame(testPage);
  if (!mobile) await checkCommitHover(context, primary, panel);
  await scrollOwner.evaluate((element) => {
    element.scrollTop = 0;
  });
  await settleFrame(testPage);
}

async function setupRoots(
  { testPage, apiClient, seedData, backend }: Context,
  resources: Resources,
) {
  const gitEnv = makeGitEnv(backend.tmpDir);
  resources.dir = fs.mkdtempSync(path.join(backend.tmpDir, "changes-"));
  const dir = path.join(resources.dir, plugin);
  fs.mkdirSync(dir);
  const extraGit = new GitHelper(dir, gitEnv);
  extraGit.exec("git init -b main");
  extraGit.exec('git commit --allow-empty -m "Initial commit"');
  const extra = await apiClient.createRepository(seedData.workspaceId, dir, "main", {
    name: `${plugin}-${path.basename(resources.dir).slice(-6)}`,
    pull_before_worktree: false,
  });
  resources.repositoryId = extra.id;
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId, extra.id],
      executor_profile_id: seedData.worktreeExecutorProfileId,
    },
  );
  resources.taskId = task.id;
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 45_000 });
  await expect
    .poll(async () => (await apiClient.getTaskEnvironment(task.id))?.status)
    .toBe("ready");
  const trees = (await apiClient.getTaskEnvironment(task.id))?.repos ?? [];
  expect(trees).toHaveLength(2);
  const repos = [seedData.repositoryId, extra.id].map((id) => {
    const tree = trees.find((item) => item.repository_id === id);
    if (!tree?.worktree_path) throw new Error("Missing task worktree");
    return new GitHelper(tree.worktree_path, gitEnv);
  });
  for (const [index, git] of repos.entries()) {
    git.createFile(sharedPath, `export const count = ${index};\n`);
    git.stageAll();
    git.commit("Record usage history");
    for (let commitIndex = 0; commitIndex < 12; commitIndex += 1) {
      git.createFile(`history/entry-${commitIndex}.txt`, `Root ${index} history ${commitIndex}\n`);
      git.stageAll();
      git.commit(`Historical change ${commitIndex + 1}`);
    }
  }
  repos[0].modifyFile(sharedPath, "export const count = 10;\n");
  repos[0].stageAll();
  repos[0].modifyFile(sharedPath, "export const count = 11;\n");
  return { task, repos, extra, session };
}

async function linkPullRequests(context: Context, roots: Awaited<ReturnType<typeof setupRoots>>) {
  const { apiClient, seedData } = context;
  await apiClient.mockGitHubSetUser("contributor");
  for (const [index, repository_id] of [seedData.repositoryId, roots.extra.id].entries()) {
    const repo = index ? plugin : "core";
    const pr_number = index ? 22 : 5987;
    await apiClient.mockGitHubAssociateTaskPR({
      task_id: roots.task.id,
      workspace_id: seedData.workspaceId,
      repository_id,
      owner: "sample",
      repo,
      pr_number,
      pr_url: `https://github.com/sample/${repo}/pull/${pr_number}`,
      pr_title: title,
      head_branch: roots.repos[index].exec("git branch --show-current").trim(),
      base_branch: "main",
      author_login: "contributor",
      state: "open",
      mergeable_state: index ? "draft" : "clean",
    });
  }
}

async function openPRLink(page: Page, link: Locator, mobile: boolean) {
  const href = await link.getAttribute("href");
  const opened = page.waitForEvent("popup", { timeout: 10000 });
  if (mobile) await link.tap();
  else await link.press("Enter");
  const popup = await opened;
  await popup.waitForLoadState("domcontentloaded");
  expect(popup.url()).toBe(href);
  await popup.close();
}

async function checkOverflow(
  context: Context,
  roots: Awaited<ReturnType<typeof setupRoots>>,
  mobile: boolean,
) {
  const { testPage, apiClient, seedData, prCapture } = context;
  const head_branch = roots.repos[1].exec("git branch --show-current").trim();
  for (let pr_number = 23; pr_number <= 37; pr_number++) {
    await apiClient.mockGitHubAssociateTaskPR({
      task_id: roots.task.id,
      workspace_id: seedData.workspaceId,
      repository_id: roots.extra.id,
      owner: "sample",
      repo: plugin,
      pr_number,
      pr_url: `https://github.com/sample/${plugin}/pull/${pr_number}`,
      pr_title: `Update usage report ${pr_number}`,
      head_branch,
      base_branch: "main",
      author_login: "contributor",
      state: ["merged", "closed"][pr_number - 23] ?? "open",
    });
  }
  await testPage.reload();
  if (mobile) await roots.session.waitForLoad();
  else await roots.session.waitForDockviewReady();
  const panel = await openPanel(context, roots.session, mobile);
  const primary = panel
    .getByTestId(groupId)
    .filter({ has: testPage.locator('a[href$="/pull/5987"]') })
    .getByTestId(header);
  await expect(primary).toBeVisible({ timeout: 20_000 });
  if ((await primary.getAttribute("aria-expanded")) === "true") await primary.click();
  const toggle = panel.getByTestId(header).filter({ hasText: plugin });
  if (mobile) {
    await scrollUntilVisible(testPage, panel.getByTestId("changes-panel-scroll-owner"), toggle);
  }
  const row = toggle.locator("..");
  if (!mobile) await resizeChangesDockToWidth(testPage, panel, 360);
  const more = row.getByRole("button", { name: /\+\d+/ });
  await expect(more).toBeVisible({ timeout: 20000 });
  const links = row.getByRole("link");
  const count = await links.count();
  expect(count).toBeGreaterThan(0);
  await expect(more).toHaveText("+" + (16 - count));
  expect(await row.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
  expect((await row.boundingBox())!.height).toBe(mobile ? 44 : 32);
  if (mobile) {
    for (const control of [more, ...(await links.all())]) {
      const box = (await control.boundingBox())!;
      expect(Math.min(box.width, box.height)).toBeGreaterThanOrEqual(44);
    }
  }
  await prCapture.screenshot("links-inline", { locator: panel });
  const expanded = await toggle.getAttribute("aria-expanded");
  const urls = await links.evaluateAll((items) => items.map((a) => a.getAttribute("href")));
  if (mobile) await more.tap();
  else await more.press("Enter");
  const menu = testPage.getByRole("menu");
  await expect(menu).toBeVisible();
  const extra = await menu
    .locator("a")
    .evaluateAll((items) => items.map((a) => a.getAttribute("href")));
  expect([...urls, ...extra].sort()).toEqual(
    Array.from({ length: 16 }, (_, i) => `https://github.com/sample/${plugin}/pull/${22 + i}`),
  );
  await prCapture.screenshot("links-menu");
  await testPage.keyboard.press("Escape");
  await expect(menu).toBeHidden();
  await expect(more).toBeFocused();
  await expect(toggle).toHaveAttribute("aria-expanded", expanded!);
  if (!mobile) {
    await testPage.keyboard.press("Shift+Tab");
    await expect(links.last()).toBeFocused();
    await resizeChangesDockToWidth(testPage, panel, 194);
    await expect.poll(() => links.count()).toBeLessThan(count);
    await expect(toggle).toBeFocused();
    await resizeChangesDockToWidth(testPage, panel, 450);
    await expect.poll(() => links.count()).toBeGreaterThan(count);
  }
  await prCapture.screenshot("links-recovered", { locator: panel });
  await testPage
    .context()
    .route("https://github.com/sample/**", (route) =>
      route.fulfill({ status: 200, body: "Pull request" }),
    );
  await openPRLink(testPage, links.first(), mobile);
  if (mobile) await more.tap();
  else await more.press("Enter");
  await openPRLink(testPage, menu.locator("a").first(), mobile);
  await expect(toggle).toHaveAttribute("aria-expanded", expanded!);

  // The modal menu temporarily hides the row from role locators.
  await expect(menu).toBeHidden();
  await expect(more).toBeFocused();
  await expect(links.first()).toBeVisible();
  const inlineURLs = new Set(
    await links.evaluateAll((items) => items.map((a) => a.getAttribute("href"))),
  );
  const hiddenPRs = (await apiClient.listTaskPRs(roots.task.id)).filter(
    (pr) => pr.repo === plugin && !inlineURLs.has(pr.pr_url),
  );
  expect(hiddenPRs.length).toBeGreaterThan(0);
  for (const pr of hiddenPRs) {
    const response = await apiClient.rawRequest(
      "DELETE",
      `/api/v1/github/task-prs/${encodeURIComponent(pr.id)}?workspace_id=${encodeURIComponent(seedData.workspaceId)}`,
    );
    expect(response.ok).toBe(true);
  }
  await expect.poll(() => links.count(), { timeout: 15_000 }).toBe(inlineURLs.size);
  await expect(more).toHaveCount(0);
  await expect(toggle).toBeFocused();
}

async function checkAlignment(primary: Locator) {
  const toggle = primary.getByTestId(header);
  const icon = (await toggle.locator("svg").boundingBox())!;
  const name = (await toggle.locator("span").first().boundingBox())!;
  for (const id of [
    "staged-files-section-collapse-toggle",
    "unstaged-files-section-collapse-toggle",
    "commits-section-collapse-toggle",
  ]) {
    const section = primary.getByTestId(id);
    const dot = (await section.locator("../../..").locator(".rounded-full").first().boundingBox())!;
    expect(Math.abs(icon.x + icon.width / 2 - dot.x - dot.width / 2)).toBeLessThanOrEqual(1);
    expect(Math.abs(name.x - (await section.boundingBox())!.x)).toBeLessThanOrEqual(1);
  }
}

async function openPanel(context: Context, session: SessionPage, mobile: boolean) {
  if (mobile) await switchMobileTaskView(context.testPage, /Changes$/);
  else await session.clickTab("Changes");
  const panel = mobile ? context.testPage.getByTestId("mobile-changes-panel") : session.changes;
  if (mobile) await scrollChangesToTop(panel);
  return panel;
}

async function scrollChangesToTop(panel: Locator) {
  await panel.getByTestId("changes-panel-scroll-owner").evaluate((element) => {
    element.scrollTop = 0;
  });
}

async function checkRecovery(
  context: Context,
  panel: Locator,
  git: GitHelper,
  mobile: boolean,
  watcher: ReturnType<typeof watchWs>,
) {
  const group = panel.getByTestId(groupId).filter({ has: context.testPage.getByTestId(staged) });
  const commits = group.getByTestId("commits-section-collapse-toggle");
  await expect(commits).toHaveAttribute("aria-expanded", "false");
  await commits.click();
  await panel.getByRole("button", { name: "Search files", exact: true }).click();
  await panel.getByPlaceholder("Search files...").fill("history");
  await panel.getByRole("button", { name: "Close search" }).click();
  if (mobile) await scrollChangesToTop(panel);
  await expect(commits).toHaveAttribute("aria-expanded", "true");
  await context.testPage.mouse.move(0, 0);
  await context.testPage.keyboard.press("Escape");
  await expect(context.testPage.getByRole("tooltip")).toHaveCount(0);
  await context.prCapture.screenshot("pending");
  const lock = git.exec("git rev-parse --absolute-git-dir").trim() + "/index.lock";
  fs.writeFileSync(lock, "", { flag: "wx" });
  try {
    await group.getByTestId(unstaged).getByTestId("repo-group-action").click();
    await expect(context.testPage.getByText(/Stage all.*failed/i).first()).toBeVisible({
      timeout: 15_000,
    });
    expect(git.exec("git status --porcelain")).toContain("MM ");
    await context.prCapture.screenshot("failure");
  } finally {
    fs.unlinkSync(lock);
  }
  const stageResponse = watcher.waitForResponse("worktree.stage", {
    requestWhere: (payload) => Array.isArray(payload.paths) && payload.paths.length === 0,
  });
  await group.getByTestId(unstaged).getByTestId("repo-group-action").click();
  await expect((await stageResponse).payload).toMatchObject({ success: true });
  await expect.poll(() => git.exec("git status --porcelain")).toContain("M  ");
  const stagedGroup = group.getByTestId(staged);
  const unstageResponse = watcher.waitForResponse("worktree.unstage", {
    requestWhere: (payload) =>
      mobile
        ? Array.isArray(payload.paths) && payload.paths.includes(sharedPath)
        : Array.isArray(payload.paths) && payload.paths.length === 0,
  });
  if (mobile) {
    await stagedGroup.getByRole("button", { name: "Show more actions", exact: true }).first().tap();
    const unstage = context.testPage.getByRole("menuitem", { name: "Unstage file" });
    await expect(unstage).toBeVisible();
    await expect(unstage).toBeEnabled();
    await unstage.tap();
  } else await stagedGroup.getByTestId("repo-group-secondary-action").click();
  await expect((await unstageResponse).payload).toMatchObject({ success: true });
  await expect.poll(() => git.exec("git status --porcelain")).toContain(" M ");
}

async function checkRoots(context: Context, panel: Locator, mobile: boolean) {
  const groups = panel.getByTestId(groupId);
  const primary = groups.filter({ has: context.testPage.locator('a[href$="/pull/5987"]') });
  const secondary = groups.filter({ hasText: plugin });
  await expect(primary.getByRole("link", { name: /5987.*Open/i })).toBeVisible({ timeout: 20_000 });
  await expect(secondary.locator('a[href$="/pull/22"]')).toBeVisible();
  await expect(primary.getByTestId(unstaged)).toBeVisible();
  await expect(primary.getByTestId(staged)).toBeVisible();
  await expect(secondary.getByTestId(unstaged)).toBeVisible();
  await checkAlignment(primary);
  const label = primary.getByTestId(header).locator("span").first();
  const dir = mobile
    ? primary.getByTitle("src/usage").first()
    : primary.locator('[data-testid^="tree-dir-"] span').first();
  expect((await dir.boundingBox())!.x).toBeGreaterThan((await label.boundingBox())!.x);
  await primary.getByTestId("commits-section-collapse-toggle").click();
  const scrollOwner = panel.getByTestId("changes-panel-scroll-owner");
  const secondaryCommits = secondary.getByTestId("commits-section-collapse-toggle");
  await scrollUntilVisible(context.testPage, scrollOwner, secondaryCommits);
  if ((await secondaryCommits.getAttribute("aria-expanded")) === "false") {
    await secondaryCommits.click();
  }
  await expect(secondaryCommits).toHaveAttribute("aria-expanded", "true");
  await checkTimelineLayout(context, panel, primary, secondary, mobile);
  await context.prCapture.screenshot("recovered");
  await primary.getByTestId("commits-section-collapse-toggle").click();
  const toggle = primary.getByTestId(header);
  const initialHeaderBox = await toggle.boundingBox();
  const initialSectionBox = await primary.getByTestId(staged).boundingBox();
  expect(initialHeaderBox).not.toBeNull();
  expect(initialSectionBox).not.toBeNull();
  const initialExpandedContentOffset =
    initialSectionBox!.y - (initialHeaderBox!.y + initialHeaderBox!.height);
  if (mobile) await toggle.tap();
  else await toggle.press("Enter");
  await expect(primary.getByTestId(unstaged)).toHaveCount(0);
  await expect(secondary.getByTestId(unstaged)).toBeVisible();
  await expectFlushHeaders(toggle, secondary.getByTestId(header));
  await context.prCapture.screenshot("root-gap-mixed", { locator: panel });
  await secondary.getByTestId(header).click();
  await expect(secondary.getByTestId(unstaged)).toHaveCount(0);
  await expectFlushHeaders(toggle, secondary.getByTestId(header));
  await context.prCapture.screenshot("root-gap-collapsed", { locator: panel });
  await secondary.getByTestId(header).click();
  await context.prCapture.screenshot("collapsed");
  await toggle.click();
  await expect(primary.getByTestId(staged)).toBeVisible();
  const restoredHeaderBox = await toggle.boundingBox();
  const restoredSectionBox = await primary.getByTestId(staged).boundingBox();
  expect(restoredHeaderBox).not.toBeNull();
  expect(restoredSectionBox).not.toBeNull();
  expect(restoredSectionBox!.y - (restoredHeaderBox!.y + restoredHeaderBox!.height)).toBeCloseTo(
    initialExpandedContentOffset,
    0,
  );
  if (mobile) {
    const scope = primary.getByTestId(staged);
    const folder = scope.getByTestId("staged-files-section-collapse-toggle");
    const file = scope.getByTitle(sharedPath, { exact: true });
    const box = (await folder.boundingBox())!;
    expect(box.height).toBe(44);
    expect((await scope.boundingBox())!.height).toBe(44);
    expect((await file.boundingBox())!.y).toBeCloseTo(box.y, 0);
    await folder.tap();
    await expect(file).toHaveCount(0);
    await folder.tap();
    await expect(file).toBeVisible();
  }
  await context.prCapture.screenshot("root-gap-restored", { locator: panel });
  await context.prCapture.screenshot("expanded");
  await checkDiff(context.testPage, secondary, mobile, 21);
  await checkDiff(context.testPage, primary, mobile, 12);
  return primary;
}

async function checkDiff(page: Page, group: Locator, mobile: boolean, value: number) {
  const file = group.getByTestId(unstaged).getByText("history.ts", { exact: true });
  if (mobile) await file.tap();
  else await file.click();
  await waitForDiffText(page, "count = " + value, 15_000);
  if (mobile) {
    await page.keyboard.press("Escape");
    await expect(page.getByText("File Changes")).toBeHidden();
  }
}

export async function exerciseRepositoryChanges(context: Context, mobile: boolean) {
  const { testPage, apiClient } = context;
  await testPage.emulateMedia({ colorScheme: "dark" });
  const layout = (await apiClient.getUserSettings()).settings.changes_panel_layout;
  await apiClient.saveUserSettings({ changes_panel_layout: "tree" });
  const resources: Resources = {};
  const watcher = watchWs(testPage);
  try {
    const roots = await setupRoots(context, resources);
    const [first, second] = roots.repos;
    const otherHead = second.getCurrentSha();
    const firstHead = first.getCurrentSha();
    const pending = await openPanel(context, roots.session, mobile);
    await expect(pending.getByTestId(groupId)).toHaveCount(2, { timeout: 30_000 });
    await checkRecovery(context, pending, first, mobile, watcher);
    expect(second.getCurrentSha()).toBe(otherHead);
    expect(second.exec("git status --porcelain")).toBe("");
    second.modifyFile(sharedPath, "export const count = 21;\n");
    first.stageAll();
    first.modifyFile(sharedPath, "export const count = 12;\n");
    await linkPullRequests(context, roots);
    await testPage.reload();
    await roots.session.waitForLoad();
    const panel = await openPanel(context, roots.session, mobile);
    const primary = await checkRoots(context, panel, mobile);
    await primary.getByTestId(unstaged).getByTestId("repo-group-action").click();
    await expect(primary.getByTestId(unstaged)).toHaveCount(0);
    expect(second.exec("git status --porcelain")).toContain(" M ");
    await primary.getByTestId(staged).getByTestId("repo-group-action").click();
    await testPage.getByTestId("commit-title-input").fill("Update the usage counter");
    await testPage.getByRole("dialog").getByRole("button", { name: "Commit", exact: true }).click();
    await expect.poll(() => first.getCurrentSha(), { timeout: 20_000 }).not.toBe(firstHead);
    expect(first.exec("git status --porcelain")).toBe("");
    expect(second.getCurrentSha()).toBe(otherHead);
    expect(second.exec("git status --porcelain")).toContain(" M ");
    if (!mobile) await checkNarrowDockCommitGeometry(testPage, context.prCapture, panel, primary);
    await checkOverflow(context, roots, mobile);
  } finally {
    try {
      if (resources.taskId)
        await apiClient.deleteTask(resources.taskId, { discardWorktreeChanges: true });
      if (resources.repositoryId) await apiClient.deleteRepository(resources.repositoryId);
      if (resources.dir) fs.rmSync(resources.dir, { recursive: true, force: true });
    } finally {
      await apiClient.mockGitHubReset();
      if (layout) await apiClient.saveUserSettings({ changes_panel_layout: layout });
    }
  }
}
