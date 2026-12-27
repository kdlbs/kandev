import { test } from "../../fixtures/test-base";
import { exerciseGrokLegacyProtocol, exerciseUnifiedGrokJourney } from "./unified-grok-helpers";

// @covers AC-AGENTS-GROK-001.1, AC-AGENTS-GROK-001.2, AC-AGENTS-GROK-002.1, AC-AGENTS-GROK-002.2, AC-AGENTS-GROK-003.2
test.describe("unified Grok CLI setup through session recovery", () => {
  test("discovers one Grok entry, retries update checks, migrates safely, persists chat, and launches isolated terminals", async ({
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

  test("supports legacy models and modes responses without typed configOptions", async ({
    testPage,
    backend,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await exerciseGrokLegacyProtocol({
      page: testPage,
      backend,
      api: apiClient,
      seed: seedData,
    });
  });
});
