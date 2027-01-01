import { test, checkRepositorySetting } from "../../helpers/repository-order";
import { expect } from "../../fixtures/test-base";

for (const width of [390, 767, 768, 900]) {
  test(`touch help preserves the draft and returns focus at ${width}px`, async ({ testPage }) => {
    await testPage.setViewportSize({ width, height: 844 });
    await testPage.goto("/settings/preferences/task-behavior");
    const order = testPage.locator("#repository-order");
    await expect(order).toBeVisible();
    const orderBox = (await order.boundingBox())!;
    expect(orderBox.x + orderBox.width).toBeLessThanOrEqual(width);
    expect(orderBox.height).toBeGreaterThanOrEqual(44);
    const description = (await testPage.locator("#mcp-task-profile-description").boundingBox())!;
    const choices = testPage.locator('label[for^="mcp-task-profile-"]');
    await expect(choices).toHaveCount(2);
    const first = (await choices.nth(0).boundingBox())!;
    const second = (await choices.nth(1).boundingBox())!;
    expect(first.y).toBeGreaterThanOrEqual(description.y + description.height);
    expect(Math.abs(first.x - description.x)).toBeLessThanOrEqual(1);
    expect(first.height).toBeGreaterThanOrEqual(44);
    expect(second.height).toBeGreaterThanOrEqual(44);
    if (width < 768) {
      expect(second.y).toBeGreaterThanOrEqual(first.y + first.height);
    } else {
      expect(Math.abs(first.y - second.y)).toBeLessThanOrEqual(1);
    }
    const toggle = testPage.locator("#creation-auto-focus");
    await toggle.tap();
    const draft = await toggle.getAttribute("aria-checked");
    const info = testPage.getByRole("button", {
      name: "About Profile for Tasks Created by Agents",
    });
    const box = await info.boundingBox();
    expect(box!.width).toBeGreaterThanOrEqual(44);
    expect(box!.height).toBeGreaterThanOrEqual(44);
    await info.tap();
    const drawer = testPage.getByRole("dialog", { name: "Profile for Tasks Created by Agents" });
    await expect(drawer).toBeVisible();
    await expect(drawer).toContainText("create_task_kandev");
    const drawerBox = await drawer.boundingBox();
    expect(drawerBox!.x).toBeGreaterThanOrEqual(0);
    expect(drawerBox!.x + drawerBox!.width).toBeLessThanOrEqual(width);
    await drawer.getByRole("button", { name: "Close", exact: true }).tap();
    await expect(info).toBeFocused();
    await expect(toggle).toHaveAttribute("aria-checked", draft!);
    await testPage.getByRole("tab", { name: "Runtime", exact: true }).tap();
    await expect(testPage.getByTestId("message-queue-max-per-session")).toBeVisible();
    await expect(testPage.getByTestId("task-behavior-settings").locator("details")).toHaveCount(0);
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).toBe(true);
    await testPage
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Reset", exact: true })
      .tap();
  });
}

test("long translated descriptions and help stay inside the phone viewport", async ({
  testPage,
}) => {
  await testPage.goto("/settings/preferences/task-behavior");
  await testPage.evaluate(() => {
    document.cookie = "kandev_locale=pseudo; path=/; max-age=31536000; SameSite=Lax";
  });
  await testPage.reload();
  await expect(testPage.locator("html")).toHaveAttribute("lang", "pseudo");
  const titleInfo = testPage.locator(
    '[data-settings-target="setting-agent-generated-task-titles"] [data-settings-info]',
  );
  await titleInfo.tap();
  const drawer = testPage.getByRole("dialog");
  await expect(drawer).toBeVisible();
  const box = await drawer.boundingBox();
  expect(box!.x).toBeGreaterThanOrEqual(0);
  expect(box!.x + box!.width).toBeLessThanOrEqual(testPage.viewportSize()!.width);
  expect(
    await testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
  ).toBe(true);
  await testPage.keyboard.press("Escape");
  await expect(titleInfo).toBeFocused();
});

// @covers AC-TASKS-REPO-ORDER-002.1, AC-TASKS-REPO-ORDER-002.4, AC-TASKS-REPO-ORDER-002.5
test("repository order in settings", async ({ testPage, orderApi: apiClient }) => {
  test.setTimeout(90000);
  await checkRepositorySetting(testPage, apiClient, true);
});
