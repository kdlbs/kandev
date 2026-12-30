import { test } from "../../fixtures/test-base";
import { runAgentSubscriptionJourney } from "./agent-subscriptions-helpers";

test.setTimeout(120_000);

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-001.1, AC-TASKS-AGENT-SUBSCRIPTIONS-002.1, AC-TASKS-AGENT-SUBSCRIPTIONS-004.1, AC-TASKS-AGENT-SUBSCRIPTIONS-004.2, AC-TASKS-AGENT-SUBSCRIPTIONS-005.2, AC-TASKS-AGENT-SUBSCRIPTIONS-005.3, AC-TASKS-AGENT-SUBSCRIPTIONS-005.4, AC-TASKS-AGENT-SUBSCRIPTIONS-005.5, AC-TASKS-AGENT-SUBSCRIPTIONS-005.7
test("desktop coordinator subscribes, receives one persisted wake, and removes it", async ({
  apiClient,
  seedData,
  testPage,
}, testInfo) => {
  await runAgentSubscriptionJourney(apiClient, seedData, testPage, false, testInfo);
});
