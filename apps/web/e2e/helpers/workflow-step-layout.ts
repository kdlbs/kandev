import { expect, type Locator, type Page } from "@playwright/test";

/**
 * Verifies the phone step header keeps the full step name readable beside its
 * pencil, wraps the start badge onto its own row, and constrains a long
 * completion phrase inside the step card.
 */
export async function assertWorkflowStepPhoneLayout(
  page: Page,
  panel: Locator,
  expectedName = "In Progress",
): Promise<void> {
  const name = panel.getByTestId("workflow-step-name");
  await expect(name).toHaveText(expectedName);
  const condition = panel.getByTestId("workflow-step-completion-condition");
  await expect(condition).toBeVisible();
  await expect(condition).toContainText("pass");
  const rename = panel.getByTestId("workflow-step-rename");
  const badge = panel.getByTestId("workflow-step-start-badge");
  await expect(rename).toBeVisible();
  await expect(badge).toBeVisible();

  const [panelBox, nameBox, renameBox, conditionBox, badgeBox] = await Promise.all([
    panel.boundingBox(),
    name.boundingBox(),
    rename.boundingBox(),
    condition.boundingBox(),
    badge.boundingBox(),
  ]);
  expect(panelBox).not.toBeNull();
  expect(nameBox).not.toBeNull();
  expect(renameBox).not.toBeNull();
  expect(conditionBox).not.toBeNull();
  expect(badgeBox).not.toBeNull();

  const lineMetrics = await name.evaluate((element) => {
    const range = document.createRange();
    range.selectNodeContents(element);
    const lines = Array.from(range.getClientRects()).filter(
      (rect) => rect.width > 0 && rect.height > 0,
    ).length;
    const style = getComputedStyle(element);
    return {
      lines,
      height: element.getBoundingClientRect().height,
      lineHeight: Number.parseFloat(style.lineHeight) || Number.parseFloat(style.fontSize) * 1.25,
    };
  });
  expect(lineMetrics.lines, `${expectedName} must stay on one line`).toBe(1);
  expect(lineMetrics.height).toBeLessThanOrEqual(lineMetrics.lineHeight * 1.6 + 2);

  // The pencil stays beside the name rather than wrapping onto a later row.
  expect(renameBox!.x).toBeGreaterThanOrEqual(nameBox!.x + nameBox!.width - 1);
  expect(
    Math.abs(renameBox!.y + renameBox!.height / 2 - (nameBox!.y + nameBox!.height / 2)),
  ).toBeLessThanOrEqual(6);

  // The start badge wraps below the title row instead of squeezing the title.
  expect(badgeBox!.y).toBeGreaterThanOrEqual(nameBox!.y + nameBox!.height - 1);

  for (const box of [nameBox!, renameBox!, conditionBox!, badgeBox!]) {
    expect(box.x).toBeGreaterThanOrEqual(panelBox!.x - 0.5);
    expect(box.x + box.width).toBeLessThanOrEqual(panelBox!.x + panelBox!.width + 0.5);
  }
  expect(conditionBox!.height).toBeGreaterThanOrEqual(43.5);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true,
  );
}
