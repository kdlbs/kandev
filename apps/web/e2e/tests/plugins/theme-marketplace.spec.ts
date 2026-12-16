import { test } from "../../fixtures/test-base";
import { themeJourney } from "./theme-marketplace-flow";
import { updateThemeFromMarketplace } from "./theme-marketplace-update-flow";

test("installs and removes a verified theme from a registry source", async ({
  testPage,
  apiClient,
  prCapture,
}) => {
  await themeJourney(testPage, apiClient, prCapture);
});

test("updates a theme from Installed with verified release identity", async ({
  testPage,
  apiClient,
}) => {
  await updateThemeFromMarketplace(testPage, apiClient);
});
