import { test, expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import type { ApiClient } from "../../helpers/api-client";
import { dwell } from "../../helpers/causal-waits";
import { waitForFiniteAnimations } from "../../helpers/animations";

const POPOVER_CAP = 28 * 16;
const FEEDBACK_PATH = "/api/v1/github/prs/acme/stable/42";
const PR_URL = "https://github.test/acme/stable/pull/42";

function popoverFrame(page: import("@playwright/test").Page) {
  return page
    .locator('[data-slot="popover-content"]')
    .filter({ has: page.getByTestId("pr-popover-pr-link") });
}

async function recordOpeningHeights(page: import("@playwright/test").Page): Promise<void> {
  await page.evaluate(() => {
    const log = document.createElement("output");
    log.id = "pr-opening-height-log";
    log.hidden = true;
    document.body.append(log);
    const control = window as Window & { prOpeningRecording?: boolean };
    control.prOpeningRecording = true;
    const tick = () => {
      const content = document.querySelector<HTMLElement>('[data-slot="popover-content"]');
      if (content && content.offsetHeight > 0) {
        const heights: number[] = log.dataset.heights ? JSON.parse(log.dataset.heights) : [];
        heights.push(content.offsetHeight);
        log.dataset.heights = JSON.stringify(heights);
      }
      if (control.prOpeningRecording) requestAnimationFrame(tick);
    };
    requestAnimationFrame(tick);
  });
}

async function stopRecordingOpeningHeights(page: import("@playwright/test").Page) {
  return page.evaluate(() => {
    (window as Window & { prOpeningRecording?: boolean }).prOpeningRecording = false;
    const log = document.getElementById("pr-opening-height-log");
    return log?.dataset.heights ? (JSON.parse(log.dataset.heights) as number[]) : [];
  });
}

async function seedStableTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
): Promise<string> {
  await apiClient.mockGitHubReset();
  await apiClient.mockGitHubSetUser("test-user");
  const task = await apiClient.createTask(seedData.workspaceId, title, {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    repository_ids: [seedData.repositoryId],
  });
  await apiClient.seedTaskSession(task.id, {
    state: "WAITING_FOR_INPUT",
    agentProfileId: seedData.agentProfileId,
    repositoryId: seedData.repositoryId,
  });
  return task.id;
}

async function associateStablePR(
  apiClient: ApiClient,
  seedData: SeedData,
  taskId: string,
  overrides: Partial<Parameters<ApiClient["mockGitHubAssociateTaskPR"]>[0]> = {},
): Promise<void> {
  await apiClient.mockGitHubAssociateTaskPR({
    workspace_id: seedData.workspaceId,
    repository_id: seedData.repositoryId,
    task_id: taskId,
    owner: "acme",
    repo: "stable",
    pr_number: 42,
    pr_url: PR_URL,
    pr_title: "Stable PR target",
    head_branch: "feature/stable",
    base_branch: "main",
    author_login: "",
    state: "open",
    checks_state: "pending",
    checks_total: 24,
    checks_passing: 0,
    ...overrides,
  });
}

