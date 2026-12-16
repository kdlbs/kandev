import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import { test, expect } from "../../fixtures/test-base";
import {
  REVIEW_OWNER,
  REVIEW_PRS,
  REVIEW_SHARED_FILE,
  reviewRepositoryName,
  seedMultiPRReviewTask,
} from "../../helpers/multi-pr-review";
import { SessionPage } from "../../pages/session-page";
import type { Page } from "@playwright/test";

type ReviewFixtureState = {
  kanban?: {
    tasks?: Array<{ id: string; repositories?: unknown[] }>;
  };
  taskPRs?: {
    byTaskId?: Record<string, Array<{ pr_number: number }>>;
  };
};

type ReviewFixtureWindow = Window & {
  __KANDEV_E2E_STORE__?: { getState: () => ReviewFixtureState };
};

async function waitForMultiPRFixture(
  testPage: Page,
  session: SessionPage,
  taskId: string,
): Promise<void> {
  const state = () =>
    testPage.evaluate((id) => {
      const appState = (window as ReviewFixtureWindow).__KANDEV_E2E_STORE__?.getState();
      const task = appState?.kanban?.tasks?.find((candidate) => candidate.id === id);
      const prNumbers = (appState?.taskPRs?.byTaskId?.[id] ?? [])
        .map((pr) => pr.pr_number)
        .sort((left, right) => left - right);
      return {
        repositoryCount: task?.repositories?.length ?? 0,
        prNumbers,
      };
    }, taskId);

  const expected = { repositoryCount: 2, prNumbers: [121, 122] };
  try {
    await expect.poll(state, { timeout: 20_000 }).toEqual(expected);
  } catch {
    // The task route can mount from an incomplete SSR snapshot while the
    // create-task and task-PR events are still converging. Re-drive hydration
    // once before declaring the seeded multi-PR fixture unavailable.
    await testPage.reload();
    await session.waitForLoad();
    await session.waitForChatIdle();
    await expect.poll(state, { timeout: 30_000 }).toEqual(expected);
  }
}

async function openMobileReview(
  testPage: Page,
  session: SessionPage,
  repositoryName: string,
  taskId: string,
) {
  let lastError: unknown;
  for (let attempt = 0; attempt < 2; attempt += 1) {
    try {
      await waitForMultiPRFixture(testPage, session, taskId);
      await switchMobileTaskView(testPage, /Changes$/);
      const changesPanel = testPage.getByTestId("mobile-changes-panel");
      await expect(changesPanel).toBeVisible({ timeout: 15_000 });
      const prFiles = changesPanel.getByTestId("pr-files-section");
      await expect(prFiles).toBeVisible({ timeout: 20_000 });
      const expectedFileLocators = REVIEW_PRS.map((pr) =>
        prFiles.locator(
          `[data-changes-file=${JSON.stringify(REVIEW_SHARED_FILE)}][data-pr-key="${REVIEW_OWNER}/${repositoryName}/${pr.number}"]`,
        ),
      );
      await expect
        .poll(
          async () => {
            const visible = await Promise.all(
              expectedFileLocators.map((locator) => locator.isVisible().catch(() => false)),
            );
            return visible.filter(Boolean).length;
          },
          {
            timeout: 30_000,
            intervals: [250, 500, 1_000],
            message: "waiting for all seeded PR files to hydrate in the mobile changes panel",
          },
        )
        .toBe(REVIEW_PRS.length);
      await changesPanel.getByRole("button", { name: "Review", exact: true }).tap();
      await expect(session.reviewDialog()).toBeVisible({ timeout: 15_000 });
      return;
    } catch (error) {
      lastError = error;
      if (attempt === 1) throw error;

      // The task/PR records can be present in the store before the changes
      // hook has completed its first file fetch. Reload once to re-drive the
      // same hydration and file-loading path before retrying the assertion.
      await testPage.reload();
      await session.waitForLoad();
      await session.waitForChatIdle();
    }
  }
  throw lastError;
}

