import { expect, test } from "../../fixtures/test-base";
import {
  expectNoJobControls,
  expectOMPBashJobLifecycle,
  jobRow,
  OMP_MOCK_ENV,
  startOMPJobs,
} from "./omp-background-work.helpers";

test.describe("OMP background jobs", () => {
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
      false,
    );
  });

  test("eval, failed and task jobs keep their own title and outcome", async ({
    testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const fixture = await startOMPJobs(
      { page: testPage, apiClient, backend, seedData },
      "Prepare the release",
      "/omp-background-fixture kinds",
    );
    try {
      const chip = testPage.getByTestId("background-work-chip");
      await expect(chip).toHaveAccessibleName("3 Background Jobs", { timeout: 30_000 });
      await chip.click();
      await testPage.getByTestId("background-work-view-all-button").click();
      await expect(testPage.getByTestId("background-work-tab-active")).toHaveText("Active (3)");
      const evalJob = jobRow(testPage, "Summarize bundle sizes");
      const failedJob = jobRow(testPage, "make release-notes");
      const taskJob = jobRow(testPage, "Subagent");
      for (const job of [evalJob, failedJob, taskJob]) {
        await expect(job).toHaveCount(1);
        await expect(job.getByTestId(/^background-work-state-/)).toHaveText("Running");
      }

      fixture.finishJobs();
      const history = testPage.getByTestId("background-work-tab-history");
      await expect(history).toHaveText("History (3)", { timeout: 30_000 });
      await history.click();
      const expectOutcomes = async () => {
        for (const [job, outcome] of [
          [evalJob, "Completed"],
          [failedJob, "Failed"],
          [taskJob, "Completed"],
        ] as const) {
          await expect(job).toHaveCount(1);
          await expect(job.getByTestId(/^background-work-state-/)).toHaveText(outcome);
        }
      };
      await expectOutcomes();

      // The rows, outcomes and output below come from the reloaded page, which
      // keeps Background Work in front of the chat. The first check includes the
      // page load.
      await testPage.reload();
      await expect(history).toHaveText("History (3)", { timeout: 15_000 });
      await expect(history).toHaveAttribute("data-state", "active");
      await expectOutcomes();
      await prCapture.screenshot("omp-job-kinds", {
        caption: "Desktop: finished eval, failed bash and task jobs in History",
        locator: testPage.getByTestId("background-work-overview-panel"),
      });

      const detail = testPage
        .getByTestId(/^background-work-detail-[0-9a-f]{8}-/)
        .filter({ visible: true });
      const overviewTab = testPage.locator(".dv-tab").filter({ hasText: "Background Work" });
      for (const [job, text] of [
        [failedJob, "Missing changelog entry for 2.4.0"],
        [evalJob, "Total: 1.8 MB"],
        [taskJob, "scout"],
      ] as const) {
        await job.getByRole("button").click();
        await expect(detail).toContainText(text);
        await expectNoJobControls(testPage, detail);
        if (job === failedJob) await expect(detail).toContainText("Exit 2");
        await overviewTab.click();
      }
    } finally {
      await fixture.dispose();
    }
  });
});