// @covers AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.1/.2/.3/.4/.5
const cases = [
  { entry: "chip", multiple: false, width: 1280, height: 720 },
  { entry: "topbar", multiple: false, width: 1280, height: 720 },
  { entry: "chip", multiple: true, width: 1000, height: 500 },
  { entry: "topbar", multiple: true, width: 1280, height: 720 },
  { entry: "chip", multiple: false, width: 767, height: 600 },
] as const;
for (const { entry, multiple, width, height } of cases) {
  test(`${entry} ${multiple ? "multiple" : "single"} ${width}px keeps the PR target stationary while feedback arrives`, async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width, height });
    await apiClient.mockGitHubReset();
    await apiClient.mockGitHubSetUser("test-user");
    const task = await apiClient.createTask(seedData.workspaceId, "Stable PR target", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    await apiClient.seedTaskSession(task.id, {
      state: "WAITING_FOR_INPUT",
      agentProfileId: seedData.agentProfileId,
      repositoryId: seedData.repositoryId,
    });
    const prUrl = "https://github.test/acme/stable/pull/42";
    await apiClient.mockGitHubAssociateTaskPR({
      workspace_id: seedData.workspaceId,
      repository_id: seedData.repositoryId,
      task_id: task.id,
      owner: "acme",
      repo: "stable",
      pr_number: 42,
      pr_url: prUrl,
      pr_title: "Stable PR target",
      head_branch: "feature/stable",
      base_branch: "main",
      author_login: "",
      state: "open",
      checks_state: "pending",
      checks_total: 24,
      checks_passing: 0,
    });
    if (multiple) {
      await apiClient.mockGitHubAssociateTaskPR({
        workspace_id: seedData.workspaceId,
        repository_id: seedData.repositoryId,
        task_id: task.id,
        owner: "acme",
        repo: "stable",
        pr_number: 43,
        pr_url: "https://github.test/acme/stable/pull/43",
        pr_title: "Second PR",
        head_branch: "feature/second",
        base_branch: "main",
        state: "open",
        checks_state: "success",
        checks_total: 1,
        checks_passing: 1,
      });
    }
    await apiClient.mockGitHubSeedPRFeedback({
      owner: "acme",
      repo: "stable",
      pr_number: 42,
      checks: Array.from({ length: 24 }, (_, index) => ({
        name: `Workflow ${index + 1} / test`,
        status: "in_progress",
        html_url: "",
      })),
    });
    let gate = Promise.withResolvers<void>();
    await testPage.route(
      (url) => url.pathname === "/api/v1/github/prs/acme/stable/42",
      async (route) => {
        await gate.promise;
        await route.continue();
      },
    );
    try {
      await testPage.goto(`/t/${task.id}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      const trigger = entry === "chip" ? session.prStatusChip() : session.prTopbarButton();
      await trigger.hover();
      const frame = testPage.locator('[data-slot="popover-content"]').filter({
        has: testPage.getByTestId("pr-popover-pr-link"),
      });
      const link = frame.getByTestId("pr-popover-pr-link");
      await expect(link).toBeVisible();
      await waitForFiniteAnimations(frame);
      await testPage.screenshot({ path: test.info().outputPath("stable-loading.png") });
      const before = await link.boundingBox();
      const frameBefore = await frame.boundingBox();
      expect(before).not.toBeNull();
      expect(frameBefore).not.toBeNull();
      await frame.hover();
      const response = testPage.waitForResponse(
        (res) => new URL(res.url()).pathname === "/api/v1/github/prs/acme/stable/42",
      );
      gate.resolve();
      await response;
      await expect(frame.getByTestId("pr-workflow-row")).toHaveCount(24);
      const after = await link.boundingBox();
      expect(
        Math.abs(after!.y - before!.y),
        "PR link must not move during loading",
      ).toBeLessThanOrEqual(1);
      const frameAfter = await frame.boundingBox();
      expect(Math.abs(frameAfter!.height - frameBefore!.height)).toBeLessThanOrEqual(1);
      expect(Math.abs(frameAfter!.y - frameBefore!.y)).toBeLessThanOrEqual(1);

      // Summary and detailed feedback settle independently. Keep cached rows
      // visible while the late author and comments trigger another feedback read.
      gate = Promise.withResolvers<void>();
      await apiClient.mockGitHubAssociateTaskPR({
        workspace_id: seedData.workspaceId,
        repository_id: seedData.repositoryId,
        task_id: task.id,
        owner: "acme",
        repo: "stable",
        pr_number: 42,
        pr_url: prUrl,
        pr_title: "Stable PR target",
        author_login: "late-author",
        head_branch: "feature/stable",
        base_branch: "main",
        state: "open",
        checks_state: "pending",
        checks_total: 24,
        checks_passing: 0,
        unresolved_review_threads: 3,
      });
      await expect(frame.getByTestId("pr-popover-author")).toHaveText("by late-author");
      await expect(frame.getByTestId("pr-popover-updating")).toBeVisible();
      await expect(frame.getByTestId("pr-workflow-row")).toHaveCount(24);
      await expect(frame.getByTestId("pr-checks-loading")).toHaveCount(0);
      expect(Math.abs((await link.boundingBox())!.y - before!.y)).toBeLessThanOrEqual(1);
      const refreshed = testPage.waitForResponse(
        (res) => new URL(res.url()).pathname === "/api/v1/github/prs/acme/stable/42",
      );
      gate.resolve();
      await refreshed;
      await expect(link).toHaveText("Open PR");
      expect(frameAfter!.y).toBeGreaterThanOrEqual(0);
      expect(frameAfter!.y + frameAfter!.height).toBeLessThanOrEqual(height);
      expect(frameAfter!.x + frameAfter!.width).toBeLessThanOrEqual(width);
      if (width < 768) expect(after!.height).toBeGreaterThanOrEqual(44);
      const body = frame.getByTestId("pr-popover-scroll-body");
      expect(await body.evaluate((element) => element.scrollWidth - element.clientWidth)).toBe(0);
      await link.focus();
      await testPage.mouse.move(0, 0);
      await dwell(
        testPage,
        200,
        "negative-assertion",
        "focus must keep the disclosure open beyond its 150ms pointer close delay",
      );
      await expect(link).toBeFocused();
      await testPage.keyboard.press("Tab");
      if (multiple) {
        const unlink = frame.locator('[data-testid^="pr-popover-remove-"]');
        await expect(unlink).toBeFocused();
        await testPage.keyboard.press("Tab");
      }
      await expect(body).toBeFocused();
      await testPage.keyboard.press("PageDown");
      await expect.poll(() => body.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
      expect(Math.abs((await link.boundingBox())!.y - before!.y)).toBeLessThanOrEqual(1);
      await body.evaluate((element) => {
        element.scrollTop = 0;
      });
      await testPage.screenshot({ path: test.info().outputPath("stable-loaded.png") });
      if (multiple) {
        const tabs = frame.getByRole("tab");
        await tabs.filter({ hasText: "#43" }).click();
        await expect(link).toHaveAttribute("href", "https://github.test/acme/stable/pull/43");
        expect(Math.abs((await link.boundingBox())!.y - before!.y)).toBeLessThanOrEqual(1);
        await tabs.filter({ hasText: "#42" }).click();
        await expect(link).toHaveAttribute("href", prUrl);
      }
      await testPage.context().route(prUrl, (route) => route.fulfill({ body: "PR destination" }));
      const opened = testPage.waitForEvent("popup");
      await testPage.mouse.click(before!.x + before!.width / 2, before!.y + before!.height / 2);
      const popup = await opened;
      await expect(popup).toHaveURL(prUrl);
      await popup.close();
      await testPage.keyboard.press("Escape");
      await expect(frame).toBeHidden();
    } finally {
      gate.resolve();
      await testPage.unrouteAll({ behavior: "wait" });
    }
  });
}

// @covers AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.4
test("pins an appearing merge action below the scrolling details", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  await testPage.setViewportSize({ width: 1280, height: 720 });
  const taskId = await seedStableTask(apiClient, seedData, "Pinned merge action");
  await apiClient.mockGitHubSetRepositoryDetails("acme", "stable", true);
  await associateStablePR(apiClient, seedData, taskId, {
    checks_state: "failure",
    checks_total: 66,
    checks_passing: 0,
    mergeable_state: "clean",
    review_state: "",
    review_count: 0,
    pending_review_count: 0,
  });
  await apiClient.mockGitHubSeedPRFeedback({
    owner: "acme",
    repo: "stable",
    pr_number: 42,
    checks: Array.from({ length: 24 }, (_, index) => ({
      name: `Workflow ${index + 1} / test`,
      status: "in_progress",
      html_url: "",
    })),
  });
  await testPage.goto(`/t/${taskId}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await session.hoverPRChip();
  const frame = popoverFrame(testPage);
  const link = frame.getByTestId("pr-popover-pr-link");
  await expect(link).toBeVisible();
  await waitForFiniteAnimations(frame);
  await expect(frame.getByTestId("pr-workflow-row")).toHaveCount(24);
  const frameBefore = await frame.boundingBox();
  const linkBefore = await link.boundingBox();
  const body = frame.getByTestId("pr-popover-scroll-body");
  const bodyBefore = await body.boundingBox();
  expect(frameBefore).not.toBeNull();
  expect(linkBefore).not.toBeNull();
  expect(bodyBefore).not.toBeNull();
  await expect(frame.getByTestId("pr-merge-button")).toHaveCount(0);

  // A later task-PR update makes the merge action available while the
  // disclosure stays open. The fixed row appears and the details shrink.
  await apiClient.mockGitHubAssociateTaskPR({
    workspace_id: seedData.workspaceId,
    repository_id: seedData.repositoryId,
    task_id: taskId,
    owner: "acme",
    repo: "stable",
    pr_number: 42,
    pr_url: PR_URL,
    pr_title: "Stable PR target",
    head_branch: "feature/stable",
    base_branch: "main",
    author_login: "",
    state: "open",
    checks_state: "success",
    checks_total: 66,
    checks_passing: 66,
    mergeable_state: "clean",
    review_state: "",
    review_count: 0,
    pending_review_count: 0,
  });
  const merge = frame.getByTestId("pr-merge-button");
  await expect(merge).toBeVisible();
  await waitForFiniteAnimations(frame);
  const mergeBox = await merge.boundingBox();
  const frameAfter = await frame.boundingBox();
  const linkAfter = await link.boundingBox();
  const bodyAfter = await body.boundingBox();
  expect(mergeBox).not.toBeNull();
  expect(frameAfter).not.toBeNull();
  expect(linkAfter).not.toBeNull();
  expect(bodyAfter).not.toBeNull();
  expect(
    mergeBox!.y,
    "merge action must render below the scrolling details region",
  ).toBeGreaterThanOrEqual(bodyAfter!.y + bodyAfter!.height - 1);
  expect(mergeBox!.x).toBeGreaterThanOrEqual(frameAfter!.x);
  expect(mergeBox!.x + mergeBox!.width).toBeLessThanOrEqual(frameAfter!.x + frameAfter!.width + 1);
  expect(mergeBox!.y + mergeBox!.height).toBeLessThanOrEqual(
    frameAfter!.y + frameAfter!.height + 1,
  );
  expect(Math.abs(linkAfter!.y - linkBefore!.y)).toBeLessThanOrEqual(1);
  expect(Math.abs(frameAfter!.height - frameBefore!.height)).toBeLessThanOrEqual(1);
  expect(bodyAfter!.height).toBeLessThanOrEqual(bodyBefore!.height + 1);
  expect(
    await merge.evaluate((element) => {
      const rect = element.getBoundingClientRect();
      return (
        document
          .elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2)
          ?.closest("button") === element
      );
    }),
    "merge action must not be covered or clipped",
  ).toBe(true);
  await testPage.keyboard.press("Escape");
  await expect(frame).toBeHidden();
});

