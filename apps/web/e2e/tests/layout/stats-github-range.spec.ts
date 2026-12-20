import { test } from "../../fixtures/test-base";
import { checkGitHubRanges } from "./stats-github-range-helpers";

// @covers AC-INTEGRATIONS-GITHUB-PR-STATS-001.1 through .3
test("GitHub cards and chart follow the Stats range", async ({ testPage, seedData }, info) => {
  await checkGitHubRanges(testPage, seedData.workspaceId, info);
});
