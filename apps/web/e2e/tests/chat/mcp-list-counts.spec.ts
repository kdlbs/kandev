import { test } from "../../fixtures/test-base";
import {
  expectListCountSummaries,
  openListCountsSession,
  seedListCountsMessages,
} from "./mcp-list-counts-helpers";

// @covers AC-UI-KANDEV-MCP-TOOL-RESULTS-001.3, AC-UI-KANDEV-MCP-TOOL-RESULTS-001.4, AC-UI-KANDEV-MCP-TOOL-RESULTS-001.5
test("renders MCP list completion and counts live and after reload", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const fixture = await openListCountsSession({
    page: testPage,
    apiClient,
    seedData,
    title: "MCP list counts desktop",
  });
  const ids = await seedListCountsMessages(apiClient, fixture.sessionId, fixture.ws);

  await expectListCountSummaries(testPage, fixture.session, ids);
  await testPage.reload();
  await fixture.session.waitForLoad();
  await expectListCountSummaries(testPage, fixture.session, ids);
});
