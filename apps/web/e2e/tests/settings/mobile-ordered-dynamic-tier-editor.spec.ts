import { test } from "../../fixtures/test-base";
import { verifyOrderedTierEditor } from "./ordered-dynamic-tier-editor-helpers";

// @covers AC-AGENTS-ORDERED-TIERS-001.1
test("phone users can join a tier and save its routing policy", async ({
  testPage,
  backend,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(120_000);
  await verifyOrderedTierEditor({ testPage, backend, apiClient, seedData, prCapture }, true);
});
