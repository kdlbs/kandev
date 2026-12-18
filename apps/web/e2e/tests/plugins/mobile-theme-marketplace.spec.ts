import { test } from "../../fixtures/test-base";
import { themeJourney } from "./theme-marketplace-flow";

test("phone installs and removes a verified theme from a registry source", async ({
  testPage,
  apiClient,
  prCapture,
}) => {
  await testPage.setViewportSize({ width: 390, height: 844 });
  await themeJourney(testPage, apiClient, prCapture);
});
