import { test, expect } from "../../fixtures/test-base";
import { KanbanPage } from "../../pages/kanban-page";
import { SessionPage } from "../../pages/session-page";
import type { ApiClient } from "../../helpers/api-client";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { dwell } from "../../helpers/causal-waits";
import { PrAssetCapture } from "../../helpers/pr-asset-capture";
import {
  expectConflictCornerGeometry,
  expectPRProgressRing,
} from "../../helpers/pr-badge-geometry";
import { mixedPRChecks, publishSelectedPRChecks } from "../../helpers/pr-checks";

const OWNER = "acme";

type SeedResult = {
  workflowId: string;
  workingStepId: string;
  doneStepId: string;
  taskId: string;
};

async function mutedBackgroundColor(page: import("@playwright/test").Page): Promise<string> {
  return page.evaluate(() => {
    const sample = document.createElement("div");
    sample.className = "bg-muted";
    document.body.append(sample);
    const color = getComputedStyle(sample).backgroundColor;
    sample.remove();
    return color;
  });
}

async function foregroundColor(page: import("@playwright/test").Page): Promise<string> {
  return page.evaluate(() => {
    const sample = document.createElement("div");
    sample.className = "text-foreground";
    document.body.append(sample);
    const color = getComputedStyle(sample).color;
    sample.remove();
    return color;
  });
}

async function computedStyle(
  locator: import("@playwright/test").Locator,
  property: "backgroundColor" | "color",
): Promise<string> {
  return locator.evaluate(
    (element, styleProperty) => getComputedStyle(element)[styleProperty],
    property,
  );
}

/**
 * Stand up a workspace + workflow + task that reaches the Done column
 * immediately (auto-start + on_turn_complete moves it), mirroring
 * pr-topbar-popover.spec.ts.
 */
async function seedTask(
  apiClient: ApiClient,
  workspaceId: string,
  agentProfileId: string,
  repositoryId: string,
  title: string,
): Promise<SeedResult> {
  const workflow = await apiClient.createWorkflow(workspaceId, `${title} Workflow`);
  const inbox = await apiClient.createWorkflowStep(workflow.id, "Inbox", 0);
  const working = await apiClient.createWorkflowStep(workflow.id, "Working", 1);
  const done = await apiClient.createWorkflowStep(workflow.id, "Done", 2);

  await apiClient.updateWorkflowStep(working.id, {
    prompt: 'e2e:message("done")\n{{task_prompt}}',
    events: {
      on_enter: [{ type: "auto_start_agent" }],
      on_turn_complete: [{ type: "move_to_step", config: { step_id: done.id } }],
    },
  });

  await apiClient.saveUserSettings({
    workspace_id: workspaceId,
    workflow_filter_id: workflow.id,
    enable_preview_on_click: false,
  });

  await apiClient.mockGitHubReset();
  await apiClient.mockGitHubSetUser("test-user");

  const task = await apiClient.createTask(workspaceId, title, {
    workflow_id: workflow.id,
    workflow_step_id: inbox.id,
    agent_profile_id: agentProfileId,
    repository_ids: [repositoryId],
  });

  return {
    workflowId: workflow.id,
    workingStepId: working.id,
    doneStepId: done.id,
    taskId: task.id,
  };
}

/** Associate two open PRs with the task: web#42 failing, api#77 all green. */
async function associateTwoPRs(apiClient: ApiClient, workspaceId: string, taskId: string) {
  await apiClient.mockGitHubAssociateTaskPR({
    workspace_id: workspaceId,
    task_id: taskId,
    owner: OWNER,
    repo: "web",
    pr_number: 42,
    pr_url: `https://github.com/${OWNER}/web/pull/42`,
    pr_title: "Failing web PR",
    head_branch: "feat/web",
    base_branch: "main",
    author_login: "test-user",
    state: "open",
    checks_state: "failure",
    checks_total: 6,
    checks_passing: 4,
    review_state: "changes_requested",
    review_count: 1,
  });
  await apiClient.mockGitHubAssociateTaskPR({
    workspace_id: workspaceId,
    task_id: taskId,
    owner: OWNER,
    repo: "api",
    pr_number: 77,
    pr_url: `https://github.com/${OWNER}/api/pull/77`,
    pr_title: "Green api PR",
    head_branch: "feat/api",
    base_branch: "main",
    author_login: "test-user",
    state: "open",
    checks_state: "success",
    checks_total: 4,
    checks_passing: 4,
    review_state: "approved",
    review_count: 2,
    required_reviews: 2,
    mergeable_state: "clean",
  });
}

type StatusPRFixture = {
  repo: string;
  number: number;
  title?: string;
  checksState?: string;
  checksTotal?: number;
  checksPassing?: number;
  reviewState?: string;
  reviewCount?: number;
  requiredReviews?: number;
  mergeableState?: string;
  hasMergeConflicts?: boolean;
};

