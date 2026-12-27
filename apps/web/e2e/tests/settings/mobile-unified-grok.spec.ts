import { test } from "../../fixtures/test-base";
import { exerciseUnifiedGrokJourney } from "./unified-grok-helpers";

// @covers AC-AGENTS-GROK-001.1, AC-AGENTS-GROK-001.2, AC-AGENTS-GROK-002.1, AC-AGENTS-GROK-002.2, AC-AGENTS-GROK-003.2
test.describe("unified Grok CLI setup on phones", () => {
  test("retries checks, migrates safely, persists chat, and launches terminals without horizontal scrolling", async ({
    testPage,
    backend,
    apiClient,
    prCapture,
    seedData,
  }, info) => {
    test.setTimeout(180_000);
    await exerciseUnifiedGrokJourney({
      page: testPage,
      backend,
      api: apiClient,
      info,
      capture: prCapture,
      seed: seedData,
    });
  });
});