// @covers AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.7/.8
test("cold opening stays compact and reopening with cached details uses the room", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  await testPage.setViewportSize({ width: 1280, height: 900 });
  await testPage.emulateMedia({ reducedMotion: "reduce" });
  const taskId = await seedStableTask(apiClient, seedData, "Compact cold opening");
  await associateStablePR(apiClient, seedData, taskId);
  await apiClient.mockGitHubSeedPRFeedback({
    owner: "acme",
    repo: "stable",
    pr_number: 42,
    checks: Array.from({ length: 24 }, (_, index) => ({
      name: `Workflow ${index + 1} / test`,
      status: "in_progress",
      html_url: "",
    })),
  });
  const gate = Promise.withResolvers<void>();
  await testPage.route(
    (url) => url.pathname === FEEDBACK_PATH,
    async (route) => {
      await gate.promise;
      await route.continue();
    },
  );
  try {
    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await recordOpeningHeights(testPage);
    await session.hoverPRChip();
    const frame = popoverFrame(testPage);
    const link = frame.getByTestId("pr-popover-pr-link");
    await expect(link).toBeVisible();
    await waitForFiniteAnimations(frame);
    const compact = await frame.boundingBox();
    const linkBefore = await link.boundingBox();
    expect(compact).not.toBeNull();
    expect(linkBefore).not.toBeNull();
    expect(compact!.height).toBeLessThan(POPOVER_CAP - 1);

    // No painted frame may show the fallback cap before the measured height.
    const recorded = await stopRecordingOpeningHeights(testPage);
    expect(recorded.length).toBeGreaterThan(0);
    expect(recorded.every((height) => Math.abs(height - compact!.height) <= 1)).toBe(true);

    const response = testPage.waitForResponse(
      (res) => new URL(res.url()).pathname === FEEDBACK_PATH,
    );
    gate.resolve();
    await response;
    await expect(frame.getByTestId("pr-workflow-row")).toHaveCount(24);
    const loaded = await frame.boundingBox();
    expect(Math.abs(loaded!.height - compact!.height)).toBeLessThanOrEqual(1);
    expect(Math.abs((await link.boundingBox())!.y - linkBefore!.y)).toBeLessThanOrEqual(1);

    const body = frame.getByTestId("pr-popover-scroll-body");
    await expect
      .poll(() => body.evaluate((element) => element.scrollHeight - element.clientHeight))
      .toBeGreaterThan(0);
    await body.evaluate((element) => {
      element.scrollTop = element.scrollHeight;
    });
    await expect.poll(() => body.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
    expect(Math.abs((await link.boundingBox())!.y - linkBefore!.y)).toBeLessThanOrEqual(1);

    await testPage.context().route(PR_URL, (route) => route.fulfill({ body: "PR destination" }));
    const opened = testPage.waitForEvent("popup");
    await testPage.mouse.click(
      linkBefore!.x + linkBefore!.width / 2,
      linkBefore!.y + linkBefore!.height / 2,
    );
    const popup = await opened;
    await expect(popup).toHaveURL(PR_URL);
    await popup.close();

    await testPage.keyboard.press("Escape");
    await expect(frame).toBeHidden();
    await session.hoverPRChip();
    await expect(link).toBeVisible();
    await expect(frame.getByTestId("pr-workflow-row")).toHaveCount(24);
    await waitForFiniteAnimations(frame);
    const reopened = await frame.boundingBox();
    expect(reopened).not.toBeNull();
    expect(reopened!.height).toBeGreaterThan(compact!.height + 1);
    expect(Math.abs(reopened!.height - POPOVER_CAP)).toBeLessThanOrEqual(1);
  } finally {
    gate.resolve();
    await testPage.unrouteAll({ behavior: "wait" });
  }
});

