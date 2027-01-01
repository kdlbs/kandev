import { expect, type Locator, type Page } from "@playwright/test";

/**
 * Verifies the phone step header keeps the full step name readable on the same
 * row as the start step control, and constrains a long completion phrase inside
 * the step card.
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
  const startStep = panel.getByRole("checkbox", { name: "Start step" });
  const startLabel = panel.locator("label").filter({ hasText: "Start step" });
  await expect(startStep).toBeChecked();

  const [panelBox, nameBox, startBox, conditionBox] = await Promise.all([
    panel.boundingBox(),
    name.boundingBox(),
    startLabel.boundingBox(),
    condition.boundingBox(),
  ]);
  expect(panelBox).not.toBeNull();
  expect(nameBox).not.toBeNull();
  expect(startBox).not.toBeNull();
  expect(conditionBox).not.toBeNull();

  const lineMetrics = await name.evaluate((element) => {
    const range = document.createRange();
    range.selectNodeContents(element);
    const lines = Array.from(range.getClientRects()).filter(
      (rect) => rect.width > 0 && rect.height > 0,
    ).length;
    return { lines };
  });
  expect(lineMetrics.lines, `${expectedName} must stay on one line`).toBe(1);

  // The start step control shares the name's row.
  expect(startBox!.x).toBeGreaterThanOrEqual(nameBox!.x + nameBox!.width - 1);
  expect(
    Math.abs(startBox!.y + startBox!.height / 2 - (nameBox!.y + nameBox!.height / 2)),
  ).toBeLessThanOrEqual(6);

  for (const box of [nameBox!, startBox!, conditionBox!]) {
    expect(box.x).toBeGreaterThanOrEqual(panelBox!.x - 0.5);
    expect(box.x + box.width).toBeLessThanOrEqual(panelBox!.x + panelBox!.width + 0.5);
  }
  expect(conditionBox!.height).toBeGreaterThanOrEqual(43.5);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true,
  );
}
