import { clearWorkspaceSources } from "./create-task-workspace-contents-helpers";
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
    await clearWorkspaceSources(sheet);
    await testPage.getByTestId("mobile-repository-done").tap();
    const title = testPage.getByTestId("task-title-input");
    const description = testPage.getByTestId("task-description-input");
    await title.fill("Phone recovery estimate draft");
    await description.fill("Keep this prompt while executor profiles change.");

    await selectExecutorProfile(testPage, profiles.sprites.name);
    await expect(testPage.getByTestId("submit-start-agent")).toBeEnabled();
    const selector = testPage.getByTestId("executor-profile-selector");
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
    await expect(testPage.getByRole("button", { name: "View recovery estimates" })).toHaveCount(0);
    await expect(estimateSheet).toHaveCount(0);
    await expect(title).toHaveValue("Phone recovery estimate draft");
    await expectTaskDescription(description, "Keep this prompt while executor profiles change.");
    await expect(testPage.getByTestId("submit-start-agent")).toBeVisible();
    await expect(testPage.getByTestId("submit-start-agent")).toBeEnabled();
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
