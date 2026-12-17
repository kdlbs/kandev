import { test, expect } from "../../fixtures/test-base";
import { KanbanPage } from "../../pages/kanban-page";
import { SessionPage } from "../../pages/session-page";
import type { ApiClient } from "../../helpers/api-client";
import { waitForFiniteAnimations } from "../../helpers/animations";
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

  test("unlinks one PR tab and keeps the association detached after reload", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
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
    const removeWeb = session.prMultiPopoverRemove(OWNER, "web", 42);
    await expect(removeWeb).toBeVisible();

    let releaseDelete!: () => void;
    let notifyDeleteStarted!: () => void;
    const deleteGate = new Promise<void>((resolve) => {
      releaseDelete = resolve;
    });
    const deleteStarted = new Promise<void>((resolve) => {
      notifyDeleteStarted = resolve;
    });
    await testPage.route("**/api/v1/github/task-prs/*", async (route) => {
      if (route.request().method() !== "DELETE") return route.continue();
      notifyDeleteStarted();
      await deleteGate;
      await route.continue();
    });
    await removeWeb.locator("..").hover();
    await expect(removeWeb).toHaveCSS("opacity", "1");
    await waitForFiniteAnimations(testPage.getByTestId("pr-multi-popover"));
    await prCapture.screenshot("desktop-pr-unlink-popover", {
      caption: "Desktop multi-PR popover with the unlink control inside the hovered tab",
    });
    await removeWeb.click();
    await deleteStarted;
    await expect(removeWeb).toBeDisabled();
    await expect(removeWeb.locator("svg")).toHaveClass(/animate-spin/);
    await session.prMultiPopoverTab(OWNER, "api", 77).hover();
    await expect(removeWeb).toHaveCSS("opacity", "0.6");
    await expect(removeWeb).toHaveCSS("pointer-events", "auto");
    releaseDelete();

    // Removing the first association collapses the multi-PR control to the
    // remaining single PR without touching the remote PR itself.
    await expect(session.prTopbarButton()).toHaveAttribute("data-pr-number", "77");
    await expect(session.prTopbarButton()).toBeFocused();
    await expect(session.prMultiPopoverRemove(OWNER, "web", 42)).toHaveCount(0);

    // The tombstone is persisted in Kandev, so a fresh page load does not
    // resurrect the older merged/follow-up PR association.
    await testPage.reload();
    const reloaded = new SessionPage(testPage);
    await reloaded.waitForLoad();
    await expect(reloaded.prTopbarButton()).toHaveAttribute("data-pr-number", "77");
  });

  test("keeps the unlink control inside a stable tab outline and reveals it on hover or focus", async ({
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
    const inactiveTab = session.prMultiPopoverTab(OWNER, "api", 77);
    await testPage.evaluate(() => document.fonts.ready);
    await waitForFiniteAnimations(session.prTopbarPopover());
    for (const tab of [activeTab, inactiveTab]) {
      const wrapper = tab.locator("..");
      const remove = wrapper.getByTestId(/^pr-popover-remove-/);
      await expect(remove).toHaveCSS("opacity", "0");
      await expect(remove).toHaveCSS("pointer-events", "none");
      const widthBeforeReveal = (await wrapper.boundingBox())?.width;

      await wrapper.hover();
      await expect(remove).toHaveCSS("opacity", "1");
      await expect(remove).toHaveCSS("pointer-events", "auto");
      const [wrapperBox, removeBox] = await Promise.all([
        wrapper.boundingBox(),
        remove.boundingBox(),
      ]);
      expect(wrapperBox).not.toBeNull();
      expect(removeBox).not.toBeNull();
      expect(Math.abs(wrapperBox!.width - (widthBeforeReveal ?? 0))).toBeLessThan(0.5);
      expect(removeBox!.x).toBeGreaterThanOrEqual(wrapperBox!.x);
      expect(removeBox!.y).toBeGreaterThanOrEqual(wrapperBox!.y);
      expect(removeBox!.x + removeBox!.width).toBeLessThanOrEqual(
        wrapperBox!.x + wrapperBox!.width,
      );
      expect(removeBox!.y + removeBox!.height).toBeLessThanOrEqual(
        wrapperBox!.y + wrapperBox!.height,
      );
    }

    await activeTab.focus();
    await expect(session.prMultiPopoverRemove(OWNER, "web", 42)).toHaveCSS("opacity", "1");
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
    const inactiveOutline = inactiveChip.locator("..");
    const inactiveChipIcon = inactiveChip.locator("svg");
    const chipIconColor = await computedStyle(inactiveChipIcon, "color");
    await inactiveChip.hover();
    await expect.poll(() => computedStyle(inactiveOutline, "backgroundColor")).toBe(expectedMuted);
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

test.describe("responsive multi-PR unlink controls", () => {
  test.describe("fine pointer at phone width", () => {
    test.use({ viewport: { width: 767, height: 900 } });

    test("keeps unlink visible and touch-sized below the desktop breakpoint", async ({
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

      const remove = session.prMultiPopoverRemove(OWNER, "web", 42);
      await expect(remove).toHaveCSS("opacity", "1");
      const [removeBox, tabBox] = await Promise.all([
        remove.boundingBox(),
        remove.locator("..").boundingBox(),
      ]);
      expect(removeBox).not.toBeNull();
      expect(tabBox).not.toBeNull();
      expect(removeBox!.width).toBeGreaterThanOrEqual(44);
      expect(removeBox!.height).toBeGreaterThanOrEqual(44);
      expect(removeBox!.x).toBeGreaterThanOrEqual(tabBox!.x);
      expect(removeBox!.x + removeBox!.width).toBeLessThanOrEqual(tabBox!.x + tabBox!.width);
    });
  });

  test.describe("coarse pointer at desktop width", () => {
    test.use({ hasTouch: true, viewport: { width: 1280, height: 900 } });

    test("keeps unlink visible and touch-sized on a wide coarse-pointer surface", async ({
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

      const remove = session.prMultiPopoverRemove(OWNER, "web", 42);
      await expect(remove).toHaveCSS("opacity", "1");
      const [removeBox, tabBox] = await Promise.all([
        remove.boundingBox(),
        remove.locator("..").boundingBox(),
      ]);
      expect(removeBox).not.toBeNull();
      expect(tabBox).not.toBeNull();
      expect(removeBox!.width).toBeGreaterThanOrEqual(44);
      expect(removeBox!.height).toBeGreaterThanOrEqual(44);
      expect(removeBox!.x).toBeGreaterThanOrEqual(tabBox!.x);
      expect(removeBox!.x + removeBox!.width).toBeLessThanOrEqual(tabBox!.x + tabBox!.width);
    });
  });
});
