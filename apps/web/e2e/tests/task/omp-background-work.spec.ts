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
      await expect(chip).toHaveAccessibleName("1 agent · 2 background", { timeout: 30_000 });
      await chip.click();
      // The task job is an agent, so it is listed with the agents and not as a job.
      const agents = testPage.getByTestId("background-work-agents-section");
      await expect(agents.getByTestId(/^agent-list-row-/)).toHaveCount(1);
      await testPage.getByTestId("background-work-view-all-button").click();
      await expect(testPage.getByTestId("background-work-tab-active")).toHaveText("Active (2)");
      const evalJob = jobRow(testPage, "Summarize bundle sizes");
      const failedJob = jobRow(testPage, "make release-notes");
      const taskJob = jobRow(testPage, "Subagent");
      await expect(taskJob).toHaveCount(0);
      for (const job of [evalJob, failedJob]) {
        await expect(job).toHaveCount(1);
        await expect(job.getByTestId(/^background-work-state-/)).toHaveText("Running");
      }

      fixture.finishJobs();
      const history = testPage.getByTestId("background-work-tab-history");
      await expect(history).toHaveText("History (2)", { timeout: 30_000 });
      await history.click();
      const expectOutcomes = async () => {
        for (const [job, outcome] of [
          [evalJob, "Completed"],
          [failedJob, "Exit 2"],
        ] as const) {
          await expect(job).toHaveCount(1);
          await expect(job.getByTestId(/^background-work-state-/)).toHaveText(outcome);
        }
        await expect(failedJob.getByRole("button")).toHaveAccessibleName(/Failed/);
      };
      await expectOutcomes();
      await prCapture.screenshot("omp-failed-job-history", {
        caption: "Desktop: the failed job keeps its neutral Exit 2 history label",
        locator: testPage.getByTestId("background-work-overview-panel"),
      });

      // The rows, outcomes and output below come from the reloaded page, which
      // keeps Background Work in front of the chat. The first check includes the
      // page load.
      await testPage.reload();
      await expect(history).toHaveText("History (2)", { timeout: 15_000 });
      await expect(history).toHaveAttribute("data-state", "active");
      await expectOutcomes();
      await prCapture.screenshot("omp-job-kinds", {
        caption: "Desktop: finished eval and failed bash jobs in History",
        locator: testPage.getByTestId("background-work-overview-panel"),
      });

      const detail = testPage
        .getByTestId(/^background-work-detail-[0-9a-f]{8}-/)
        .filter({ visible: true });
      const overviewTab = testPage.locator(".dv-tab").filter({ hasText: "Background Work" });
      for (const [job, text] of [
        [failedJob, "Missing changelog entry for 2.4.0"],
        [evalJob, "Total: 1.8 MB"],
      ] as const) {
        await job.getByRole("button").click();
        await expect(detail).toContainText(text);
        await expectNoJobControls(testPage, detail);
        if (job === failedJob) {
          await expect(detail).toContainText("Failed");
          await expect(detail).toContainText("Exit 2");
          await prCapture.screenshot("omp-failed-job-detail", {
            caption: "Desktop: failed job details retain Failed and Exit 2",
            locator: detail,
          });
        }
        await overviewTab.click();
      }
    } finally {
      await fixture.dispose();
    }
  });
});
