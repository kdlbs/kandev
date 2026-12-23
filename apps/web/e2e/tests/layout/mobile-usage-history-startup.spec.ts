import { test } from "../../fixtures/test-base";
import {
  exerciseNativeRestartScenario,
  exercisePluginRestartScenario,
  sessionCostPackagePath,
} from "../../helpers/usage-history-startup";

test.describe("Usage history across phone restart", () => {
  test("phone native accounting survives an explicit Settings off/on restart", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(180_000);
    await testPage.setViewportSize({ width: 393, height: 844 });
    await exerciseNativeRestartScenario({
      page: testPage,
      api: apiClient,
      seed: seedData,
      backend,
      touch: true,
      testInfo,
    });
  });

  test("phone Session Cost keeps estimates, retry and saved usage distinct", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(180_000);
    const packagePath = sessionCostPackagePath();
    test.skip(!packagePath, "requires SESSION_COST_PACKAGE or KANDEV_E2E_SESSION_COST_PACKAGE");
    if (!packagePath) return;
    await testPage.setViewportSize({ width: 393, height: 844 });
    await exercisePluginRestartScenario({
      page: testPage,
      api: apiClient,
      seed: seedData,
      backend,
      touch: true,
      testInfo,
      packagePath,
    });
  });
});
