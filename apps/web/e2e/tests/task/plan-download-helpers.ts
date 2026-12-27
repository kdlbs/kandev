import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import { readFile } from "node:fs/promises";
import { expect, type Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import { planScript } from "../../helpers/seed-session-messages";
import { SessionPage } from "../../pages/session-page";

const INITIAL = "## Plan\n\nOriginal plan.";
export const EXPECTED = "## Plan\n\nOriginal plan. Café 🌍\n\nNext line 雪";

export async function openDownloadPlan(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  mobile: boolean,
) {
  const task = await api.createTaskWithAgent(
    seed.workspaceId,
    "Plan download",
    seed.agentProfileId,
    {
      description: planScript(INITIAL),
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
      repository_ids: [seed.repositoryId],
    },
  );
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await expect.poll(() => api.getTaskPlan(task.id), { timeout: 30_000 }).not.toBeNull();
  await session.waitForChatIdle({ timeout: 45_000 });
  await session.composerReady();
  if (mobile || !(await session.planPanel.isVisible())) await session.togglePlanMode();
  if (mobile) await switchMobileTaskView(page, "Plan");
  const panel = page.getByTestId("plan-panel");
  await expect(panel).toContainText("Original plan.");
  const editor = panel.locator(".ProseMirror");
  await editor.click();
  await page.keyboard.press(process.platform === "darwin" ? "Meta+End" : "Control+End");
  await page.keyboard.insertText(" Café 🌍");
  await page.keyboard.press("Enter");
  await page.keyboard.insertText("Next line 雪");
  await expect(editor).toContainText("Next line 雪");
  await expect
    .poll(() => api.getTaskPlan(task.id), { timeout: 30_000 })
    .toMatchObject({
      content: EXPECTED,
    });
  await expect(panel.getByTestId("plan-toolbar-implement-button")).toBeEnabled();
  return { panel, taskId: task.id };
}

export async function checkDownload(page: Page, mobile: boolean) {
  const panel = page.getByTestId("plan-panel");
  const button = panel.getByRole("button", { name: "Download", exact: true });
  await expect(button).toBeEnabled();
  const downloadPromise = page.waitForEvent("download");
  if (mobile) await button.tap();
  else {
    await button.focus();
    await page.keyboard.press("Enter");
  }
  const download = await downloadPromise;
  expect(download.suggestedFilename()).toBe("plan.md");
  const path = await download.path();
  expect(path).not.toBeNull();
  expect(await readFile(path!, "utf8")).toBe(EXPECTED);
  await expect(panel.locator(".ProseMirror")).toContainText("Café 🌍");
  await expect(panel.locator(".ProseMirror")).toContainText("Next line 雪");
}

// @covers AC-UI-PANEL-TOOLBARS-001.8
export async function checkGeometry(
  page: Page,
  touchSize: boolean,
  draft: "populated" | "empty" = "populated",
) {
  const panel = page.getByTestId("plan-panel");
  const button = panel.getByRole("button", { name: "Download", exact: true });
  const implement = panel.getByTestId("plan-toolbar-implement-control");
  if (draft === "empty") await expect(implement).toBeHidden();
  else await expect(implement).toBeVisible();
  await expect(panel.getByTestId("plan-rewind-button")).toBeVisible();

  const geometry = await button.evaluate((element) => {
    const header = element.closest("[data-panel-header]")!;
    const bounds = header.getBoundingClientRect();
    const style = getComputedStyle(header);
    const frame = header
      .querySelector('[data-testid="plan-toolbar-implement-control"]')
      ?.getBoundingClientRect();
    const history = header
      .querySelector('[data-testid="plan-rewind-button"]')!
      .getBoundingClientRect();
    const download = element.getBoundingClientRect();
    const controls = Array.from(header.querySelectorAll("button"), (control) => {
      const { left, right, top, bottom } = control.getBoundingClientRect();
      return { left, right, top, bottom };
    });
    return {
      bounds: { left: bounds.left, right: bounds.right, top: bounds.top, bottom: bounds.bottom },
      controls,
      downloadHeight: download.height,
      gap: parseFloat(getComputedStyle(element.parentElement!).columnGap),
      utilityGap: history.left - download.right,
      endOffset: bounds.right - parseFloat(style.paddingRight) - history.right,
      startOffset: frame && frame.left - bounds.left - parseFloat(style.paddingLeft),
      primaryGap: frame && download.left - frame.right,
    };
  });

  expect(Math.abs(geometry.endOffset)).toBeLessThanOrEqual(1);
  expect(Math.abs(geometry.utilityGap - geometry.gap)).toBeLessThanOrEqual(1);
  if (draft === "populated") {
    await expect(panel.getByTestId("plan-toolbar-implement-button")).toBeVisible();
    expect(geometry.primaryGap).toBeGreaterThanOrEqual(0);
    if (page.viewportSize()!.width < 768) {
      expect(Math.abs(geometry.startOffset!)).toBeLessThanOrEqual(1);
    } else {
      expect(Math.abs(geometry.primaryGap! - geometry.gap)).toBeLessThanOrEqual(1);
    }
  }
  if (!touchSize) expect(geometry.downloadHeight).toBeCloseTo(28, 0);
  for (const control of geometry.controls) {
    if (touchSize) {
      expect(control.right - control.left).toBeGreaterThanOrEqual(44);
      expect(control.bottom - control.top).toBeGreaterThanOrEqual(44);
    }
    expect(control.left).toBeGreaterThanOrEqual(geometry.bounds.left);
    expect(control.right).toBeLessThanOrEqual(geometry.bounds.right);
    expect(control.top).toBeGreaterThanOrEqual(geometry.bounds.top);
    expect(control.bottom).toBeLessThanOrEqual(geometry.bounds.bottom);
  }
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= document.documentElement.clientWidth + 1,
    ),
  ).toBe(true);
}
