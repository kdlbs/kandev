import { test } from "../../fixtures/test-base";
import {
  exerciseNativeRestartScenario,
  exercisePluginRestartScenario,
  sessionCostPackagePath,
} from "../../helpers/usage-history-startup";

test.describe("Usage history across desktop restart", () => {
  test("native accounting survives an explicit Settings off/on restart", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(180_000);
    await exerciseNativeRestartScenario({
      page: testPage,
      api: apiClient,
      seed: seedData,
      backend,
      touch: false,
      testInfo,
    });
  });

  test("prepared Session Cost separates estimates from saved usage across restart", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(180_000);
    const packagePath = sessionCostPackagePath();
    test.skip(!packagePath, "requires SESSION_COST_PACKAGE or KANDEV_E2E_SESSION_COST_PACKAGE");
    if (!packagePath) return;
    await exercisePluginRestartScenario({
      page: testPage,
      api: apiClient,
      seed: seedData,
      backend,
      touch: false,
      testInfo,
      packagePath,
    });
  });
});
