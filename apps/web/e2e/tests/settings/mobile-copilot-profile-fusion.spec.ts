import { test } from "../../fixtures/test-base";
import { verifyFusion } from "./copilot-profile-fusion-helpers";

// @covers AC-AGENTS-COPILOT-FUSION-001.1, AC-AGENTS-COPILOT-FUSION-001.2, AC-AGENTS-COPILOT-FUSION-001.4
test("selects and removes a Fusion tier in the phone model sheet", async ({
  testPage,
  apiClient,
  prCapture,
}) => {
  await verifyFusion(testPage, apiClient, true, prCapture);
});
