import { test } from "../../fixtures/test-base";
import { runSpritesSandboxJourney } from "./sprites-sandboxes-flow";

test("confirms, destroys and retries Sprites sandboxes", async ({
  testPage,
  apiClient,
  prCapture,
}) => {
  test.setTimeout(180_000);
  await testPage.setViewportSize({ width: 1440, height: 900 });
  await runSpritesSandboxJourney(testPage, apiClient, false, prCapture);
});
