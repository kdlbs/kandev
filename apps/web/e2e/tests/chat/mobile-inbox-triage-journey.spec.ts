// @covers AC-UI-INBOX-TRIAGE-001.6, AC-UI-INBOX-TRIAGE-002.3, AC-UI-INBOX-TRIAGE-002.8, AC-UI-INBOX-TRIAGE-003.2
import { test } from "../../fixtures/test-base";
import { runInboxTriageJourney } from "./inbox-triage-journey.helpers";

test.describe("Phone integrated Inbox triage journey", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({ AGENTCTL_AUTO_APPROVE_PERMISSIONS: "false" });
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart({ AGENTCTL_AUTO_APPROVE_PERMISSIONS: "true" });
  });

  test("clears the mixed Inbox while another route stays current", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(240_000);
    await runInboxTriageJourney({
      page: testPage,
      apiClient,
      seedData,
      backend,
      prCapture,
      touch: true,
    });
  });
});
