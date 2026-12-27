// Mobile project: tap-activated PR/CI chip in the chat status bar.
//
// On mobile the desktop topbar PRTopbarButton is not mounted, and the chip's
// HoverCard is unreachable by touch. The chip wraps a vaul Drawer that hosts
// the PRCIPopover body — these specs exercise the open/close path and verify
// the popover content renders the same surface as desktop.
//
// File name starts with "mobile-" so it lands in the `mobile-chrome` project
// (Pixel 5 emulation) defined in playwright.config.ts.
import { test, expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import type { ApiClient } from "../../helpers/api-client";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { makePRCheckRun, makePRWorkflowRun } from "../../helpers/pr-checks";
import type { Locator, Page } from "@playwright/test";

const OWNER = "acme";
const REPO = "demo";
const PR_NUMBER = 99;
const PR_URL = `https://github.com/${OWNER}/${REPO}/pull/${PR_NUMBER}`;

async function expectCompactAction(page: Page, drawer: Locator) {
  const client = await page.context().newCDPSession(page);
  const zeroInsets = { top: 0, right: 0, bottom: 0, left: 0 };
  const cases = [
    ...[240, 321, 400, 480, 481].map((height) => ({ height, insets: zeroInsets })),
    { height: 400, insets: { top: 20, right: 32, bottom: 20, left: 24 } },
  ];
  try {
    for (const { height, insets } of cases) {
      await client.send("Emulation.setSafeAreaInsetsOverride", { insets });
      await page.setViewportSize({ width: 320, height });
      await waitForFiniteAnimations(drawer);
      const close = drawer.getByTestId("pr-status-chip-drawer-close");
      const closeBounds = await close.boundingBox();
      expect(closeBounds!.y).toBeGreaterThanOrEqual(insets.top);
      expect(closeBounds!.x + closeBounds!.width).toBeLessThanOrEqual(320 - insets.right);
      await close.click({ trial: true });
      const link = drawer.getByTestId("pr-popover-pr-link");
      const bounds = await link.boundingBox();
      const wrapper = await drawer.locator("[data-vaul-no-drag]").boundingBox();
      expect(bounds!.x).toBeGreaterThanOrEqual(wrapper!.x);
      expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(wrapper!.x + wrapper!.width);
      expect(bounds!.y).toBeGreaterThanOrEqual(wrapper!.y);
      expect(bounds!.y + bounds!.height).toBeLessThanOrEqual(wrapper!.y + wrapper!.height);
      expect(bounds!.x).toBeGreaterThanOrEqual(insets.left);
      expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(320 - insets.right);
      expect(bounds!.y).toBeGreaterThanOrEqual(insets.top);
      expect(bounds!.y + bounds!.height).toBeLessThanOrEqual(height - insets.bottom);
      const footer = await drawer.getByTestId("pr-popover-footer").boundingBox();
      expect(footer!.y + footer!.height).toBeLessThanOrEqual(wrapper!.y + wrapper!.height);
      expect(footer!.y + footer!.height).toBeLessThanOrEqual(height - insets.bottom);
      expect(
        await drawer
          .getByTestId("pr-popover-scroll-body")
          .evaluate((element) => element.clientHeight),
      ).toBeGreaterThanOrEqual(44);
      expect(
        await link.evaluate((element) => {
          const rect = element.getBoundingClientRect();
          return (
            document
              .elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2)
              ?.closest("a") === element
          );
        }),
      ).toBe(true);
    }
  } finally {
    await client.send("Emulation.setSafeAreaInsetsOverride", { insets: zeroInsets });
    await client.detach();
  }
}

type SeedTaskArgs = {
  apiClient: ApiClient;
  seedData: SeedData;
  title: string;
  description?: string;
  repoName?: string;
  prNumber?: number;
  prOverrides?: Partial<Parameters<ApiClient["mockGitHubAssociateTaskPR"]>[0]>;
};

async function seedTaskWithPR({
  apiClient,
  seedData,
  title,
  description = "/e2e:simple-message",
  repoName = REPO,
  prNumber = PR_NUMBER,
  prOverrides = {},
}: SeedTaskArgs): Promise<string> {
  await apiClient.mockGitHubReset();
  await apiClient.mockGitHubSetUser("test-user");
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  await apiClient.mockGitHubAssociateTaskPR({
    workspace_id: seedData.workspaceId,
    task_id: task.id,
    owner: OWNER,
    repo: repoName,
    pr_number: prNumber,
    pr_url: `https://github.com/${OWNER}/${repoName}/pull/${prNumber}`,
    pr_title: "Add mobile CI drawer",
    head_branch: "feat/mobile-drawer",
    base_branch: "main",
    author_login: "test-user",
    state: "open",
    additions: 10,
    deletions: 1,
    ...prOverrides,
  });
  return task.id;
}

async function seedTaskWithPRAndTodos(args: SeedTaskArgs): Promise<string> {
  return seedTaskWithPR({
    ...args,
    description: [
      'e2e:plan([{"content":"Review mobile toolbar","status":"completed"},{"content":"Verify todo tap","status":"in_progress"}])',
      'e2e:message("mobile todo and ci response")',
    ].join("\n"),
    prOverrides: {
      checks_state: "success",
      checks_total: 4,
      checks_passing: 4,
      ...args.prOverrides,
    },
  });
}

