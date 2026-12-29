import { test } from "../../fixtures/test-base";
import {
  conditionalAgentJourney,
  importRuleWarning,
  stepSummaryJourney,
} from "./workflow-conditional-agent-helpers";
test("desktop conditional reviewer follows the initial agent", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120000);
  await conditionalAgentJourney(testPage, apiClient, seedData, false);
});
test("desktop imported rule warning", async ({ testPage, seedData }) => {
  await importRuleWarning(testPage, seedData.workspaceId, false);
});
test("desktop step panel shows customized settings", async ({ testPage, apiClient, seedData }) => {
  await stepSummaryJourney(testPage, apiClient, seedData, false);
});
