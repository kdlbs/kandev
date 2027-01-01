import { expect, test } from "../../fixtures/test-base";
import {
  expectControlHeight,
  expectPhoneAction,
  expectTouchSquareControl,
} from "../../helpers/control-sizing";
import { checkGitHubRanges } from "./stats-github-range-helpers";

// @covers AC-INTEGRATIONS-GITHUB-PR-STATS-001.1 through .3
test("GitHub cards and chart follow the Stats range", async ({ testPage, seedData }, info) => {
  await checkGitHubRanges(testPage, seedData.workspaceId, info);

  for (const width of [320, 360, 390, 768, 820, 1024]) {
    await testPage.setViewportSize({ width, height: 740 });
    const copy = testPage.getByRole("button", { name: "Copy Stats" });
    await expect(copy).toBeInViewport({ ratio: 1 });
    if (width < 768) await expectPhoneAction(copy);
    else await expectTouchSquareControl(copy);
    const dates = testPage.getByRole("group", { name: "Date range" });
    await expectControlHeight(dates, 44);
    for (const option of await dates.getByRole("radio").all()) {
      await expect(option).toBeInViewport({ ratio: 1 });
      await expectTouchSquareControl(option);
    }
  }
});
