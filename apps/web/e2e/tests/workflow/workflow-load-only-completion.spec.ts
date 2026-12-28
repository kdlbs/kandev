import { mkdir, rm, writeFile } from "node:fs/promises";
import { dirname } from "node:path";
import { test } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import {
  finishLoadOnlyMoveScenario,
  finishLoadOnlyWorkScenario,
  startLoadOnlyMoveScenario,
  startLoadOnlyWorkScenario,
  type LoadOnlyWorkScenario,
} from "./workflow-load-only-completion.helpers";

test.describe("Load-only workflow completion", () => {
  test("moves Plan, Implement and Review from their owned reused conversations", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(240_000);
    const scenario = await startLoadOnlyMoveScenario(apiClient, seedData, testPage);
    await finishLoadOnlyMoveScenario(apiClient, scenario);
  });

  test("keeps earlier work alive through prompts and replaces the process after it settles", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(180_000);
    const releaseFile = testInfo.outputPath("load-only-provider-workload-release");
    await mkdir(dirname(releaseFile), { recursive: true });
    await rm(releaseFile, { force: true });
    await rm(`${releaseFile}.pid`, { force: true });
    await rm(`${releaseFile}.finished`, { force: true });
    let scenario: LoadOnlyWorkScenario | undefined;

    try {
      scenario = await startLoadOnlyWorkScenario(apiClient, seedData, releaseFile);
      const session = new SessionPage(testPage);
      await testPage.goto(`/t/${scenario.taskId}`);
      await session.waitForLoad();
      await finishLoadOnlyWorkScenario(apiClient, session, scenario);
    } finally {
      await writeFile(releaseFile, "release", "utf8").catch(() => undefined);
      if (scenario) {
        await apiClient
          .stopSession({
            session_id: scenario.sessionId,
            reason: "load-only background-work E2E cleanup",
            force: true,
          })
          .catch(() => undefined);
      }
    }
  });
});