async function seedTaskWithTwoPRs(args: SeedTaskArgs, secondRepo = "api"): Promise<string> {
  const taskId = await seedTaskWithPR(args);
  await args.apiClient.mockGitHubAssociateTaskPR({
    workspace_id: args.seedData.workspaceId,
    task_id: taskId,
    owner: OWNER,
    repo: secondRepo,
    pr_number: 100,
    pr_url: `https://github.com/${OWNER}/${secondRepo}/pull/100`,
    pr_title: "PR events mobile PR",
    head_branch: "feat/mobile-pr-events",
    base_branch: "main",
    author_login: "test-user",
    state: "open",
    checks_state: "success",
    checks_total: 2,
    checks_passing: 2,
    review_state: "approved",
    review_count: 1,
  });
  return taskId;
}

async function openTask(testPage: import("@playwright/test").Page, taskId: string) {
  await testPage.goto(`/t/${taskId}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  return session;
}

async function expectLongMobilePRTab(tab: Locator, repo: string, number: number) {
  await expect(tab).toHaveAttribute("title", `${OWNER}/${repo} #${number}`);
  const repoLabel = tab.getByText(repo, { exact: true });
  await expect(repoLabel).toBeVisible();
  await expect(repoLabel).toHaveCSS("text-overflow", "ellipsis");
  expect(await repoLabel.evaluate((element) => element.scrollWidth > element.clientWidth)).toBe(
    true,
  );
  const numberLabel = tab.getByText(`#${number}`, { exact: true });
  await expect(numberLabel).toBeVisible();
  expect(
    await numberLabel.evaluate((element) => {
      const bounds = element.getBoundingClientRect();
      const hit = document.elementFromPoint(
        bounds.x + bounds.width / 2,
        bounds.y + bounds.height / 2,
      );
      return hit?.closest('[role="tab"]') === element.closest('[role="tab"]');
    }),
  ).toBe(true);
}

async function expectPhoneHeaderUnlinkTarget(page: Page, drawer: Locator, unlink: Locator) {
  const [unlinkBox, wrapperBox] = await Promise.all([
    unlink.boundingBox(),
    drawer.locator("[data-vaul-no-drag]").boundingBox(),
  ]);
  expect(unlinkBox).not.toBeNull();
  expect(wrapperBox).not.toBeNull();
  expect(unlinkBox!.width).toBeGreaterThanOrEqual(44);
  expect(unlinkBox!.height).toBeGreaterThanOrEqual(44);
  expect(unlinkBox!.x).toBeGreaterThanOrEqual(wrapperBox!.x);
  expect(unlinkBox!.x + unlinkBox!.width).toBeLessThanOrEqual(wrapperBox!.x + wrapperBox!.width);
  expect(unlinkBox!.y).toBeGreaterThanOrEqual(wrapperBox!.y);
  expect(unlinkBox!.y + unlinkBox!.height).toBeLessThanOrEqual(wrapperBox!.y + wrapperBox!.height);
  expect(
    await unlink.evaluate((element) => {
      const bounds = element.getBoundingClientRect();
      return (
        document
          .elementFromPoint(bounds.x + bounds.width / 2, bounds.y + bounds.height / 2)
          ?.closest("button") === element
      );
    }),
  ).toBe(true);
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
    ),
  ).toBe(true);
}

function waitForTaskPRDeleteResponse(page: Page) {
  return page.waitForResponse((response) => {
    const request = response.request();
    return (
      request.method() === "DELETE" &&
      new URL(response.url()).pathname.startsWith("/api/v1/github/task-prs/")
    );
  });
}