async function associateStatusPR(
  apiClient: ApiClient,
  workspaceId: string,
  taskId: string,
  fixture: StatusPRFixture,
) {
  const {
    repo,
    number,
    title = `PR ${number}`,
    checksState = "success",
    checksTotal = 2,
    checksPassing = checksState === "success" ? checksTotal : 0,
    reviewState = "",
    reviewCount = 0,
    requiredReviews,
    mergeableState = "",
    hasMergeConflicts,
  } = fixture;
  await apiClient.mockGitHubAssociateTaskPR({
    workspace_id: workspaceId,
    task_id: taskId,
    owner: OWNER,
    repo,
    pr_number: number,
    pr_url: `https://github.com/${OWNER}/${repo}/pull/${number}`,
    pr_title: title,
    head_branch: `feature/${number}`,
    base_branch: "main",
    author_login: "test-user",
    state: "open",
    checks_state: checksState,
    checks_total: checksTotal,
    checks_passing: checksPassing,
    review_state: reviewState,
    review_count: reviewCount,
    ...(requiredReviews === undefined ? {} : { required_reviews: requiredReviews }),
    mergeable_state: mergeableState,
    ...(hasMergeConflicts === undefined ? {} : { has_merge_conflicts: hasMergeConflicts }),
  });
}

async function expectNumberOnlyTab(
  tab: import("@playwright/test").Locator,
  repo: string,
  number: number,
) {
  await expect(tab).toHaveAttribute("title", `${OWNER}/${repo} #${number}`);
  await expect(tab.getByText(repo)).toHaveCount(0);
  await expect(tab.getByText(`#${number}`, { exact: true })).toBeVisible();
  await expect(tab.locator("svg").first()).toBeVisible();
}

