import { test } from "../../fixtures/test-base";
import {
  conditionalAgentJourney,
  importRuleWarning,
  stepSummaryJourney,
} from "./workflow-conditional-agent-helpers";
test("phone conditional reviewer follows the initial agent", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120000);
  await conditionalAgentJourney(testPage, apiClient, seedData, true);
});
test("phone imported rule warning", async ({ testPage, seedData }) => {
  await importRuleWarning(testPage, seedData.workspaceId, true);
});
test("phone step panel shows customized settings", async ({ testPage, apiClient, seedData }) => {
  await stepSummaryJourney(testPage, apiClient, seedData, true);
});