test.describe("mobile PR CI chip drawer", () => {
  // @covers AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.2/.3/.4/.6
  test("keeps the mobile PR action fixed through loading and scrolling", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 320, height: 844 });
    await testPage
      .context()
      .addCookies([{ name: "kandev_locale", value: "pt-pt", url: backend.baseUrl }]);
    const taskId = await seedTaskWithPR({ apiClient, seedData, title: "Stable mobile PR action" });
    await apiClient.mockGitHubSeedPRFeedback({
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER,
      checks: Array.from({ length: 24 }, (_, index) => ({
        name: `Workflow ${index + 1} / test`,
        status: "in_progress",
        html_url: "",
      })),
    });
    const gate = Promise.withResolvers<void>();
    await testPage.route(
      (url) => url.pathname === `/api/v1/github/prs/${OWNER}/${REPO}/${PR_NUMBER}`,
      async (route) => {
        await gate.promise;
        await route.continue();
      },
    );
    try {
      const session = await openTask(testPage, taskId);
      await session.tapPRStatusChip();
      const drawer = session.prStatusChipDrawer();
      await waitForFiniteAnimations(drawer);
      await expect(testPage.locator("html")).toHaveAttribute("lang", "pt-pt");
      const footer = drawer.getByTestId("pr-popover-footer");
      const footerFits = () =>
        footer.evaluate((element) => {
          const slot = element.parentElement!.getBoundingClientRect();
          const text = element.querySelector("span")!.getBoundingClientRect();
          return text.left >= slot.left && text.right <= slot.right && text.bottom <= slot.bottom;
        });
      await expect(drawer.getByTestId("pr-popover-updating")).toHaveText("A atualizar…");
      expect(await footerFits()).toBe(true);

      // The details region must shrink inside a short cold drawer instead of
      // pushing the footer past the drawer or the viewport.
      await testPage.setViewportSize({ width: 320, height: 240 });
      await waitForFiniteAnimations(drawer);
      const shortWrapper = await drawer.locator("[data-vaul-no-drag]").boundingBox();
      const shortFooter = await footer.boundingBox();
      expect(shortWrapper).not.toBeNull();
      expect(shortFooter).not.toBeNull();
      expect(shortFooter!.height).toBeGreaterThan(0);
      expect(shortFooter!.y + shortFooter!.height).toBeLessThanOrEqual(
        shortWrapper!.y + shortWrapper!.height + 1,
      );
      expect(shortFooter!.y + shortFooter!.height).toBeLessThanOrEqual(240);
      expect(
        (await drawer.getByTestId("pr-popover-scroll-body").boundingBox())!.height,
      ).toBeGreaterThan(0);
      await testPage.setViewportSize({ width: 320, height: 844 });
      await waitForFiniteAnimations(drawer);

      const link = drawer.getByTestId("pr-popover-pr-link");
      await expect(link).toBeVisible();
      const before = await link.boundingBox();
      const frameBefore = await drawer.boundingBox();
      expect(before!.height).toBeGreaterThanOrEqual(44);
      expect(before!.width).toBeGreaterThanOrEqual(44);
      const response = testPage.waitForResponse(
        (res) => new URL(res.url()).pathname === `/api/v1/github/prs/${OWNER}/${REPO}/${PR_NUMBER}`,
      );
      gate.resolve();
      await response;
      await expect(drawer.getByTestId("pr-workflow-row")).toHaveCount(24);
      await expect(drawer.getByTestId("pr-popover-updated-at")).toContainText("atualizado");
      expect(await footerFits()).toBe(true);
      const after = await link.boundingBox();
      expect(Math.abs(after!.y - before!.y)).toBeLessThanOrEqual(1);
      expect(
        Math.abs((await drawer.boundingBox())!.height - frameBefore!.height),
      ).toBeLessThanOrEqual(1);
      const body = drawer.getByTestId("pr-popover-scroll-body");
      expect(await body.evaluate((element) => element.scrollWidth - element.clientWidth)).toBe(0);
      await body.evaluate((element) => {
        element.scrollTop = element.scrollHeight;
      });
      await expect(drawer.getByTestId("pr-workflow-row").last()).toBeInViewport();
      expect(Math.abs((await link.boundingBox())!.y - before!.y)).toBeLessThanOrEqual(1);
      expect(
        await drawer.evaluate(
          (element) =>
            Array.from(element.querySelectorAll("*")).filter(
              (child) =>
                getComputedStyle(child).overflowY === "auto" &&
                child.scrollHeight > child.clientHeight,
            ).length,
        ),
      ).toBe(1);
      expect(
        await testPage.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
      ).toBe(true);
      expect((await drawer.boundingBox())!.y).toBeGreaterThanOrEqual(0);
      await body.evaluate((element) => {
        element.scrollTop = 0;
      });
      await testPage.screenshot({ path: test.info().outputPath("stable-phone-drawer.png") });
      await testPage.context().route(PR_URL, (route) => route.fulfill({ body: "PR destination" }));
      const opened = testPage.waitForEvent("popup");
      await testPage.touchscreen.tap(before!.x + before!.width / 2, before!.y + before!.height / 2);
      const popup = await opened;
      await expect(popup).toHaveURL(PR_URL);
      await popup.close();
      await expectCompactAction(testPage, drawer);
      await session.prStatusChipDrawerClose().tap();
      await expect(drawer).toBeHidden();
    } finally {
      gate.resolve();
      await testPage.unrouteAll({ behavior: "wait" });
    }
  });

  test("keeps grouped PR event automations usable without tray overflow", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const taskId = await seedTaskWithPRAndTodos({
      apiClient,
      seedData,
      title: "Mobile PR event automation tray",
      prOverrides: {
        checks_state: "pending",
        checks_total: 4,
        checks_passing: 0,
        review_state: "pending",
        review_count: 0,
        pending_review_count: 1,
      },
    });
    await apiClient.updateTaskCIAutomationOptions(taskId, {
      auto_fix_enabled: true,
      auto_merge_enabled: true,
      prompt_on_review_requested: true,
      prompt_on_merged: true,
      prompt_on_closed: true,
    });
    const session = await openTask(testPage, taskId);
    const chip = session.prStatusChip();

    await expect(chip).toBeVisible({ timeout: 15_000 });
    await expect(chip.getByTestId("pr-status-auto-fix-chip")).toContainText("Auto-fix 0/10");
    await expect(chip.getByTestId("pr-status-auto-merge-chip")).toHaveText("Auto-merge");
    await expect(chip.getByTestId("pr-status-pr-events-chip")).toHaveText("PR events 3/3");
    await expect(chip.getByTestId("pr-status-pr-events-chip")).toHaveCount(1);

    const statusBar = session.activeChat().getByTestId("chat-status-bar");
    await expect(statusBar).toHaveCSS("flex-wrap", "wrap");
    await expect
      .poll(
        async () => {
          await waitForFiniteAnimations(statusBar);
          return statusBar.evaluate((element) => {
            const bar = element.getBoundingClientRect();
            const visibleChildren = Array.from(element.children).filter((child) => {
              const style = getComputedStyle(child);
              const rect = child.getBoundingClientRect();
              return style.display !== "none" && style.visibility !== "hidden" && rect.width > 0;
            });
            const childrenFit = visibleChildren.every((child) => {
              const rect = child.getBoundingClientRect();
              return rect.left >= bar.left - 1 && rect.right <= bar.right + 1;
            });
            return childrenFit && element.scrollWidth <= element.clientWidth + 1;
          });
        },
        {
          timeout: 30_000,
          intervals: [100, 250, 500],
          message: "Waiting for the mobile chat status bar children to fit within the bar",
        },
      )
      .toBe(true);
    expect(
      await testPage.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).toBe(true);
    await prCapture.screenshot("mobile-pr-pr-events-automation-tray", {
      caption: "Grouped PR event automation badge in the mobile composer tray",
    });

    await session.tapPRStatusChip();
    const drawer = session.prStatusChipDrawer();
    await drawer.getByTestId("pr-ci-automation-trigger").tap();
    await expect(
      drawer.getByRole("switch", { name: "Auto-fix CI and address comments" }),
    ).toBeVisible();
    await expect(
      drawer.getByRole("switch", { name: "Auto-merge or requeue when ready" }),
    ).toBeVisible();
    const reviewFollowUp = drawer.getByTestId("ci-review-follow-up-trigger");
    if ((await reviewFollowUp.getAttribute("aria-expanded")) !== "true") {
      await reviewFollowUp.tap();
    }
    await expect(drawer.getByRole("switch", { name: "Your review is requested" })).toBeVisible();
    await expect(drawer.getByRole("switch", { name: "PR merged" })).toBeVisible();
    await expect(drawer.getByRole("switch", { name: "PR closed without merging" })).toBeVisible();
  });

  test("tapping the todo indicator beside the CI chip opens the todo list", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const taskId = await seedTaskWithPRAndTodos({
      apiClient,
      seedData,
      title: "Mobile todo tap-open",
    });
    const session = await openTask(testPage, taskId);

    await expect(session.prStatusChip()).toBeVisible({ timeout: 15_000 });
    await expect(session.todoIndicator()).toBeVisible({ timeout: 15_000 });

    await session.todoIndicator().tap();

    const todoPopover = testPage.getByTestId("todo-indicator-popover");
    await expect(todoPopover.getByText("Todos", { exact: true })).toBeVisible();
    await expect(todoPopover.getByText("Verify todo tap", { exact: true })).toBeVisible();
  });

  test("tapping the chip opens the drawer with PR CI content", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const title = "Mobile CI tap-open";
    const taskId = await seedTaskWithPR({
      apiClient,
      seedData,
      title,
      prOverrides: {
        checks_state: "success",
        checks_total: 4,
        checks_passing: 4,
        review_state: "approved",
        review_count: 1,
      },
    });
    await apiClient.mockGitHubSeedPRFeedback({
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER,
      reviews: [{ id: 1, author: "reviewer", state: "APPROVED" }],
      checks: ["Lint", "Build", "Unit tests", "Browser tests"].map((name) => ({
        name,
        status: "completed",
        conclusion: "success",
        html_url: "",
      })),
    });
    const session = await openTask(testPage, taskId);

    // Desktop topbar PR button never mounts on mobile — sanity check that we
    // are exercising the chip path and not a leftover desktop affordance.
    await expect(session.prTopbarButton()).toHaveCount(0);

    await expect(session.prStatusChip()).toBeVisible({ timeout: 15_000 });
    await expect(session.prStatusChipDrawer()).toHaveCount(0);

    await session.tapPRStatusChip();

    await expect(session.prStatusChipPopoverInner()).toBeVisible();
    await expect(
      session.prStatusChipDrawer().locator("[data-testid='pr-check-group'][data-kind='passed']"),
    ).toBeVisible();
    await expect(session.prStatusChipDrawer().getByTestId("pr-review-row")).toContainText(
      "Approved",
    );
  });

  test("shows a workflow approval reason and link in the mobile drawer", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const taskId = await seedTaskWithPR({
      apiClient,
      seedData,
      title: "Mobile workflow approval",
      prOverrides: {
        head_sha: "mobile-workflow-head",
        head_repo_owner: "contributor",
        head_repo_name: "demo-fork",
        review_state: "approved",
        mergeable_state: "clean",
      },
    });
    await apiClient.mockGitHubSeedPRFeedback({
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER,
      workflow_runs: [
        {
          id: 700,
          run_attempt: 1,
          workflow_id: 900,
          name: "Run tests",
          event: "pull_request",
          status: "completed",
          conclusion: "action_required",
          head_sha: "mobile-workflow-head",
          head_branch: "feat/mobile-drawer",
          head_repo_owner: "contributor",
          head_repo_name: "demo-fork",
          html_url: "https://github.com/acme/demo/actions/runs/700",
          pull_requests: [
            {
              number: PR_NUMBER,
              head_sha: "mobile-workflow-head",
              head_branch: "feat/mobile-drawer",
              head_repo_owner: "contributor",
              head_repo_name: "demo-fork",
            },
          ],
        },
      ],
    });

    let session = await openTask(testPage, taskId);
    await expect(session.prStatusChip()).toBeVisible({ timeout: 15_000 });
    await session.tapPRStatusChip();
    const notice = session.prStatusChipDrawer().getByTestId("pr-workflow-attention");
    await expect(notice).toContainText("Awaiting maintainer approval");
    const link = notice.getByTestId("pr-workflow-attention-link");
    await expect(link).toHaveAttribute("href", "https://github.com/acme/demo/actions/runs/700");
    await waitForFiniteAnimations(session.prStatusChipDrawer());
    const box = await link.boundingBox();
    expect(box?.height).toBeGreaterThanOrEqual(44);
    await prCapture.screenshot("mobile-workflow-approval-attention", {
      caption: "Mobile PR drawer explains a workflow approval gate",
    });

    await session.prStatusChipDrawerClose().tap();
    await testPage.reload();
    session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.tapPRStatusChip();
    await expect(session.prStatusChipDrawer().getByTestId("pr-workflow-attention")).toContainText(
      "Awaiting maintainer approval",
    );
  });

  test("failed PR shows failed bucket inside the drawer", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const title = "Mobile CI failed";
    const taskId = await seedTaskWithPR({
      apiClient,
      seedData,
      title,
      prOverrides: {
        checks_state: "failure",
        checks_total: 3,
        checks_passing: 2,
      },
    });
    const session = await openTask(testPage, taskId);
    await expect(session.prStatusChip()).toBeVisible({ timeout: 15_000 });
    await session.tapPRStatusChip();

    const failedGroup = session
      .prStatusChipDrawer()
      .locator("[data-testid='pr-check-group'][data-kind='failed']");
    await expect(failedGroup).toBeVisible();
    // 3 checks_total − 2 checks_passing = 1 in the failed bucket.
    await expect(failedGroup.getByTestId("pr-check-group-count")).toHaveText("1");
  });

  test("close button dismisses the drawer", async ({ testPage, apiClient, seedData }) => {
    test.setTimeout(120_000);
    const title = "Mobile CI close";
    const taskId = await seedTaskWithPR({
      apiClient,
      seedData,
      title,
      prOverrides: {
        checks_state: "success",
        checks_total: 1,
        checks_passing: 1,
      },
    });
    const session = await openTask(testPage, taskId);
    await expect(session.prStatusChip()).toBeVisible({ timeout: 15_000 });
    await session.tapPRStatusChip();
    await expect(session.prStatusChipDrawer()).toBeVisible();

    await session.prStatusChipDrawerClose().tap();
    await expect(session.prStatusChipDrawer()).toHaveCount(0, { timeout: 5_000 });
  });

  test("unlink control works inside the multi-PR drawer with a touch-sized target", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 320, height: 844 });
    const taskId = await seedTaskWithTwoPRs(
      {
        apiClient,
        seedData,
        title: "Mobile multi PR unlink",
        prOverrides: {
          checks_state: "success",
          checks_total: 2,
          checks_passing: 2,
        },
      },
      "repository-name-long-enough-to-exercise-truncation",
    );
    const session = await openTask(testPage, taskId);

    await expect(session.prStatusChip()).toHaveAttribute("data-pr-count", "2", {
      timeout: 15_000,
    });
    await session.tapPRStatusChip();
    const removeFirst = session.prMultiPopoverRemove(OWNER, REPO, PR_NUMBER);
    await expect(removeFirst).toBeVisible();
    await waitForFiniteAnimations(session.prStatusChipDrawer());
    const tabs = session.prStatusChipDrawer().getByTestId("pr-multi-popover-tabs");
    expect(await tabs.evaluate((element) => element.scrollWidth - element.clientWidth)).toBe(0);
    const longTab = tabs.getByRole("tab").filter({ hasText: "#100" });
    const number = longTab.getByText("#100", { exact: true });
    expect(
      await number.evaluate((element) => {
        const rect = element.getBoundingClientRect();
        return (
          document
            .elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2)
            ?.closest('[role="tab"]') === element.closest('[role="tab"]')
        );
      }),
    ).toBe(true);
    await longTab.tap();
    await expect(longTab).toHaveAttribute("aria-selected", "true");
    await tabs.getByRole("tab").filter({ hasText: "#99" }).tap();
    await prCapture.screenshot("mobile-pr-unlink-drawer", {
      caption: "Mobile multi-PR drawer with visible unlink controls inside the tabs",
    });
    const { button, tab } = await removeFirst.evaluate((element) => {
      const getBounds = (node: Element) => {
        const { x, y, width, height } = node.getBoundingClientRect();
        return { x, y, width, height };
      };
      return {
        button: getBounds(element),
        tab: element.parentElement ? getBounds(element.parentElement) : null,
      };
    });
    expect(tab).not.toBeNull();
    expect(button.height).toBeGreaterThanOrEqual(44);
    expect(button.width).toBeGreaterThanOrEqual(44);
    expect(button.x).toBeGreaterThanOrEqual(tab!.x);
    expect(button.y).toBeGreaterThanOrEqual(tab!.y);
    expect(button.x + button.width).toBeLessThanOrEqual(tab!.x + tab!.width);
    expect(button.y + button.height).toBeLessThanOrEqual(tab!.y + tab!.height);
    await removeFirst.tap();

    await expect(session.prStatusChip()).toHaveAttribute("data-pr-number", "100");
    await expect(session.prStatusChip()).toBeFocused();
    await expect(session.prMultiPopoverRemove(OWNER, REPO, PR_NUMBER)).toHaveCount(0);
    await expect(session.prStatusChipDrawer()).toHaveCount(0);
    await expect
      .poll(() =>
        testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
      )
      .toBe(true);

    await testPage.reload();
    const reloaded = new SessionPage(testPage);
    await reloaded.waitForLoad();
    await expect(reloaded.prStatusChip()).toHaveAttribute("data-pr-number", "100");
  });

  test("unlinks a terminal PR from its selected tab on touch", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const taskId = await seedTaskWithTwoPRs({
      apiClient,
      seedData,
      title: "Mobile terminal PR unlink",
      prOverrides: {
        state: "merged",
      },
    });
    const session = await openTask(testPage, taskId);

    await expect(session.prStatusChip()).toHaveAttribute("data-pr-count", "2", {
      timeout: 15_000,
    });
    await session.tapPRStatusChip();
    const mergedTab = session.prMultiPopoverTab(OWNER, REPO, PR_NUMBER);
    await mergedTab.tap();
    await expect(mergedTab).toHaveAttribute("aria-selected", "true");

    const removeMerged = session.prMultiPopoverRemove(OWNER, REPO, PR_NUMBER);
    await expect(removeMerged).toBeVisible();
    await removeMerged.tap();

    await expect(session.prStatusChip()).toHaveAttribute("data-pr-number", "100");
    await expect(session.prMultiPopoverRemove(OWNER, REPO, PR_NUMBER)).toHaveCount(0);
    await expect(session.prStatusChipDrawer()).toHaveCount(0);
  });

  test("current PR checks: drawer shows the selected run and cancellation-only state", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(150_000);
    const headSHA = "mobile-current-pr-checks-head";
    const identity = {
      number: PR_NUMBER,
      headSHA,
      headBranch: "feat/mobile-drawer",
      headRepoOwner: "contributor",
      headRepoName: "demo-fork",
    };
    const taskId = await seedTaskWithPR({
      apiClient,
      seedData,
      title: "current PR checks: mobile drawer parity",
      prOverrides: {
        head_sha: headSHA,
        head_repo_owner: identity.headRepoOwner,
        head_repo_name: identity.headRepoName,
        checks_state: "failure",
        checks_total: 2,
        checks_passing: 0,
      },
    });
    await apiClient.mockGitHubSeedPRFeedback({
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER,
      checks: [
        makePRCheckRun({
          id: 9001,
          suiteId: 2001,
          name: "Preview / deploy-fork",
          status: "completed",
          conclusion: "cancelled",
          htmlUrl: "https://github.com/acme/demo/actions/runs/990/deploy",
        }),
        makePRCheckRun({
          id: 9002,
          suiteId: 2001,
          name: "Preview / update-description-fork",
          status: "completed",
          conclusion: "cancelled",
          htmlUrl: "https://github.com/acme/demo/actions/runs/990/description",
        }),
        makePRCheckRun({
          id: 9011,
          suiteId: 2002,
          name: "Preview / package",
          status: "in_progress",
          htmlUrl: "https://github.com/acme/demo/actions/runs/991/package",
        }),
        makePRCheckRun({
          id: 9010,
          suiteId: 2002,
          name: "Preview / lint",
          status: "completed",
          conclusion: "success",
          htmlUrl: "https://github.com/acme/demo/actions/runs/991/lint",
        }),
      ],
      workflow_runs: [
        makePRWorkflowRun({
          id: 990,
          suiteId: 2001,
          identity,
          status: "completed",
          conclusion: "cancelled",
          url: "https://github.com/acme/demo/actions/runs/990",
        }),
        makePRWorkflowRun({
          id: 991,
          suiteId: 2002,
          identity,
          status: "in_progress",
          url: "https://github.com/acme/demo/actions/runs/991",
        }),
      ],
    });

    let session = await openTask(testPage, taskId);
    await expect(session.prStatusChip()).toBeVisible({ timeout: 15_000 });
    await session.tapPRStatusChip();
    let drawer = session.prStatusChipDrawer();
    const inProgress = drawer.locator("[data-testid='pr-check-group'][data-kind='in_progress']");
    await expect(inProgress).toBeVisible();
    await expect(inProgress.getByTestId("pr-check-group-count")).toHaveText("1");
    await expect(drawer.locator("[data-testid='pr-check-group'][data-kind='failed']")).toHaveCount(
      0,
    );
    if (prCapture.capturing) {
      await expect(drawer.getByTestId("pr-popover-updated-at")).toBeVisible({ timeout: 10_000 });
      await expect(drawer.getByTestId("pr-popover-updating")).toHaveCount(0);
      await waitForFiniteAnimations(drawer);
      await prCapture.screenshot("current-pr-checks-phone", {
        caption: "Phone drawer showing current workflow progress without superseded failures",
      });
    }
    const currentRunPopup = testPage.waitForEvent("popup");
    await drawer.getByTestId("pr-workflow-open").click();
    const openedCurrentRun = await currentRunPopup;
    await expect(openedCurrentRun).toHaveURL(
      "https://github.com/acme/demo/actions/runs/991/package",
    );
    await openedCurrentRun.close();
    await session.prStatusChipDrawerClose().tap();
    await expect(session.prStatusChipDrawer()).toHaveCount(0);

    await apiClient.mockGitHubSeedPRFeedback({
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER,
      checks: [
        makePRCheckRun({
          id: 9021,
          suiteId: 2003,
          name: "Preview / deploy-fork",
          status: "completed",
          conclusion: "cancelled",
          htmlUrl: "https://github.com/acme/demo/actions/runs/992/deploy",
        }),
      ],
      workflow_runs: [
        makePRWorkflowRun({
          id: 992,
          suiteId: 2003,
          identity,
          status: "completed",
          conclusion: "cancelled",
          url: "https://github.com/acme/demo/actions/runs/992",
        }),
      ],
    });
    await testPage.reload();
    session = await openTask(testPage, taskId);
    await session.tapPRStatusChip();
    drawer = session.prStatusChipDrawer();
    await expect(drawer.getByTestId("pr-checks-empty")).toHaveText("Checks not successful");
    await expect(drawer.locator("[data-testid='pr-check-group']")).toHaveCount(0);
    await session.prStatusChipDrawerClose().tap();
    await expect(session.prStatusChipDrawer()).toHaveCount(0);
  });
  test("pins an appearing merge action above the phone drawer footer", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 320, height: 640 });
    const taskId = await seedTaskWithPR({
      apiClient,
      seedData,
      title: "Pinned mobile merge action",
      prOverrides: {
        checks_state: "failure",
        checks_total: 66,
        checks_passing: 0,
        mergeable_state: "clean",
        review_state: "",
        review_count: 0,
        pending_review_count: 0,
      },
    });
    await apiClient.mockGitHubSetRepositoryDetails(OWNER, REPO, true);
    await apiClient.mockGitHubSeedPRFeedback({
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER,
      checks: Array.from({ length: 24 }, (_, index) => ({
        name: `Workflow ${index + 1} / test`,
        status: "in_progress",
        html_url: "",
      })),
    });
    const session = await openTask(testPage, taskId);
    await session.tapPRStatusChip();
    const drawer = session.prStatusChipDrawer();
    await waitForFiniteAnimations(drawer);
    const body = drawer.getByTestId("pr-popover-scroll-body");
    const link = drawer.getByTestId("pr-popover-pr-link");
    const footer = drawer.getByTestId("pr-popover-footer");
    await expect(drawer.getByTestId("pr-merge-button")).toHaveCount(0);
    const linkBefore = await link.boundingBox();
    const bodyBefore = await body.boundingBox();
    expect(linkBefore).not.toBeNull();
    expect(bodyBefore).not.toBeNull();

    // A later task-PR update makes the merge action available while the drawer
    // stays open. The fixed row must appear above the footer, not in the body.
    await apiClient.mockGitHubAssociateTaskPR({
      workspace_id: seedData.workspaceId,
      task_id: taskId,
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER,
      pr_url: PR_URL,
      pr_title: "Add mobile CI drawer",
      head_branch: "feat/mobile-drawer",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      checks_state: "success",
      checks_total: 66,
      checks_passing: 66,
      mergeable_state: "clean",
      review_state: "",
      review_count: 0,
      pending_review_count: 0,
    });
    const merge = drawer.getByTestId("pr-merge-button");
    await expect(merge).toBeVisible();
    await waitForFiniteAnimations(drawer);
    const mergeBox = await merge.boundingBox();
    const bodyAfter = await body.boundingBox();
    const footerAfter = await footer.boundingBox();
    expect(mergeBox).not.toBeNull();
    expect(bodyAfter).not.toBeNull();
    expect(footerAfter).not.toBeNull();
    expect(mergeBox!.height).toBeGreaterThanOrEqual(44);
    expect(mergeBox!.y).toBeGreaterThanOrEqual(bodyAfter!.y + bodyAfter!.height - 1);
    expect(mergeBox!.y + mergeBox!.height).toBeLessThanOrEqual(footerAfter!.y + 1);
    expect(Math.abs((await link.boundingBox())!.y - linkBefore!.y)).toBeLessThanOrEqual(1);
    expect(bodyAfter!.height).toBeLessThanOrEqual(bodyBefore!.height + 1);
    expect(await body.evaluate((element) => element.scrollHeight > element.clientHeight)).toBe(
      true,
    );
  });

  test("many PR tabs keep the fixed action reachable on Pixel 5 and short viewports", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(120_000);
    const capture = new PrAssetCapture(testPage, testInfo.file, { captureKey: "long-tabs" });
    const longRepo = "platform-gst-apps-codebusters-web-dashboard";
    const taskId = await seedTaskWithPR({
      apiClient,
      seedData,
      title: "Short phone with many PRs",
      repoName: longRepo,
      prOverrides: { checks_state: "failure", checks_total: 2, checks_passing: 0 },
    });
    const associate = async (number: number) => {
      await apiClient.mockGitHubAssociateTaskPR({
        workspace_id: seedData.workspaceId,
        task_id: taskId,
        owner: OWNER,
        repo: longRepo,
        pr_number: number,
        pr_url: `https://github.com/${OWNER}/${longRepo}/pull/${number}`,
        pr_title: `Additional PR ${number}`,
        head_branch: `feature/${number}`,
        base_branch: "main",
        author_login: "test-user",
        state: "open",
        checks_state: "success",
        checks_total: 1,
        checks_passing: 1,
      });
    };
    await apiClient.mockGitHubSeedPRFeedback({
      owner: OWNER,
      repo: longRepo,
      pr_number: 110,
      checks: [{ name: "Build", status: "completed", conclusion: "success", html_url: "" }],
    });
    await associate(100);
    const session = await openTask(testPage, taskId);
    await session.tapPRStatusChip();
    const drawer = session.prStatusChipDrawer();
    await waitForFiniteAnimations(drawer);
    const link = drawer.getByTestId("pr-popover-pr-link");
    await expect(link).toBeInViewport();
    const before = await link.boundingBox();
    const unlinkBefore = await drawer.locator('[data-testid^="pr-popover-remove-"]').boundingBox();
    for (let number = 101; number <= 110; number++) await associate(number);
    const tabs = drawer.getByTestId("pr-multi-popover-tabs");
    await expect(tabs.getByRole("tab")).toHaveCount(12);
    for (const tab of await tabs.getByRole("tab").all()) {
      await expect(tab.locator("svg").first()).toBeVisible();
    }
    const after = await link.boundingBox();
    expect(Math.abs(after!.x - before!.x)).toBeLessThanOrEqual(1);
    expect(Math.abs(after!.y - before!.y)).toBeLessThanOrEqual(1);
    const body = drawer.getByTestId("pr-popover-scroll-body");
    expect(await body.evaluate((element) => element.clientHeight)).toBeGreaterThanOrEqual(44);
    expect(await tabs.evaluate((element) => element.scrollWidth - element.clientWidth)).toBe(0);
    expect(await tabs.evaluate((element) => element.scrollHeight > element.clientHeight)).toBe(
      true,
    );
    const last = tabs.getByRole("tab").last();
    await last.scrollIntoViewIfNeeded();
    await last.tap();
    await expect(last).toHaveAttribute("aria-selected", "true");
    await expect(link).toHaveAttribute("href", `https://github.com/${OWNER}/${longRepo}/pull/110`);
    await expectLongMobilePRTab(last, longRepo, 110);
    const unlink = session.prMultiPopoverRemove(OWNER, longRepo, 110);
    const unlinkBox = await unlink.boundingBox();
    expect(unlinkBox).not.toBeNull();
    await expectPhoneHeaderUnlinkTarget(testPage, drawer, unlink);
    expect(unlinkBefore).not.toBeNull();
    expect(Math.abs(unlinkBox!.y - unlinkBefore!.y)).toBeLessThanOrEqual(1);
    await capture.screenshot("mobile-long-repo-tabs-twelve", {
      caption:
        "Pixel 5 drawer with twelve long repository PR tabs, a pinned header, and the selected PR unlink action",
    });

    await testPage.setViewportSize({ width: 767, height: 600 });
    await waitForFiniteAnimations(drawer);
    const responsiveStyle = await tabs.evaluate((element) => {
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
    expect(responsiveStyle.maxHeight).toBe("none");
    expect(responsiveStyle.height).toBeLessThanOrEqual(120);
    expect(responsiveStyle.right).toBeLessThanOrEqual(767);
    expect(responsiveStyle.scrollWidth - responsiveStyle.clientWidth).toBe(0);
    await expect(link).toBeInViewport();
    await expectPhoneHeaderUnlinkTarget(testPage, drawer, unlink);
    await capture.screenshot("mobile-multi-pr-tabs-767px", {
      caption:
        "767px touch drawer with twelve PR tabs, no horizontal overflow, and the selected PR unlink control visible",
    });

    await testPage.setViewportSize({ width: 320, height: 480 });
    await waitForFiniteAnimations(drawer);
    await last.scrollIntoViewIfNeeded();
    await expect(link).toBeInViewport();
    await expect(unlink).toBeInViewport();
    await expectLongMobilePRTab(last, longRepo, 110);
    await expectPhoneHeaderUnlinkTarget(testPage, drawer, unlink);
    expect(await tabs.evaluate((element) => element.scrollWidth - element.clientWidth)).toBe(0);
    expect(await tabs.evaluate((element) => element.scrollHeight > element.clientHeight)).toBe(
      true,
    );
    const [shortOpenPRBox, shortUnlinkBox] = await Promise.all([
      link.boundingBox(),
      unlink.boundingBox(),
    ]);
    expect(shortOpenPRBox).not.toBeNull();
    expect(shortUnlinkBox).not.toBeNull();
    expect(shortOpenPRBox!.y + shortOpenPRBox!.height).toBeLessThanOrEqual(480);
    expect(shortUnlinkBox!.y + shortUnlinkBox!.height).toBeLessThanOrEqual(480);
    await capture.screenshot("mobile-short-phone-320x480", {
      caption:
        "320x480 phone drawer with twelve long repository PR tabs and both selected PR actions visible",
    });

    const unlinkResponse = waitForTaskPRDeleteResponse(testPage);
    await unlink.tap();
    expect((await unlinkResponse).ok()).toBe(true);
    await expect(tabs.getByRole("tab")).toHaveCount(11);
    await expect(link).toHaveAttribute("href", `https://github.com/${OWNER}/${longRepo}/pull/109`);
    await expect(tabs.getByTestId(`pr-popover-tab-${OWNER}-${longRepo}-109`)).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await expect(session.prMultiPopoverRemove(OWNER, longRepo, 110)).toHaveCount(0);
    expect(
      await link.evaluate((element) => {
        const rect = element.getBoundingClientRect();
        return (
          document
            .elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2)
            ?.closest("a") === element
        );
      }),
    ).toBe(true);
    await expectCompactAction(testPage, drawer);
    await session.prStatusChipDrawerClose().tap();
    capture.flush();
  });

  // @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.2 and AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.3
  test("mobile header unlink collapses two PRs and restores focus to the status chip", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const taskId = await seedTaskWithTwoPRs({
      apiClient,
      seedData,
      title: "Mobile multi-PR header unlink",
    });
    const session = await openTask(testPage, taskId);
    const chip = session.prStatusChip();
    await session.tapPRStatusChip();
    const drawer = session.prStatusChipDrawer();
    const apiTab = session.prMultiPopoverTab(OWNER, "api", 100);
    await apiTab.tap();
    await expect(apiTab).toHaveAttribute("aria-selected", "true");
    const unlink = session.prMultiPopoverRemove(OWNER, "api", 100);
    const openPR = session.prStatusChipDrawerPRLink();
    await expect(openPR).toHaveAttribute("href", "https://github.com/acme/api/pull/100");
    await expect(
      drawer.getByTestId("pr-multi-popover-tabs").getByTestId(/^pr-popover-remove-/),
    ).toHaveCount(0);
    const [unlinkBox, openBox] = await Promise.all([unlink.boundingBox(), openPR.boundingBox()]);
    expect(unlinkBox).not.toBeNull();
    expect(openBox).not.toBeNull();
    expect(unlinkBox!.x).toBeGreaterThanOrEqual(openBox!.x + openBox!.width - 1);
    await expectPhoneHeaderUnlinkTarget(testPage, drawer, unlink);
    await prCapture.screenshot("mobile-two-pr-header-unlink", {
      caption:
        "The phone drawer keeps the selected PR unlink beside Open PR at a touch-sized target",
    });

    const unlinkResponse = waitForTaskPRDeleteResponse(testPage);
    await unlink.tap();
    expect((await unlinkResponse).ok()).toBe(true);
    await expect(chip).toHaveAttribute("data-pr-number", "99");
    await expect(chip).toBeFocused();
    await expect(drawer).toBeHidden();
    await testPage.reload();
    const reloaded = new SessionPage(testPage);
    await reloaded.waitForLoad();
    await expect(reloaded.prStatusChip()).toHaveAttribute("data-pr-number", "99");
  });
});