test.describe("Review dialog multi-PR selector on mobile", () => {
  test.describe.configure({ timeout: 120_000 });

  test("switches PRs from a contained touch menu without viewport overflow", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    const task = await seedMultiPRReviewTask(apiClient, seedData, "Mobile Multi-PR Review E2E");
    const repositoryName = reviewRepositoryName(seedData);
    await testPage.goto(`/t/${task.id}`);

    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle();
    await openMobileReview(testPage, session, repositoryName, task.id);

    const [firstPR, secondPR] = REVIEW_PRS;
    const selector = session.reviewPRSelectorTrigger();
    await expect(selector).toBeVisible();
    await expect(selector).toHaveAttribute("data-pr-number", String(firstPR.number));
    await expect(session.reviewFileHeader(REVIEW_SHARED_FILE)).toBeVisible();
    // The initial diff group can use the generated task-workspace scope, so
    // only require a non-empty identity before selecting the second PR.
    const repositoryGroup = session.reviewDialog().getByTestId("changes-repo-group");
    await expect(repositoryGroup).toHaveAttribute("data-repository-name", /\S+/, {
      timeout: 30_000,
    });
    const repositoryScope = await repositoryGroup.getAttribute("data-repository-name");
    expect(repositoryScope).toBeTruthy();
    await expect
      .poll(() => session.reviewDiffText(), { timeout: 30_000 })
      .toContain(firstPR.marker);

    await selector.tap();
    const menu = session.reviewPRSelectorMenu();
    const secondItem = session.reviewPRSelectorItem(REVIEW_OWNER, repositoryName, secondPR.number);
    await expect(menu).toBeVisible();
    await expect(secondItem).toBeVisible();

    const [selectorBox, menuBox, itemBox, viewport] = await Promise.all([
      selector.boundingBox(),
      menu.boundingBox(),
      secondItem.boundingBox(),
      testPage.evaluate(() => ({ width: window.innerWidth, height: window.innerHeight })),
    ]);
    if (!selectorBox || !menuBox || !itemBox) {
      throw new Error("Review PR selector geometry is unavailable");
    }
    expect(selectorBox.height).toBeGreaterThanOrEqual(44);
    expect(itemBox.height).toBeGreaterThanOrEqual(44);
    expect(menuBox.x).toBeGreaterThanOrEqual(0);
    expect(menuBox.y).toBeGreaterThanOrEqual(0);
    expect(menuBox.x + menuBox.width).toBeLessThanOrEqual(viewport.width + 1);
    expect(menuBox.y + menuBox.height).toBeLessThanOrEqual(viewport.height + 1);

    const openMenuOverflow = await testPage.evaluate(() => ({
      viewport: document.documentElement.clientWidth,
      document: document.documentElement.scrollWidth,
    }));
    expect(openMenuOverflow.document).toBeLessThanOrEqual(openMenuOverflow.viewport + 1);

    await secondItem.tap();
    await expect(menu).toBeHidden();
    await expect(session.reviewDialog()).toBeVisible();
    await expect(selector).toHaveAttribute("data-pr-number", String(secondPR.number));
    await expect(session.reviewFileHeader(REVIEW_SHARED_FILE)).toBeVisible({ timeout: 20_000 });
    await expect(repositoryGroup).toHaveAttribute("data-repository-name", secondPR.repositoryName, {
      timeout: 30_000,
    });
    await expect
      .poll(() => session.reviewDiffText(), { timeout: 30_000 })
      .toContain(secondPR.marker);
    await expect.poll(() => session.reviewDiffText()).not.toContain(firstPR.marker);

    const switchedOverflow = await testPage.evaluate(() => ({
      viewport: document.documentElement.clientWidth,
      document: document.documentElement.scrollWidth,
    }));
    expect(switchedOverflow.document).toBeLessThanOrEqual(switchedOverflow.viewport + 1);
  });

  test("keeps the selector usable in the coarse-pointer tablet layout", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await testPage.setViewportSize({ width: 820, height: 900 });
    const task = await seedMultiPRReviewTask(apiClient, seedData, "Tablet Multi-PR Review E2E");
    const repositoryName = reviewRepositoryName(seedData);
    await testPage.goto(`/t/${task.id}`);

    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle();
    await expect(testPage.getByTestId("tablet-task-layout")).toBeVisible();

    await testPage.evaluate(() => window.dispatchEvent(new CustomEvent("open-review-dialog")));
    await expect(session.reviewDialog()).toBeVisible();
    const dialogSelector = session.reviewPRSelectorTrigger();
    await expect(dialogSelector).toBeVisible();
    const [dialogSelectorBox, toolbarBox] = await Promise.all([
      dialogSelector.boundingBox(),
      dialogSelector.locator("xpath=../..").boundingBox(),
    ]);
    if (!dialogSelectorBox || !toolbarBox) {
      throw new Error("Tablet Review selector geometry is unavailable");
    }
    expect(Math.round(dialogSelectorBox.height)).toBeGreaterThanOrEqual(44);
    expect(toolbarBox.height).toBeGreaterThanOrEqual(44);

    await dialogSelector.tap();
    await session.reviewPRSelectorItem(REVIEW_OWNER, repositoryName, REVIEW_PRS[1].number).tap();
    await expect(dialogSelector).toHaveAttribute("data-pr-number", String(REVIEW_PRS[1].number));
    await expect.poll(() => session.reviewDiffText()).toContain(REVIEW_PRS[1].marker);
  });
});
