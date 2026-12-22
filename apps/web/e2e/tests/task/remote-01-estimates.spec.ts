import { expect, test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import { openCreateTaskDialog } from "../../helpers/create-task-dialog";
import { KanbanPage } from "../../pages/kanban-page";
import { expectTaskDescription } from "../../pages/task-description-editor";
import {
  addLocalRepositoryToDialog,
  createRecoveryEstimateRepository,
  createRecoveryEstimateProfiles,
  selectExecutorProfile,
} from "./remote-01-estimates-helpers";

useRegularMode();
const desktopViewport = { width: 1440, height: 900 };
const shortViewport = { width: 720, height: 450 };
test.use({ viewport: desktopViewport });
test.describe.configure({ timeout: 120_000 });

test("recovery estimates follow the selected profile without moving task controls", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}, testInfo) => {
  const profiles = await createRecoveryEstimateProfiles(apiClient, `${Date.now()}`);
  let secondRepository: { id: string; name: string } | undefined;
  try {
    secondRepository = await createRecoveryEstimateRepository(
      apiClient,
      backend,
      seedData.workspaceId,
      `${Date.now()}`,
    );
    await new KanbanPage(testPage).goto();
    await openCreateTaskDialog(testPage);
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog.getByTestId("repo-chip")).toHaveCount(1);
    const title = testPage.getByTestId("task-title-input");
    const description = testPage.getByTestId("task-description-input");
    await title.fill("Recovery estimate draft");
    await description.fill("Keep this prompt while executor profiles change.");
    const workflowRows = await dialog.getByTestId("workflow-selector-row").count();

    const selector = testPage.getByTestId("executor-profile-selector");
    await expect(
      selector.getByTestId("executor-profile-option-provider").locator("span"),
    ).toHaveText("Worktree");
    await selector.click();
    const search = testPage.getByPlaceholder("Search profiles...");
    const spritesOption = testPage.getByRole("option").filter({ hasText: profiles.sprites.name });
    const spritesSecondOption = testPage
      .getByRole("option")
      .filter({ hasText: profiles.spritesSecond.name });
    const worktreeOption = testPage.getByRole("option").filter({ hasText: profiles.worktree.name });
    const worktreeProviderLabel = worktreeOption
      .getByTestId("executor-profile-option-provider")
      .locator("span");
    const spritesProviderLabels = [spritesOption, spritesSecondOption].map((option) =>
      option.getByTestId("executor-profile-option-provider").locator("span"),
    );
    const spritesInfo = testPage.getByRole("button", {
      name: `View recovery estimates for ${profiles.sprites.name}`,
    });
    await expect(spritesOption).toBeVisible();
    await expect(spritesSecondOption).toBeVisible();
    await expect(worktreeOption).toBeVisible();
    await expect(worktreeProviderLabel).toHaveText("Worktree");
    for (const providerLabel of spritesProviderLabels) {
      await expect(providerLabel).toHaveText("Sprites.dev");
    }
    const providerLabelWidth = await worktreeProviderLabel.evaluate((element) => ({
      visible: element.clientWidth,
      content: element.scrollWidth,
    }));
    expect(providerLabelWidth.content).toBeLessThanOrEqual(providerLabelWidth.visible);
    for (const providerLabel of spritesProviderLabels) {
      const width = await providerLabel.evaluate((element) => ({
        visible: element.clientWidth,
        content: element.scrollWidth,
      }));
      expect(width.content).toBeLessThanOrEqual(width.visible);
    }
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("desktop-unfiltered-profile-menu.png"),
    });
    await expect(spritesOption).not.toContainText("Files stay until the workspace is removed");
    await expect(spritesInfo).toBeVisible();
    await search.fill("profile that does not exist");
    await expect(spritesOption).toHaveCount(0);
    await expect(spritesInfo).toHaveCount(0);
    await search.fill(profiles.sprites.name);
    await expect(spritesInfo).toBeVisible();
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("desktop-profile-menu.png"),
    });
    await spritesInfo.focus();
    await spritesInfo.hover();
    const rowTooltip = testPage.locator('[data-slot="tooltip-content"]');
    await expect(rowTooltip).toContainText("Files stay until the workspace is removed");
    await expect(rowTooltip).toContainText("Missed messages can be restored");
    await testPage.keyboard.press("Escape");
    await expect(rowTooltip).toHaveCount(0);
    await expect(testPage.getByRole("listbox")).toBeVisible();
    await expect(search).toHaveValue(profiles.sprites.name);
    await spritesInfo.focus();
    await testPage.keyboard.press("Enter");
    await expect(rowTooltip).toContainText("Files stay until the workspace is removed");
    await expect(testPage.getByRole("listbox")).toBeVisible();
    await expect(search).toHaveValue(profiles.sprites.name);
    await expect(selector).toContainText(profiles.worktree.name);
    await testPage.keyboard.press("Escape");
    await expect(testPage.getByRole("listbox")).toBeVisible();
    await expect(search).toHaveValue(profiles.sprites.name);
    await spritesOption.click();
    await expect(selector).toContainText(profiles.sprites.name);
    const selectedProviderLabel = selector
      .getByTestId("executor-profile-option-provider")
      .locator("span");
    await expect(selectedProviderLabel).toHaveText("Sprites.dev");
    const selectedProviderWidth = await selectedProviderLabel.evaluate((element) => ({
      visible: element.clientWidth,
      content: element.scrollWidth,
    }));
    expect(selectedProviderWidth.content).toBeLessThanOrEqual(selectedProviderWidth.visible);

    await expect(testPage.getByTestId("submit-start-agent")).toBeVisible();
    const estimateTrigger = testPage.getByRole("button", { name: "View recovery estimates" });
    await expect(estimateTrigger).toHaveCount(1);
    await estimateTrigger.hover();
    const tooltip = testPage.locator('[data-slot="tooltip-content"]');
    const estimate = tooltip.locator(':scope > [data-testid="executor-recovery-estimate"]');
    await expect(estimate).toBeVisible();
    await expect(estimate).toHaveCount(1);
    await expect(estimate).toContainText("Files stay until the workspace is removed");
    await expect(estimate).toContainText("Missed messages can be restored");
    await expect(testPage.getByRole("listbox")).toHaveCount(0);
    await expect(selector).toContainText(profiles.sprites.name);
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("desktop-sprites-estimates.png"),
    });

    await selector.click();
    await expect(testPage.getByRole("listbox")).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(selector).toBeFocused();
    await testPage.keyboard.press("Tab");
    await expect(estimateTrigger).toBeFocused();
    await expect(estimate).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(tooltip).toHaveCount(0);
    await expect(estimateTrigger).toBeFocused();

    await selectExecutorProfile(testPage, profiles.limited.name);
    await expect(estimateTrigger).toHaveCount(1);
    await estimateTrigger.hover();
    await expect(estimate).toContainText("Files may be lost if the machine is replaced");
    await expect(estimate).toContainText("Some messages may be lost if the connection drops");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("desktop-limited-estimates.png"),
    });

    await selectExecutorProfile(testPage, profiles.local.name);
    await expect(testPage.getByRole("button", { name: "View recovery estimates" })).toHaveCount(1);
    await expect(testPage.locator('[data-slot="tooltip-content"]')).toHaveCount(0);
    await expect(title).toHaveValue("Recovery estimate draft");
    await expectTaskDescription(description, "Keep this prompt while executor profiles change.");
    await expect(dialog.getByTestId("workflow-selector-row")).toHaveCount(workflowRows);
    await expect(testPage.getByTestId("submit-start-agent")).toBeVisible();
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("desktop-local-estimates.png"),
    });

    await selectExecutorProfile(testPage, profiles.worktree.name);
    await expect(testPage.getByRole("button", { name: "View recovery estimates" })).toHaveCount(1);
    const notice = testPage.getByTestId("task-create-dialog-supporting-notice");
    const cancel = testPage.getByTestId("submit-cancel");
    const startButton = testPage.getByTestId("submit-start-agent");
    await expect(notice).toBeVisible();
    await expect(notice).toContainText("A git worktree will be created from the base branch.");
    const [noticeBox, cancelBox, startBoxForAlignment] = await Promise.all([
      notice.boundingBox(),
      cancel.boundingBox(),
      startButton.boundingBox(),
    ]);
    expect(noticeBox).not.toBeNull();
    expect(cancelBox).not.toBeNull();
    expect(startBoxForAlignment).not.toBeNull();
    const noticeCenter = noticeBox!.y + noticeBox!.height / 2;
    expect(Math.abs(noticeCenter - (cancelBox!.y + cancelBox!.height / 2))).toBeLessThanOrEqual(1);
    expect(
      Math.abs(noticeCenter - (startBoxForAlignment!.y + startBoxForAlignment!.height / 2)),
    ).toBeLessThanOrEqual(1);

    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("desktop-worktree-footer-1440x900.png"),
    });
    await prCapture.screenshot("task-picker-worktree-footer-full-desktop", {
      caption: "The Worktree notice and task actions stay aligned in the full desktop picker.",
    });

    // A 720×450 CSS viewport matches the layout viewport of a 1440×900
    // screen at 200% browser zoom.
    await testPage.setViewportSize(shortViewport);
    await expect(notice).toBeVisible();
    await expect(cancel).toBeVisible();
    await expect(startButton).toBeVisible();
    const startBox = await startButton.boundingBox();
    const singleNoticeHeight = (await notice.boundingBox())?.height ?? 0;
    const viewport = testPage.viewportSize();
    expect(startBox).not.toBeNull();
    expect(viewport).not.toBeNull();
    expect(startBox!.x).toBeGreaterThanOrEqual(0);
    expect(startBox!.y).toBeGreaterThanOrEqual(0);
    expect(startBox!.x + startBox!.width).toBeLessThanOrEqual(viewport!.width);
    expect(startBox!.y + startBox!.height).toBeLessThanOrEqual(viewport!.height);
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("desktop-worktree-footer-200-percent.png"),
    });
    await prCapture.screenshot("task-picker-worktree-footer-200-percent", {
      caption: "The Worktree notice stays aligned with task actions at a short desktop viewport.",
    });

    await testPage.setViewportSize(desktopViewport);
    await addLocalRepositoryToDialog(testPage, secondRepository.name);
    await expect(dialog.getByTestId("repo-chip")).toHaveCount(2);
    await testPage.setViewportSize(shortViewport);
    await expect(notice).toContainText(
      "A git worktree will be created for each repository in a parent folder. The agent runs in that parent folder so it can see every worktree side by side.",
    );
    const multiNoticeBox = await notice.boundingBox();
    expect(multiNoticeBox).not.toBeNull();
    expect(multiNoticeBox!.height).toBeGreaterThan(singleNoticeHeight);
    await expect(startButton).toBeVisible();
    const [multiCancelBox, multiStartBox] = await Promise.all([
      cancel.boundingBox(),
      startButton.boundingBox(),
    ]);
    const wrappedViewport = testPage.viewportSize();
    expect(multiCancelBox).not.toBeNull();
    expect(multiStartBox).not.toBeNull();
    expect(wrappedViewport).not.toBeNull();
    expect(multiCancelBox!.y).toBeGreaterThanOrEqual(0);
    expect(multiStartBox!.y).toBeGreaterThanOrEqual(0);
    expect(multiCancelBox!.y + multiCancelBox!.height).toBeLessThanOrEqual(wrappedViewport!.height);
    expect(multiStartBox!.y + multiStartBox!.height).toBeLessThanOrEqual(wrappedViewport!.height);
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("desktop-worktree-footer-multiple-repositories.png"),
    });
  } finally {
    await profiles.cleanup();
    if (secondRepository)
      await apiClient.deleteRepository(secondRepository.id).catch(() => undefined);
  }
});
