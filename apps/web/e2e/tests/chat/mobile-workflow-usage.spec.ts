import { expect, test } from "./native-workflow-usage-fixture";
import { waitForFiniteAnimations } from "../../helpers/pr-capture";
import { scrolledHeaderInsets, seedWorkflowUsageTask } from "./workflow-usage-helpers";

test("shows workflow usage in the phone drawer with touch targets", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  test.setTimeout(90_000);
  const task = await seedWorkflowUsageTask(
    apiClient,
    seedData,
    backend,
    testPage,
    "Phone workflow usage",
  );

  await testPage.getByTestId("app-nav-trigger").tap();
  const trigger = testPage.getByTestId("app-nav-sheet").getByTestId("conversation-usage-trigger");
  await expect(trigger).toBeVisible({ timeout: 15_000 });
  await trigger.tap();
  const drawer = testPage.getByTestId("conversation-usage-drawer");
  await expect(drawer).toBeVisible();
  await drawer.getByRole("tab", { name: "Workflow" }).tap();
  const implement = drawer.locator(`[data-step-key="${task.steps.implement}"]`);
  await expect(implement).toContainText("$3.50");
  await implement.getByRole("button").first().tap();
  await expect(implement.getByTestId("workflow-usage-visit")).toHaveCount(2);
  await drawer
    .getByTestId("workflow-usage-split")
    .getByRole("img", { name: /^Implement/ })
    .tap();
  await expect(testPage.getByRole("tooltip", { name: "Implement $3.50, 78%" })).toBeVisible();
  await waitForFiniteAnimations(drawer);

  for (const target of [
    drawer.getByRole("tab", { name: "Workflow" }),
    drawer.getByRole("radio", { name: /Agent time/ }),
    drawer.getByRole("button", { name: "Full breakdown" }),
    drawer.getByRole("button", { name: "Close" }),
    implement.getByRole("button").first(),
    implement.getByTestId("workflow-usage-visit").first().getByRole("button"),
  ]) {
    expect((await target.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  }
  await expect(drawer).toHaveCSS("overflow-y", "auto");
  const sideways = await testPage.evaluate(() => {
    const root = document.scrollingElement ?? document.documentElement;
    return root.scrollWidth > root.clientWidth + 1;
  });
  expect(sideways).toBe(false);
  // @covers AC-COSTS-STEP-USAGE-003.7
  expect(await scrolledHeaderInsets(drawer)).toMatchObject({ left: 0, right: 0 });
  await prCapture.screenshot("workflow-usage-phone", {
    caption: "Usage by workflow step in the phone drawer",
  });
});
