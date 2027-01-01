import { test, expect } from "../../fixtures/test-base";
import { expectTodoDisclosure, openTodoTask } from "../../helpers/todo-disclosure";
import { PrAssetCapture } from "../../helpers/pr-asset-capture";

// @covers AC-UI-AGENT-TODO-LIST-PANEL-002.1 and .3
test("wide coarse desktop opens session todos with CDP touch", async ({
  coarseDesktopTestPage: page,
  apiClient,
  seedData,
}, testInfo) => {
  test.setTimeout(90_000);
  const capture = new PrAssetCapture(page, testInfo.file, { captureKey: "wide" });
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("Emulation.setTouchEmulationEnabled", { enabled: true, maxTouchPoints: 1 });
  const trigger = await openTodoTask(page, apiClient, seedData);
  expect(await page.evaluate(() => matchMedia("(pointer: coarse)").matches)).toBe(true);
  const box = await trigger.boundingBox();
  expect(box).not.toBeNull();
  expect(box!.width).toBeGreaterThanOrEqual(44);
  expect(box!.height).toBeGreaterThanOrEqual(44);
  const point = { x: box!.x + box!.width / 2, y: box!.y + box!.height / 2 };
  await cdp.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [point] });
  await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
  const content = await expectTodoDisclosure(page, "touch");
  await capture.screenshot("wide-coarse-todos", {
    page,
    caption: "Wide touch device showing the session checklist",
  });
  capture.flush();
  await expect(page.getByTestId("todo-indicator-drawer")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(content).toBeHidden();
  await expect(trigger).toBeFocused();
});

// @covers AC-UI-AGENT-TODO-LIST-PANEL-002.3, .5 and .8
test("fine desktop previews on hover, toggles on click and opens the panel", async ({
  testPage: page,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(90_000);
  await page.setViewportSize({ width: 1280, height: 900 });
  await apiClient.saveUserSettings({ show_todo_list_panel: true });
  const trigger = await openTodoTask(page, apiClient, seedData);
  expect(await page.evaluate(() => matchMedia("(pointer: fine)").matches)).toBe(true);
  await trigger.hover();
  await expect(page.getByRole("tooltip")).toHaveText("Implement step 5");
  await expect(page.getByTestId("todo-indicator-popover")).toHaveCount(0);
  await prCapture.screenshot("fine-desktop-todo-preview", {
    caption: "Desktop hover previewing the current item",
  });
  await trigger.click();
  const content = await expectTodoDisclosure(page, "mouse");
  await prCapture.screenshot("fine-desktop-todos", {
    caption: "Desktop click showing the session checklist",
  });
  await page.mouse.move(0, 0);
  await expect(content).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(content).toBeHidden();
  await expect(trigger).toBeFocused();
  await page.keyboard.press("Enter");
  await content.getByRole("button", { name: "Open Todos panel" }).click();
  await expect(page.getByTestId("todos-panel")).toContainText("5/9 completed");
});
