import { test } from "../../fixtures/test-base";
import { exerciseStylesheetUpgrade } from "./plugin-stylesheet-flow";

// @covers AC-PLUGINS-STYLES-001.1, AC-PLUGINS-STYLES-001.2
test("loads the current plugin stylesheet after upgrade and reload", async ({
  testPage,
  apiClient,
}) => {
  await exerciseStylesheetUpgrade(testPage, apiClient);
});
