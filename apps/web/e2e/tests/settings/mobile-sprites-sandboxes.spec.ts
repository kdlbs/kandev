import { test } from "../../fixtures/test-base";
import { runSpritesSandboxJourney } from "./sprites-sandboxes-flow";

test("phone confirms, destroys and retries Sprites sandboxes", async ({
  testPage,
  apiClient,
  prCapture,
}) => {
  test.setTimeout(180_000);
  await testPage.setViewportSize({ width: 390, height: 844 });
  await runSpritesSandboxJourney(testPage, apiClient, true, prCapture);
});
