import fs from "node:fs/promises";
import type { Page, TestInfo } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import { test } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { runDynamicFallbackDeliveryScenario } from "../../helpers/dynamic-fallback-delivery-scenario";

test.use({ trace: "retain-on-failure" });

async function runScenario(options: {
  outcome: "accepted" | "held" | "rejected";
  testPage: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  testInfo: TestInfo;
}) {
  const { outcome, testPage, apiClient, backend, seedData, testInfo } = options;
  test.setTimeout(300_000);
  try {
    await runDynamicFallbackDeliveryScenario({
      page: testPage,
      apiClient,
      backend,
      seedData,
      testInfo,
      outcome,
    });
  } catch (error) {
    await testInfo.attach("backend-log", {
      path: backend.logPath,
      contentType: "text/plain",
    });
    throw error;
  }
}

test("phone delivers the original instruction after fallback acceptance", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}, testInfo) => {
  await runScenario({ outcome: "accepted", testPage, apiClient, backend, seedData, testInfo });
});

test("phone keeps the original instruction blocked when fallback is rejected", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}, testInfo) => {
  await runScenario({ outcome: "rejected", testPage, apiClient, backend, seedData, testInfo });
});

test("phone clears the original warning while the fallback is working", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}, testInfo) => {
  await runScenario({ outcome: "held", testPage, apiClient, backend, seedData, testInfo });
});

test.afterEach(async ({ backend }, testInfo) => {
  if (testInfo.status === testInfo.expectedStatus) return;
  const log = await fs.readFile(backend.logPath, "utf8").catch(() => "");
  await testInfo.attach("backend-log-tail", {
    body: log.slice(-100_000),
    contentType: "text/plain",
  });
});
