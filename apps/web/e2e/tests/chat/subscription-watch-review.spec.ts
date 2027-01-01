import { test } from "../../fixtures/test-base";
import { runWatchRecovery } from "./subscription-watch-review-helpers";

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-005.7, AC-TASKS-AGENT-SUBSCRIPTIONS-005.12, AC-TASKS-AGENT-SUBSCRIPTIONS-005.13
test("chip scopes sessions and distinguishes initial, cached and empty errors", async ({
  apiClient,
  seedData,
  testPage,
}, testInfo) => {
  await runWatchRecovery(apiClient, seedData, testPage, testInfo);
});