async function openTaskAndWait(
  testPage: import("@playwright/test").Page,
  apiClient: ApiClient,
  seed: SeedResult,
  title: string,
): Promise<SessionPage> {
  const kanban = new KanbanPage(testPage);
  await kanban.goto();
  await apiClient.moveTask(seed.taskId, seed.workflowId, seed.workingStepId);
  await expect(kanban.taskCardInColumn(title, seed.doneStepId)).toBeVisible({ timeout: 45_000 });
  await kanban.taskCardInColumn(title, seed.doneStepId).click();
  await expect(testPage).toHaveURL(/\/[st]\//, { timeout: 15_000 });
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  const primaryPRAccess =
    (testPage.viewportSize()?.width ?? 1280) < 768
      ? session.prStatusChip()
      : session.prTopbarButton();
  await expect(primaryPRAccess).toBeVisible({ timeout: 15_000 });
  return session;
}

async function openTwoPRSession(
  testPage: import("@playwright/test").Page,
  apiClient: ApiClient,
  seedData: import("../../fixtures/test-base").SeedData,
  title: string,
): Promise<SessionPage> {
  const seed = await seedTask(
    apiClient,
    seedData.workspaceId,
    seedData.agentProfileId,
    seedData.repositoryId,
    title,
  );
  await associateTwoPRs(apiClient, seedData.workspaceId, seed.taskId);
  return openTaskAndWait(testPage, apiClient, seed, title);
}

async function selectOnlyMissingPRFromAddPanel(
  testPage: import("@playwright/test").Page,
  session: SessionPage,
  itemTestId: string,
  openItemTestId: string,
) {
  const item = testPage.getByTestId(itemTestId);
  await expect(async () => {
    if ((await session.prDetailTab().count()) >= 2) return;

    // Linked-review refreshes can replace Radix menu content between the
    // visibility check and the click. Reopen the short-lived menu for each
    // bounded attempt and force the click once the missing row is visible.
    await testPage.keyboard.press("Escape").catch(() => undefined);
    await session.addPanelButton().click({ force: true });
    await expect(testPage.getByTestId("add-panel-pr-submenu")).toHaveCount(0);
    await expect(testPage.getByTestId(openItemTestId)).toHaveCount(0);
    await expect(item).toBeVisible({ timeout: 2_000 });
    await item.click({ force: true });
    // Dockview adds the keyed panel asynchronously after the menu closes. On
    // a loaded CI shard that can take longer than the menu interaction itself.
    // Keep the bounded menu retry, but give the panel its full readiness window
    // before retrying the click.
    await expect(session.prDetailTab()).toHaveCount(2, { timeout: 10_000 });
  }).toPass({ timeout: 30_000, intervals: [100, 250, 500] });
}

test.describe("Multi-PR CI popover", () => {
  test("aggregate warning and menu rows identify only the conflicted open PR", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const title = "Multi PR conflict warning";
    const seed = await seedTask(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    await associateTwoPRs(apiClient, seedData.workspaceId, seed.taskId);
    await apiClient.mockGitHubAssociateTaskPR({
      workspace_id: seedData.workspaceId,
      task_id: seed.taskId,
      owner: OWNER,
      repo: "web",
      pr_number: 42,
      pr_url: `https://github.com/${OWNER}/web/pull/42`,
      pr_title: "Failing web PR",
      head_branch: "feat/web",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      checks_state: "failure",
      review_state: "changes_requested",
      mergeable_state: "dirty",
      has_merge_conflicts: true,
    });
    const session = await openTaskAndWait(testPage, apiClient, seed, title);
    const badge = session.prTopbarButton();
    await expect(badge).toHaveAttribute("data-pr-count", "2");
    await expect(badge.getByTestId("pr-merge-conflict-warning")).toBeVisible();
    await expect(badge.getByTestId("pr-ci-bubble-failed")).toHaveCount(0);
    await expect(badge.locator("svg")).toHaveCount(3);
    await expect(badge).toHaveAttribute("aria-label", /Checks failed/);
    await expect(badge).toHaveAttribute("aria-label", /Conflicts/);

    await badge.click();
    const conflicted = testPage.getByTestId(`pr-topbar-menu-item-${OWNER}-web-42`);
    const passing = testPage.getByTestId(`pr-topbar-menu-item-${OWNER}-api-77`);
    await expect(conflicted.getByTestId("pr-merge-conflict-warning")).toBeVisible();
    await waitForFiniteAnimations(testPage.getByRole("menu"));
    await expectConflictCornerGeometry(conflicted, 16);
    await expect(passing.getByTestId("pr-merge-conflict-warning")).toHaveCount(0);
    await passing.click();
    await expect(session.prDetailPanel()).toBeVisible();
  });

  test("keeps combined conflict progress clear of the count and arrow", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await testPage.emulateMedia({ reducedMotion: "reduce" });
    const title = "Multi PR combined progress";
    const seed = await seedTask(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    await associateTwoPRs(apiClient, seedData.workspaceId, seed.taskId);
    await apiClient.mockGitHubAssociateTaskPR({
      workspace_id: seedData.workspaceId,
      task_id: seed.taskId,
      owner: OWNER,
      repo: "web",
      pr_number: 42,
      pr_url: `https://github.com/${OWNER}/web/pull/42`,
      pr_title: "Failing web PR",
      head_branch: "feat/web",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      checks_state: "failure",
      review_state: "changes_requested",
      mergeable_state: "dirty",
      has_merge_conflicts: true,
      head_sha: "multi-progress-head",
    });
    await publishSelectedPRChecks(apiClient, seedData.workspaceId, {
      owner: OWNER,
      repo: "web",
      pr_number: 42,
      checks: mixedPRChecks.map((check) => ({
        ...check,
        head_sha: "multi-progress-head",
      })),
    });
    const session = await openTaskAndWait(testPage, apiClient, seed, title);
    const badge = session.prTopbarButton();
    await expect(badge).toHaveAttribute("data-pr-count", "2");
    const conflict = badge.getByTestId("pr-merge-conflict-warning");
    await expect(conflict).toHaveAttribute("data-combined", "true");
    await expectPRProgressRing(badge, "static");
    await expect(badge.getByTestId("pr-ci-progress-ring")).toHaveClass(/text-red-500/);
    await expectConflictCornerGeometry(badge, 16);
    const count = badge.getByText("2 PRs", { exact: true });
    const chevron = badge.locator("svg.tabler-icon-chevron-down");
    await expect(count).toBeVisible();
    await expect(chevron).toBeVisible();
    const [cornerBounds, countBounds, chevronBounds] = await Promise.all([
      conflict.boundingBox(),
      count.boundingBox(),
      chevron.boundingBox(),
    ]);
    if (!cornerBounds || !countBounds || !chevronBounds) {
      throw new Error("Expected combined badge, PR count, and dropdown arrow bounds");
    }
    expect(cornerBounds.x + cornerBounds.width).toBeLessThanOrEqual(countBounds.x - 2);
    expect(countBounds.x + countBounds.width).toBeLessThanOrEqual(chevronBounds.x - 2);

    await badge.click();
    const menuItem = testPage.getByTestId(`pr-topbar-menu-item-${OWNER}-web-42`);
    const label = menuItem.getByText("web #42", { exact: true });
    await expect(label).toBeVisible();
    await waitForFiniteAnimations(testPage.getByRole("menu"));
    const menuCorner = menuItem.getByTestId("pr-merge-conflict-warning");
    await expect(menuCorner).toHaveAttribute("data-combined", "true");
    const [halo, text] = await Promise.all([menuCorner.boundingBox(), label.boundingBox()]);
    if (!halo || !text) throw new Error("Expected menu badge and repository label bounds");
    expect(halo.x + halo.width).toBeLessThanOrEqual(text.x - 2);
  });

  test("hover opens tabbed popover defaulting to the worst-status PR; tab switch swaps CI detail", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const title = "Multi Popover Tabs";
    const seed = await seedTask(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    await associateTwoPRs(apiClient, seedData.workspaceId, seed.taskId);
    for (const [repo, number, failed] of [
      ["web", 42, 2],
      ["api", 77, 0],
    ] as const) {
      await apiClient.mockGitHubSeedPRFeedback({
        owner: OWNER,
        repo,
        pr_number: number,
        checks: Array.from({ length: 4 + failed }, (_, index) => ({
          id: index + 1,
          name: `CI ${index + 1}`,
          status: "completed",
          conclusion: index < failed ? "failure" : "success",
        })),
      });
    }
    const session = await openTaskAndWait(testPage, apiClient, seed, title);

    await expect(session.prTopbarButton()).toHaveAttribute("data-pr-count", "2");
    await session.hoverPRTopbar();
    await expect(session.prTopbarPopoverAggregate()).toBeVisible({ timeout: 10_000 });

    // Default tab = worst status: failing web#42, not first-created green api#77.
    await expect(session.prMultiPopoverTab(OWNER, "web", 42)).toHaveAttribute(
      "data-active",
      "true",
    );
    await expect(session.prMultiPopoverTab(OWNER, "api", 77)).toHaveAttribute(
      "data-active",
      "false",
    );
    // Body shows the failing PR's bucket groups (failed group present).
    await expect(session.prCheckGroup("failed")).toBeVisible();

    // Switch to the green PR: failed group disappears, passed shows 4.
    await session.prMultiPopoverTab(OWNER, "api", 77).click();
    await expect(session.prMultiPopoverTab(OWNER, "api", 77)).toHaveAttribute(
      "data-active",
      "true",
    );
    await expect(session.prCheckGroup("failed")).toHaveCount(0);
    await expect(session.prCheckGroupCount("passed")).toHaveText("4");
  });

  // @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.1, AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.2, AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3
  test("active running PR wins over a conflicted draft before and after reload", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(120_000);
    const capture = new PrAssetCapture(testPage, testInfo.file, { captureKey: "draft-active" });
    const title = "Draft and active PR coherence";
    const seed = await seedTask(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    await associateStatusPR(apiClient, seedData.workspaceId, seed.taskId, {
      repo: "projects",
      number: 3920,
      title: "Draft project refactor",
      checksState: "success",
      mergeableState: "draft",
      hasMergeConflicts: true,
    });
    await associateStatusPR(apiClient, seedData.workspaceId, seed.taskId, {
      repo: "projects",
      number: 5953,
      title: "Active project update",
      checksState: "pending",
      checksTotal: 4,
      checksPassing: 1,
    });
    const session = await openTaskAndWait(testPage, apiClient, seed, title);

    const expectWinner = async () => {
      const sidebarIcon = session.prTaskIcon(seed.taskId);
      const topbar = session.prTopbarButton();
      await expect(sidebarIcon).toHaveAttribute("data-pr-count", "2");
      await expect(sidebarIcon.getByTestId("pr-ci-bubble-in-progress")).toBeVisible();
      await expect(sidebarIcon.getByTestId("pr-merge-conflict-warning")).toHaveCount(0);
      await expect(sidebarIcon).toHaveClass(/text-yellow-500/);
      await expect(topbar).toHaveAttribute("data-pr-count", "2");
      await expect(topbar.getByTestId("pr-ci-bubble-in-progress")).toBeVisible();
      await expect(topbar.getByTestId("pr-merge-conflict-warning")).toHaveCount(0);
      await expect(topbar.locator("span.relative").first()).toHaveClass(/text-yellow-500/);

      await session.hoverPRTopbar();
      const draftTab = session.prMultiPopoverTab(OWNER, "projects", 3920);
      const activeTab = session.prMultiPopoverTab(OWNER, "projects", 5953);
      await expect(activeTab).toHaveAttribute("aria-selected", "true");
      await expect(draftTab).toHaveAttribute("aria-selected", "false");
      await expect(draftTab.locator("span.relative").first()).toHaveClass(/text-muted-foreground/);
      await expect(draftTab.getByTestId("pr-merge-conflict-warning")).toBeVisible();
      await expect(activeTab.locator("span.relative").first()).toHaveClass(/text-yellow-500/);
      await expect(activeTab.getByTestId("pr-ci-bubble-in-progress")).toBeVisible();
      await expect(session.prPopoverPRLink()).toHaveAttribute(
        "href",
        "https://github.com/acme/projects/pull/5953",
      );
    };

    await expectWinner();
    await testPage.reload();
    const reloaded = new SessionPage(testPage);
    await reloaded.waitForLoad();
    await expectWinner();
    await capture.screenshot("desktop-draft-active-popover", {
      caption:
        "The active running PR drives the collapsed icon and selected tab while the draft tab keeps its own muted conflict glyph",
    });
    capture.flush();
  });

  // @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.4 and AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.1
  test("tabs show only the PR number at two and four PRs", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(120_000);
    const capture = new PrAssetCapture(testPage, testInfo.file, { captureKey: "long-tabs" });
    const title = "Long repository PR tabs";
    const seed = await seedTask(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    const fixtures: StatusPRFixture[] = [
      {
        repo: "platform-gst-apps-codebusters-web-dashboard",
        number: 1203,
        checksState: "failure",
        checksTotal: 3,
        checksPassing: 1,
      },
      {
        repo: "backend-shared-services-migration",
        number: 418,
        checksState: "pending",
        checksTotal: 4,
        checksPassing: 2,
      },
      {
        repo: "observability-workflow-health-monitoring",
        number: 55,
        checksState: "success",
        mergeableState: "dirty",
        hasMergeConflicts: true,
      },
      {
        repo: "design-system-component-registry",
        number: 92,
        checksState: "success",
        reviewState: "approved",
        reviewCount: 2,
        requiredReviews: 2,
        mergeableState: "clean",
      },
    ];
    for (const fixture of fixtures.slice(0, 2)) {
      await associateStatusPR(apiClient, seedData.workspaceId, seed.taskId, fixture);
    }
    const session = await openTaskAndWait(testPage, apiClient, seed, title);
    await session.hoverPRTopbar();
    const tabs = session.prMultiPopoverTabs();
    await expect(tabs.getByRole("tab")).toHaveCount(2);
    await expect(tabs).toHaveJSProperty("scrollWidth", await tabs.evaluate((el) => el.clientWidth));
    for (const fixture of fixtures.slice(0, 2)) {
      const tab = session.prMultiPopoverTab(OWNER, fixture.repo, fixture.number);
      await expectNumberOnlyTab(tab, fixture.repo, fixture.number);
    }

    for (const fixture of fixtures.slice(2)) {
      await associateStatusPR(apiClient, seedData.workspaceId, seed.taskId, fixture);
    }
    await expect(tabs.getByRole("tab")).toHaveCount(4);
    await expect
      .poll(() => tabs.evaluate((element) => element.scrollWidth <= element.clientWidth))
      .toBe(true);
    for (const fixture of fixtures) {
      const tab = session.prMultiPopoverTab(OWNER, fixture.repo, fixture.number);
      await expectNumberOnlyTab(tab, fixture.repo, fixture.number);
    }
    await expect(
      session
        .prMultiPopoverTab(OWNER, fixtures[0].repo, fixtures[0].number)
        .getByTestId("pr-ci-bubble-failed"),
    ).toBeVisible();
    await expect(
      session
        .prMultiPopoverTab(OWNER, fixtures[1].repo, fixtures[1].number)
        .getByTestId("pr-ci-bubble-in-progress"),
    ).toBeVisible();
    await expect(
      session
        .prMultiPopoverTab(OWNER, fixtures[2].repo, fixtures[2].number)
        .getByTestId("pr-merge-conflict-warning"),
    ).toBeVisible();
    await capture.screenshot("desktop-long-repository-tabs-four", {
      caption: "Four PRs from long repository names as number-only pills with status glyphs",
    });

    await testPage.keyboard.press("Escape");
    await expect(session.prTopbarPopover()).toBeHidden();
    for (const width of [767, 769]) {
      await testPage.setViewportSize({ width, height: 600 });
      await session.hoverPRChip();
      const responsiveTabs = testPage.getByRole("tablist", { name: "Pull requests" });
      const multiPopover = responsiveTabs.locator(
        "xpath=ancestor::*[@data-testid='pr-multi-popover'][1]",
      );
      await expect(responsiveTabs.getByRole("tab")).toHaveCount(4);
      const responsiveStyle = await responsiveTabs.evaluate((element) => {
        const style = getComputedStyle(element);
        const bounds = element.getBoundingClientRect();
        return {
          height: Number.parseFloat(style.height),
          maxHeight: style.maxHeight,
          right: bounds.right,
          scrollWidth: element.scrollWidth,
          clientWidth: element.clientWidth,
        };
      });
      if (width === 767) {
        expect(responsiveStyle.maxHeight).toBe("none");
        expect(responsiveStyle.height).toBeLessThanOrEqual(120);
      } else {
        expect(responsiveStyle.maxHeight).toBe("96px");
        expect(responsiveStyle.height).toBeLessThanOrEqual(96);
      }
      expect(responsiveStyle.right).toBeLessThanOrEqual(width);
      expect(responsiveStyle.scrollWidth - responsiveStyle.clientWidth).toBe(0);
      await expect(multiPopover.getByTestId("pr-popover-pr-link")).toBeVisible();
      await expect(multiPopover.getByTestId("pr-popover-menu")).toBeVisible();
      await capture.screenshot(`desktop-multi-pr-tabs-${width}px`, {
        caption: `${width}px fine-pointer multi-PR popover with bounded tabs, no horizontal overflow, and the selected PR actions menu visible`,
      });
      await testPage.keyboard.press("Escape");
      await expect(responsiveTabs).toBeHidden();
    }
    capture.flush();
  });

  test("chat-input chip aggregates multiple PRs and opens the tabbed popover", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const title = "Multi Popover Chip";
    const seed = await seedTask(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    await associateTwoPRs(apiClient, seedData.workspaceId, seed.taskId);
    const session = await openTaskAndWait(testPage, apiClient, seed, title);

    const chip = session.prStatusChip();
    await expect(chip).toBeVisible();
    await expect(chip).toHaveAttribute("data-pr-count", "2");
    // web#42 is failing, so the aggregate (worst-of) status is failed.
    await expect(chip).toHaveAttribute("data-status", "failed");

    await chip.hover();
    await expect(session.prTopbarPopoverAggregate()).toBeVisible({ timeout: 10_000 });
    await expect(session.prMultiPopoverTab(OWNER, "web", 42)).toHaveAttribute(
      "data-active",
      "true",
    );
  });

  test("unlinks the selected PR from the actions menu, recovers from failure, and persists after reload", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(120_000);
    const capture = new PrAssetCapture(testPage, testInfo.file, { captureKey: "header-unlink" });
    const title = "Multi Popover Unlink";
    const seed = await seedTask(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    await associateTwoPRs(apiClient, seedData.workspaceId, seed.taskId);
    const session = await openTaskAndWait(testPage, apiClient, seed, title);

    await session.hoverPRTopbar();
    const tabs = session.prMultiPopoverTabs();
    const selectedTab = session.prMultiPopoverTab(OWNER, "api", 77);
    await selectedTab.click();
    await expect(selectedTab).toHaveAttribute("aria-selected", "true");
    const removeAPI = session.prMultiPopoverRemove(OWNER, "api", 77);
    const openPR = session.prPopoverPRLink();
    const actions = session.prPopoverActions();
    await expect(actions).toBeVisible();
    await expect(openPR).toHaveAttribute("href", "https://github.com/acme/api/pull/77");
    await expect(tabs.locator('[data-testid^="pr-popover-remove-"]')).toHaveCount(0);
    await expect(removeAPI).toHaveCount(0);

    let releaseDelete!: () => void;
    let notifyDeleteStarted!: () => void;
    const deleteGate = new Promise<void>((resolve) => {
      releaseDelete = resolve;
    });
    const deleteStarted = new Promise<void>((resolve) => {
      notifyDeleteStarted = resolve;
    });
    let deleteAttempts = 0;
    await testPage.route("**/api/v1/github/task-prs/*", async (route) => {
      if (route.request().method() !== "DELETE") return route.continue();
      deleteAttempts += 1;
      if (deleteAttempts === 1) {
        return route.fulfill({
          status: 503,
          contentType: "application/json",
          body: JSON.stringify({ error: "temporary unlink failure" }),
        });
      }
      notifyDeleteStarted();
      await deleteGate;
      await route.continue();
    });
    await waitForFiniteAnimations(session.prTopbarPopoverAggregate());
    await capture.screenshot("desktop-pr-header-unlink", {
      caption: "Desktop multi-PR popover with the selected PR actions menu beside Open PR",
    });

    const failedDeleteResponse = testPage.waitForResponse((response) => {
      const request = response.request();
      return (
        request.method() === "DELETE" &&
        new URL(response.url()).pathname.startsWith("/api/v1/github/task-prs/") &&
        response.status() === 503
      );
    });
    await actions.click();
    await removeAPI.click();
    await failedDeleteResponse;
    await expect(testPage.getByTestId("toast-message")).toContainText(
      "Failed to unlink pull request",
    );
    await expect(selectedTab).toHaveAttribute("aria-selected", "true");
    await actions.click();
    await expect(removeAPI).toBeEnabled();
    await removeAPI.click();
    await deleteStarted;
    await expect(actions.locator("svg")).toHaveClass(/animate-spin/);
    const successfulDeleteResponse = testPage.waitForResponse((response) => {
      const request = response.request();
      return (
        request.method() === "DELETE" &&
        new URL(response.url()).pathname.startsWith("/api/v1/github/task-prs/") &&
        response.ok()
      );
    });
    releaseDelete();
    await successfulDeleteResponse;

    // Removing the selected association collapses the multi-PR control to the
    // remaining PR and returns focus to its trigger.
    await expect(session.prTopbarButton()).toHaveAttribute("data-pr-number", "42");
    await expect(session.prTopbarButton()).toBeFocused();
    await expect(session.prMultiPopoverRemove(OWNER, "api", 77)).toHaveCount(0);
    await testPage.unroute("**/api/v1/github/task-prs/*");

    // The tombstone is persisted in Kandev, so a fresh page load does not
    // resurrect the removed PR association.
    await testPage.reload();
    const reloaded = new SessionPage(testPage);
    await reloaded.waitForLoad();
    await expect(reloaded.prTopbarButton()).toHaveAttribute("data-pr-number", "42");
    capture.flush();
  });

  test("keeps the actions menu beside Open PR without adding tab actions", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const title = "Multi Popover Unlink Geometry";
    const seed = await seedTask(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    await associateTwoPRs(apiClient, seedData.workspaceId, seed.taskId);
    const session = await openTaskAndWait(testPage, apiClient, seed, title);
    await session.hoverPRTopbar();

    const activeTab = session.prMultiPopoverTab(OWNER, "web", 42);
    const tabs = session.prMultiPopoverTabs();
    const actions = session.prPopoverActions();
    const openPR = session.prPopoverPRLink();
    // Precondition only: this test measures geometry, not which tab opens by default.
    await activeTab.click();
    await expect(activeTab).toHaveAttribute("aria-selected", "true");
    await expect(tabs.getByRole("button")).toHaveCount(0);
    await testPage.evaluate(() => document.fonts.ready);
    await waitForFiniteAnimations(session.prTopbarPopoverAggregate());
    const [actionsBox, openBox] = await Promise.all([actions.boundingBox(), openPR.boundingBox()]);
    expect(actionsBox).not.toBeNull();
    expect(openBox).not.toBeNull();
    expect(actionsBox!.width).toBeGreaterThan(24);
    expect(actionsBox!.width).toBeLessThan(29);
    expect(actionsBox!.height).toBeGreaterThan(24);
    expect(actionsBox!.height).toBeLessThan(29);
    expect(actionsBox!.x).toBeGreaterThanOrEqual(openBox!.x + openBox!.width - 1);
  });

  test("tab context menu keeps the popover open and unlinks down to a single PR", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const session = await openTwoPRSession(
      testPage,
      apiClient,
      seedData,
      "Multi Popover Context Menu",
    );
    await session.hoverPRTopbar();
    const otherTab = session.prMultiPopoverTab(OWNER, "api", 77);
    await otherTab.click({ button: "right" });
    const unlinkOther = session.prMultiPopoverRemove(OWNER, "api", 77);
    await expect(unlinkOther).toBeVisible();
    await unlinkOther.hover();
    await dwell(
      testPage,
      400,
      "negative-assertion",
      "the popover must outlive its pointer close delay while its menu is open",
    );
    await expect(session.prTopbarPopoverAggregate()).toBeVisible();
    await unlinkOther.click();
    await expect(session.prTopbarButton()).toHaveAttribute("data-pr-number", "42");

    // One linked PR: no pill row, and the same menu still unlinks it.
    await testPage.mouse.move(0, 0);
    await session.hoverPRTopbar();
    await expect(session.prMultiPopoverTabs()).toHaveCount(0);
    await testPage.getByTestId("pr-popover-menu").click();
    await dwell(
      testPage,
      400,
      "negative-assertion",
      "a resting pointer must not let the popover close under its open actions menu",
    );
    await expect(session.prMultiPopoverRemove(OWNER, "web", 42)).toBeVisible();
    await session.prMultiPopoverRemove(OWNER, "web", 42).click();
    await expect(session.prTopbarButton()).toHaveCount(0);
  });

  test("clicking the multi-PR button still opens the dropdown with per-PR rows", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const title = "Multi Popover Dropdown";
    const seed = await seedTask(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    await associateTwoPRs(apiClient, seedData.workspaceId, seed.taskId);
    const session = await openTaskAndWait(testPage, apiClient, seed, title);

    await session.prTopbarButton().click();
    await expect(testPage.getByTestId(`pr-topbar-menu-item-${OWNER}-web-42`)).toBeVisible();
    await expect(testPage.getByTestId(`pr-topbar-menu-item-${OWNER}-api-77`)).toBeVisible();
  });

  test("uses neutral hover surfaces without recoloring PR status icons", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const title = "Multi Popover Neutral States";
    const seed = await seedTask(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    await associateTwoPRs(apiClient, seedData.workspaceId, seed.taskId);
    const session = await openTaskAndWait(testPage, apiClient, seed, title);
    const expectedMuted = await mutedBackgroundColor(testPage);
    const expectedForeground = await foregroundColor(testPage);

    await session.hoverPRTopbar();
    const inactiveChip = session.prMultiPopoverTab(OWNER, "api", 77);
    const inactiveChipIcon = inactiveChip.locator("svg");
    const chipIconColor = await computedStyle(inactiveChipIcon, "color");
    await inactiveChip.hover();
    await expect.poll(() => computedStyle(inactiveChip, "backgroundColor")).toBe(expectedMuted);
    expect(await computedStyle(inactiveChipIcon, "color")).toBe(chipIconColor);

    await session.prTopbarButton().click();
    const dropdownRow = testPage.getByTestId(`pr-topbar-menu-item-${OWNER}-web-42`);
    const dropdownIcon = dropdownRow.locator("svg").first();
    const dropdownSecondaryCopy = dropdownRow.getByText("Failing web PR");
    const dropdownIconColor = await computedStyle(dropdownIcon, "color");
    await dropdownRow.focus();
    await expect.poll(() => computedStyle(dropdownRow, "backgroundColor")).toBe(expectedMuted);
    await expect.poll(() => computedStyle(dropdownSecondaryCopy, "color")).toBe(expectedForeground);
    expect(await computedStyle(dropdownIcon, "color")).toBe(dropdownIconColor);
  });

  test('selecting a different PR from the "+" add-panel menu opens its own tab', async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const title = "Multi Popover Add Panel Tabs";
    const seed = await seedTask(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    await associateTwoPRs(apiClient, seedData.workspaceId, seed.taskId);
    const session = await openTaskAndWait(testPage, apiClient, seed, title);

    // The layout-owned canonical panel follows the primary/first-associated PR (web#42).
    await expect(session.prDetailTab()).toHaveCount(1, { timeout: 15_000 });

    // The canonical web PR is already open, so the picker hides it and renders
    // the sole missing API PR inline. Selecting that row opens a second tab.
    await selectOnlyMissingPRFromAddPanel(
      testPage,
      session,
      `add-panel-pr-item-${OWNER}-api-77`,
      `add-panel-pr-item-${OWNER}-web-42`,
    );
    await expect(session.prDetailTab()).toHaveCount(2, { timeout: 15_000 });

    // Both linked PRs now have exact panels, leaving no PR entry to add again.
    await session.addPanelButton().click();
    await expect(testPage.getByTestId(/^add-panel-pr-item-/)).toHaveCount(0);
    await expect(testPage.getByTestId("add-panel-pr-submenu")).toHaveCount(0);
  });
});

