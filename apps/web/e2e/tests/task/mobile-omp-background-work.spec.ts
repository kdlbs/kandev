import { test } from "../../fixtures/test-base";
import { expectOMPBashJobLifecycle, OMP_MOCK_ENV } from "./omp-background-work.helpers";

test.describe("OMP background jobs on a phone", () => {
  let releaseEnvironment: (() => Promise<void>) | undefined;

  test.beforeAll(async ({ backend }) => {
    releaseEnvironment = await backend.useEnv(OMP_MOCK_ENV);
  });

  test.afterAll(async () => {
    await releaseEnvironment?.();
  });

  test("a bash job stays visible until OMP reports it, then the queued message runs", async ({
    testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await expectOMPBashJobLifecycle(
      { page: testPage, apiClient, backend, seedData },
      prCapture,
      true,
    );
  });
});