test("sparse cached opening fits its footer and expands Automation inside the frame", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  await testPage.setViewportSize({ width: 1280, height: 900 });
  const taskId = await seedStableTask(apiClient, seedData, "Sparse cached opening");
  await associateStablePR(apiClient, seedData, taskId, {
    checks_state: "success",
    checks_total: 1,
    checks_passing: 1,
    review_state: "approved",
    review_count: 1,
    required_reviews: 1,
    unresolved_review_threads: 2,
    // Keep merge permission out of the opening: that row resolves
    // asynchronously and would change the content after sizing.
    mergeable_state: "has_hooks",
  });
  await apiClient.mockGitHubSeedPRFeedback({
    owner: "acme",
    repo: "stable",
    pr_number: 42,
    checks: [{ name: "CI / build", status: "completed", conclusion: "success", html_url: "" }],
  });
  await testPage.goto(`/t/${taskId}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();

  // Warm the feedback cache, then reopen so the first visible frame sizes from
  // the cached rows instead of the cold loading area.
  await session.hoverPRChip();
  const frame = popoverFrame(testPage);
  const link = frame.getByTestId("pr-popover-pr-link");
  await expect(link).toBeVisible();
  await expect(frame.locator('[data-testid="pr-check-group"][data-kind="passed"]')).toBeVisible();
  await expect(frame.getByTestId("pr-popover-updated-at")).toBeVisible();
  await testPage.keyboard.press("Escape");
  await expect(frame).toBeHidden();

  await session.hoverPRChip();
  await expect(link).toBeVisible();
  await expect(frame.getByTestId("pr-popover-updated-at")).toBeVisible();
  await waitForFiniteAnimations(frame);
  const compact = await frame.boundingBox();
  expect(compact).not.toBeNull();
  expect(compact!.height).toBeLessThan(POPOVER_CAP - 1);

  const body = frame.getByTestId("pr-popover-scroll-body");
  const bodyBox = await body.boundingBox();
  const detailsBox = await body.locator(":scope > div").boundingBox();
  const footerBox = await frame.getByTestId("pr-popover-footer").boundingBox();
  expect(bodyBox).not.toBeNull();
  expect(detailsBox).not.toBeNull();
  expect(footerBox).not.toBeNull();
  const openingMetrics = await body.evaluate((element) => ({
    scrollHeight: element.scrollHeight,
    clientHeight: element.clientHeight,
  }));
  expect(openingMetrics.scrollHeight).toBeLessThanOrEqual(openingMetrics.clientHeight + 1);
  expect(
    Math.abs(bodyBox!.y + bodyBox!.height - (detailsBox!.y + detailsBox!.height)),
  ).toBeLessThanOrEqual(1);
  const footerGap = footerBox!.y - (detailsBox!.y + detailsBox!.height);
  expect(footerGap).toBeGreaterThanOrEqual(0);
  expect(footerGap).toBeLessThanOrEqual(12);

  const trigger = frame.getByTestId("pr-ci-automation-trigger");
  await expect(trigger).toHaveAttribute("aria-expanded", "false");
  const linkBefore = await link.boundingBox();
  const frameBefore = await frame.boundingBox();
  await trigger.click();
  await expect(trigger).toHaveAttribute("aria-expanded", "true");
  await expect(frame.getByTestId("ci-review-follow-up-trigger")).toBeVisible();

  const frameAfter = await frame.boundingBox();
  const footerAfter = await frame.getByTestId("pr-popover-footer").boundingBox();
  expect(Math.abs(frameAfter!.height - frameBefore!.height)).toBeLessThanOrEqual(1);
  expect(Math.abs(frameAfter!.y - frameBefore!.y)).toBeLessThanOrEqual(1);
  expect(Math.abs(footerAfter!.y - footerBox!.y)).toBeLessThanOrEqual(1);
  expect(Math.abs((await link.boundingBox())!.y - linkBefore!.y)).toBeLessThanOrEqual(1);
  const metrics = await body.evaluate((element) => ({
    scrollHeight: element.scrollHeight,
    clientHeight: element.clientHeight,
  }));
  expect(metrics.scrollHeight).toBeGreaterThan(metrics.clientHeight);
});

test("selecting a cold tab keeps the footer inside a sparse pinned card", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  await testPage.setViewportSize({ width: 1280, height: 900 });
  const taskId = await seedStableTask(apiClient, seedData, "Cold tab in sparse card");
  // The worst-status sparse PR is selected first. Its authoritative empty check
  // list gives the card its compact pinned height.
  await associateStablePR(apiClient, seedData, taskId, {
    checks_state: "",
    checks_total: 0,
    checks_passing: 0,
    review_state: "changes_requested",
    review_count: 0,
  });
  await apiClient.mockGitHubAssociateTaskPR({
    workspace_id: seedData.workspaceId,
    repository_id: seedData.repositoryId,
    task_id: taskId,
    owner: "acme",
    repo: "stable",
    pr_number: 43,
    pr_url: "https://github.test/acme/stable/pull/43",
    pr_title: "Cold second PR",
    head_branch: "feature/second",
    base_branch: "main",
    author_login: "",
    state: "open",
    checks_state: "pending",
    checks_total: 3,
    checks_passing: 0,
  });
  await apiClient.mockGitHubSeedPRFeedback({
    owner: "acme",
    repo: "stable",
    pr_number: 42,
    checks: [],
  });
  const gate = Promise.withResolvers<void>();
  await testPage.route(
    (url) => url.pathname === "/api/v1/github/prs/acme/stable/43",
    async (route) => {
      await gate.promise;
      await route.continue();
    },
  );
  try {
    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();

    // Warm the selected PR's feedback cache, then reopen at its sparse size.
    await session.hoverPRTopbar();
    const frame = popoverFrame(testPage);
    const link = frame.getByTestId("pr-popover-pr-link");
    await expect(link).toBeVisible();
    await expect(link).toHaveAttribute("href", PR_URL);
    await expect(frame.getByTestId("pr-popover-updated-at")).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(frame).toBeHidden();

    await session.hoverPRTopbar();
    await expect(link).toBeVisible();
    await expect(frame.getByTestId("pr-popover-updated-at")).toBeVisible();
    await waitForFiniteAnimations(frame);
    const frameBefore = await frame.boundingBox();
    const footer = frame.getByTestId("pr-popover-footer");
    const footerBefore = await footer.boundingBox();
    expect(frameBefore).not.toBeNull();
    expect(footerBefore).not.toBeNull();
    expect(footerBefore!.y + footerBefore!.height).toBeLessThanOrEqual(
      frameBefore!.y + frameBefore!.height + 1,
    );

    // The cold tab loads inside the frame that was sized from the cached PR.
    const coldTab = session.prMultiPopoverTab("acme", "stable", 43);
    await coldTab.click();
    await expect(coldTab).toHaveAttribute("aria-selected", "true");
    await expect(link).toHaveAttribute("href", "https://github.test/acme/stable/pull/43");
    await expect(frame.getByTestId("pr-popover-updating")).toBeVisible();
    await waitForFiniteAnimations(frame);
    const frameAfter = await frame.boundingBox();
    const footerAfter = await footer.boundingBox();
    expect(frameAfter).not.toBeNull();
    expect(footerAfter).not.toBeNull();
    expect(footerAfter!.height).toBeGreaterThan(0);
    expect(footerAfter!.y + footerAfter!.height).toBeLessThanOrEqual(
      frameAfter!.y + frameAfter!.height + 1,
    );
    expect(Math.abs(frameAfter!.height - frameBefore!.height)).toBeLessThanOrEqual(1);
    expect(Math.abs(footerAfter!.y - footerBefore!.y)).toBeLessThanOrEqual(1);
    expect(
      (await frame.getByTestId("pr-popover-scroll-body").boundingBox())!.height,
    ).toBeGreaterThan(0);
  } finally {
    gate.resolve();
    await testPage.unrouteAll({ behavior: "wait" });
  }
});