async function expectTouchSizedActions(session: SessionPage) {
  const actions = session.prPopoverActions();
  await expect(actions).toHaveCSS("opacity", "1");
  const header = session.prTopbarPopoverAggregate().getByTestId("pr-popover-header");
  const [actionsBox, headerBox] = await Promise.all([actions.boundingBox(), header.boundingBox()]);
  expect(actionsBox).not.toBeNull();
  expect(headerBox).not.toBeNull();
  expect(actionsBox!.width).toBeGreaterThanOrEqual(44);
  expect(actionsBox!.height).toBeGreaterThanOrEqual(44);
  expect(actionsBox!.x + actionsBox!.width).toBeLessThanOrEqual(headerBox!.x + headerBox!.width);
}

test.describe("responsive multi-PR unlink controls", () => {
  test.describe("fine pointer at phone width", () => {
    test.use({ viewport: { width: 767, height: 900 } });

    test("keeps the actions menu visible and touch-sized below the desktop breakpoint", async ({
      testPage,
      apiClient,
      seedData,
    }) => {
      test.setTimeout(120_000);
      expect(await testPage.evaluate(() => matchMedia("(pointer: fine)").matches)).toBe(true);
      const session = await openTwoPRSession(
        testPage,
        apiClient,
        seedData,
        "Fine pointer phone width unlink",
      );
      await session.prStatusChip().hover();
      await expect(session.prTopbarPopoverAggregate()).toBeVisible();

      await expectTouchSizedActions(session);
    });
  });

  test.describe("coarse pointer at desktop width", () => {
    test.use({ hasTouch: true, viewport: { width: 1280, height: 900 } });

    test("keeps the actions menu visible and touch-sized on a wide coarse-pointer surface", async ({
      testPage,
      apiClient,
      seedData,
    }) => {
      test.setTimeout(120_000);
      expect(await testPage.evaluate(() => matchMedia("(pointer: coarse)").matches)).toBe(true);
      const session = await openTwoPRSession(
        testPage,
        apiClient,
        seedData,
        "Coarse pointer desktop width unlink",
      );
      await session.tapPRStatusChip();

      await expectTouchSizedActions(session);
    });
  });
});
