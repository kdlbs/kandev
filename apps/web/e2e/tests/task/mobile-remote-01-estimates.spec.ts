import { expect, test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import { expectTaskDescription } from "../../pages/task-description-editor";
import {
  createRecoveryEstimateProfiles,
  selectExecutorProfile,
} from "./remote-01-estimates-helpers";

useRegularMode();

test("phone recovery estimate sheet follows the selected profile and preserves the draft", async ({
  testPage,
  apiClient,
  prCapture,
}, testInfo) => {
  test.setTimeout(120_000);
  const profiles = await createRecoveryEstimateProfiles(
    apiClient,

    `phone-${Date.now()}`,
  );
  try {
    const mobile = new MobileKanbanPage(testPage);
    await mobile.goto();
    await mobile.mobileFab.tap();
    await testPage.getByTestId("mobile-repository-manager").tap();
    const sheet = testPage.getByTestId("mobile-repository-sheet-content");
    await expect(sheet).toBeVisible();
    await expect(sheet.getByTestId("repo-chip")).toHaveCount(1);
    await testPage.getByTestId("mobile-repository-done").tap();
    const title = testPage.getByTestId("task-title-input");
    const description = testPage.getByTestId("task-description-input");
    await title.fill("Phone recovery estimate draft");
    await description.fill("Keep this prompt while executor profiles change.");

    const selector = testPage.getByTestId("executor-profile-selector");
    await selector.tap();
    const outerPicker = testPage.getByTestId("executor-profile-selector-dropdown");
    await expect(outerPicker).toBeVisible();
    const search = testPage.getByPlaceholder("Search profiles...");
    const spritesOption = testPage.getByRole("option").filter({ hasText: profiles.sprites.name });
    const spritesSecondOption = testPage
      .getByRole("option")
      .filter({ hasText: profiles.spritesSecond.name });
    const spritesInfo = testPage.getByRole("button", {
      name: `View recovery estimates for ${profiles.sprites.name}`,
    });
    await expect(spritesOption).toBeVisible();
    await expect(spritesSecondOption).toBeVisible();
    await expect(spritesOption).not.toContainText("Files stay until the workspace is removed");

    const phoneViewport = testPage.viewportSize();
    expect(phoneViewport).not.toBeNull();
    await testPage.setViewportSize({ width: 639, height: phoneViewport!.height });
    await expect.poll(() => testPage.evaluate(() => window.innerWidth)).toBe(639);
    for (const option of [spritesOption, spritesSecondOption]) {
      await expect(option.getByTestId("executor-profile-option-provider")).toBeHidden();
      await expect(option.getByTestId("executor-profile-option-name")).toBeVisible();
    }
    await testPage.setViewportSize({ width: 640, height: phoneViewport!.height });
    await expect.poll(() => testPage.evaluate(() => window.innerWidth)).toBe(640);
    for (const option of [spritesOption, spritesSecondOption]) {
      const providerLabel = option.getByTestId("executor-profile-option-provider").locator("span");
      await expect(providerLabel).toBeVisible();
      const width = await providerLabel.evaluate((element) => ({
        visible: element.clientWidth,
        content: element.scrollWidth,
      }));
      expect(width.visible).toBeGreaterThan(0);
      expect(width.content).toBeLessThanOrEqual(width.visible);
      await expect(providerLabel).toHaveText("Sprites.dev");
    }
    await testPage.setViewportSize({ width: 320, height: phoneViewport!.height });
    await expect.poll(() => testPage.evaluate(() => window.innerWidth)).toBe(320);
    const profileWidths = await Promise.all(
      [spritesOption, spritesSecondOption].map(async (option) => {
        const name = option.getByTestId("executor-profile-option-name");
        const provider = option.getByTestId("executor-profile-option-provider");
        const [nameWidth, providerWidth] = await Promise.all([
          name.evaluate((element) => ({
            visible: element.clientWidth,
            content: element.scrollWidth,
          })),
          provider.evaluate((element) => element.clientWidth),
        ]);
        const optionWidth = await option.evaluate((element) => element.clientWidth);
        return { nameWidth, providerWidth, optionWidth };
      }),
    );
    for (const { nameWidth, providerWidth, optionWidth } of profileWidths) {
      expect(
        nameWidth.visible,
        JSON.stringify({ nameWidth, providerWidth, optionWidth }),
      ).toBeGreaterThanOrEqual(140);
      expect(nameWidth.content).toBeGreaterThan(nameWidth.visible);
      expect(providerWidth).toBe(0);
    }
    await expect(spritesOption.getByTestId("executor-profile-option-name")).toHaveText(
      /^Northstar Sprite Profile/,
    );
    await expect(spritesSecondOption.getByTestId("executor-profile-option-name")).toHaveText(
      /^Southstar Sprite Profile/,
    );
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("phone-profile-menu-320px.png"),
    });
    await testPage.setViewportSize(phoneViewport!);
    await expect.poll(() => testPage.evaluate(() => window.innerWidth)).toBe(phoneViewport!.width);

    await search.fill("profile that does not exist");
    await expect(spritesOption).toHaveCount(0);
    await expect(spritesInfo).toHaveCount(0);
    await search.fill(profiles.sprites.name);
    await expect(spritesInfo).toBeVisible();
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("phone-profile-menu.png"),
    });
    await spritesInfo.tap();
    const rowEstimateSheet = testPage.getByRole("dialog", { name: "Recovery estimates" });
    await expect(rowEstimateSheet).toBeVisible();
    await expect(rowEstimateSheet.getByTestId("executor-recovery-estimate")).toContainText(
      "Files stay until the workspace is removed",
    );
    await expect(rowEstimateSheet.getByTestId("executor-recovery-estimate")).toContainText(
      "Missed messages can be restored",
    );
    await testPage.keyboard.press("Escape");
    await expect(rowEstimateSheet).toHaveCount(0);
    await expect(outerPicker).toBeVisible();
    await expect(search).toHaveValue(profiles.sprites.name);
    await spritesInfo.focus();
    await testPage.keyboard.press("Enter");
    await expect(rowEstimateSheet).toBeVisible();
    await expect(outerPicker).toBeVisible();
    await expect(search).toHaveValue(profiles.sprites.name);
    await expect(selector).toContainText(profiles.worktree.name);
    await testPage.keyboard.press("Escape");
    await expect(rowEstimateSheet).toHaveCount(0);
    await expect(outerPicker).toBeVisible();
    await expect(search).toHaveValue(profiles.sprites.name);
    await spritesOption.click();
    await expect(selector).toContainText(profiles.sprites.name);
    await expect(outerPicker).toHaveCount(0);

    await testPage.setViewportSize({ width: 320, height: phoneViewport!.height });
    const [triggerNameWidth, triggerProvider] = await Promise.all([
      selector.getByTestId("executor-profile-option-name").evaluate((element) => ({
        visible: element.clientWidth,
        content: element.scrollWidth,
      })),
      selector.getByTestId("executor-profile-option-provider"),
    ]);
    expect(triggerNameWidth.visible).toBeGreaterThanOrEqual(140);
    expect(triggerNameWidth.content).toBeGreaterThan(triggerNameWidth.visible);
    await expect(triggerProvider).toBeHidden();
    await expect(selector.getByTestId("executor-profile-option-name")).toHaveText(
      /^Northstar Sprite Profile/,
    );
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("phone-profile-trigger-320px.png"),
    });
    await testPage.setViewportSize(phoneViewport!);

    await expect(testPage.getByTestId("submit-start-agent")).toBeVisible();
    const estimateTrigger = testPage.getByRole("button", { name: "View recovery estimates" });
    await expect(estimateTrigger).toHaveCount(1);
    const triggerBox = await estimateTrigger.boundingBox();
    const selectorBox = await selector.boundingBox();
    expect(triggerBox).not.toBeNull();
    expect(selectorBox).not.toBeNull();
    expect(triggerBox!.height).toBeGreaterThanOrEqual(44);
    expect(triggerBox!.width).toBeGreaterThanOrEqual(44);
    expect(
      Math.abs(triggerBox!.y + triggerBox!.height / 2 - (selectorBox!.y + selectorBox!.height / 2)),
    ).toBeLessThanOrEqual(3);

    await estimateTrigger.tap();
    const estimateSheet = testPage.getByRole("dialog", { name: "Recovery estimates" });
    await expect(estimateSheet.getByRole("heading", { name: "Recovery estimates" })).toBeVisible();
    const estimate = estimateSheet.getByTestId("executor-recovery-estimate");
    await expect(estimate).toContainText("Files stay until the workspace is removed");
    await expect(estimate).toContainText("Missed messages can be restored");
    const drawerContent = estimateSheet;
    await waitForFiniteAnimations(drawerContent);
    const standardGeometry = await estimateGeometry(drawerContent, estimate);
    expect(standardGeometry.leftInset).toBeGreaterThanOrEqual(24);
    expect(standardGeometry.rightInset).toBeGreaterThanOrEqual(24);
    expect(standardGeometry.bottomInset).toBeGreaterThanOrEqual(24);
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("phone-sprites-estimates.png"),
    });
    const standardViewport = testPage.viewportSize();
    expect(standardViewport).not.toBeNull();
    await testPage.setViewportSize({ width: 320, height: standardViewport!.height });
    await expect.poll(() => testPage.evaluate(() => window.innerWidth)).toBe(320);
    const narrowGeometry = await estimateGeometry(drawerContent, estimate);
    expect(narrowGeometry.leftInset).toBeGreaterThanOrEqual(24);
    expect(narrowGeometry.rightInset).toBeGreaterThanOrEqual(24);
    expect(narrowGeometry.bottomInset).toBeGreaterThanOrEqual(24);
    expect(
      await testPage.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).toBe(true);
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("phone-sprites-estimates-320px.png"),
    });
    await testPage.setViewportSize({
      width: standardViewport!.width,
      height: standardViewport!.height,
    });
    await expect
      .poll(() => testPage.evaluate(() => window.innerWidth))
      .toBe(standardViewport!.width);
    await testPage.keyboard.press("Escape");
    await expect(estimateSheet).toHaveCount(0);
    await expect(estimateTrigger).toBeFocused();

    await selectExecutorProfile(testPage, profiles.limited.name);
    await estimateTrigger.tap();
    await expect(estimateSheet.getByTestId("executor-recovery-estimate")).toContainText(
      "Files may be lost if the machine is replaced",
    );
    await expect(estimateSheet.getByTestId("executor-recovery-estimate")).toContainText(
      "Some messages may be lost if the connection drops",
    );
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("phone-limited-estimates.png"),
    });
    await testPage.keyboard.press("Escape");

    await selectExecutorProfile(testPage, profiles.local.name);
    await expect(testPage.getByRole("button", { name: "View recovery estimates" })).toHaveCount(1);
    await expect(estimateSheet).toHaveCount(0);
    await expect(title).toHaveValue("Phone recovery estimate draft");
    await expectTaskDescription(description, "Keep this prompt while executor profiles change.");
    await expect(testPage.getByTestId("submit-start-agent")).toBeVisible();
    const startBox = await testPage.getByTestId("submit-start-agent").boundingBox();
    const viewport = testPage.viewportSize();
    expect(startBox).not.toBeNull();
    expect(viewport).not.toBeNull();
    expect(startBox!.x).toBeGreaterThanOrEqual(0);
    expect(startBox!.x + startBox!.width).toBeLessThanOrEqual(viewport!.width);
    expect(startBox!.y + startBox!.height).toBeLessThanOrEqual(viewport!.height);
    expect(
      await testPage.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).toBe(true);
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("phone-local-estimates.png"),
    });

    await selectExecutorProfile(testPage, profiles.worktree.name);
    await expect(testPage.getByRole("button", { name: "View recovery estimates" })).toHaveCount(1);
    const notice = testPage.getByTestId("task-create-dialog-supporting-notice");
    await expect(notice).toBeVisible();
    await expect(notice).toContainText("A git worktree will be created from the base branch.");
    await expect(testPage.getByTestId("submit-start-agent")).toBeVisible();
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("phone-worktree-footer.png"),
    });
    await prCapture.screenshot("task-picker-worktree-footer-phone", {
      caption: "The Worktree notice remains visible beside task actions on a phone.",
    });
  } finally {
    await profiles.cleanup();
  }
});

async function estimateGeometry(
  drawerContent: import("@playwright/test").Locator,
  estimate: import("@playwright/test").Locator,
) {
  const [drawerBox, estimateBox] = await Promise.all([
    drawerContent.boundingBox(),
    estimate.boundingBox(),
  ]);
  expect(drawerBox).not.toBeNull();
  expect(estimateBox).not.toBeNull();
  return {
    leftInset: estimateBox!.x - drawerBox!.x,
    rightInset: drawerBox!.x + drawerBox!.width - estimateBox!.x - estimateBox!.width,
    bottomInset: drawerBox!.y + drawerBox!.height - estimateBox!.y - estimateBox!.height,
  };
}
