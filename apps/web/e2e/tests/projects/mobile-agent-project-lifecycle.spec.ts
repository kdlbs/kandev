import { test, expect } from "../../fixtures/test-base";
import { waitForLatestSessionDone } from "../../helpers/session";
import {
  assertFullHeightProjectSurface,
  assertProjectTouchTarget,
} from "./agent-projects-geometry";
import { setupAgentProjectFixture } from "./agent-projects-fixture";
import {
  createLifecycleProject,
  openLifecycleManager,
  readLifecycleProject,
} from "./agent-project-lifecycle-helpers";

test("phone project manager supports worker review and explains blocked enforcement", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}) => {
  test.setTimeout(240_000);
  const normalViewport = testPage.viewportSize();
  if (!normalViewport) throw new Error("The mobile project must use a fixed viewport");
  const fixtureName = `project-lifecycle-phone-${Date.now()}`;
  const fixture = await setupAgentProjectFixture(apiClient, backend, seedData, fixtureName);
  let projectId = "";
  try {
    const project = await createLifecycleProject(
      apiClient,
      seedData,
      fixture,
      `Lifecycle phone ${Date.now()}`,
    );
    projectId = project.id;
    await testPage.goto("/stats");
    const lifecycle = await openLifecycleManager(testPage, project.id, project.name, true);
    await assertFullHeightProjectSurface(lifecycle);
    const width = await testPage.evaluate(() => ({
      document: document.documentElement.scrollWidth,
      viewport: window.innerWidth,
    }));
    expect(width.document).toBeLessThanOrEqual(width.viewport + 1);

    const settingsTab = lifecycle.getByRole("tab", { name: "Settings", exact: true });
    await assertProjectTouchTarget(settingsTab);
    await lifecycle.getByRole("tab", { name: "Workers", exact: true }).tap();
    const newWorker = lifecycle.getByRole("button", { name: "New worker", exact: true });
    await assertProjectTouchTarget(newWorker);
    await newWorker.tap();
    const form = lifecycle.locator("form");
    await expect(form).toBeVisible();
    const titleInput = form.getByRole("textbox", { name: "Worker title" });
    const promptInput = form.getByRole("textbox", { name: "Task prompt" });
    const workerTitle = `Phone review ${Date.now()}`;
    await titleInput.fill(workerTitle);
    await promptInput.fill("/e2e:agent-project-worker-report");
    await assertProjectTouchTarget(titleInput);
    await assertProjectTouchTarget(promptInput);

    await settingsTab.tap();
    await lifecycle.getByRole("tab", { name: "Workers", exact: true }).tap();
    await expect(titleInput).toHaveValue(workerTitle);
    await expect(promptInput).toHaveValue("/e2e:agent-project-worker-report");

    await testPage.setViewportSize({ width: 360, height: 465 });
    const scrollRegion = lifecycle.getByTestId("agent-project-lifecycle-scroll");
    const dismiss = lifecycle.getByTestId("agent-project-lifecycle-back");
    const createWorker = lifecycle.getByRole("button", { name: "Create worker", exact: true });
    await expect(scrollRegion).toBeVisible();
    await expect(dismiss).toBeVisible();
    await expect(dismiss).toBeInViewport({ ratio: 1 });
    await assertProjectTouchTarget(dismiss);

    await scrollRegion.evaluate((element) => {
      element.scrollTop = 0;
    });
    await expect.poll(() => scrollRegion.evaluate((element) => element.scrollTop)).toBe(0);
    await expect(createWorker).toBeInViewport({ ratio: 1 });
    await assertProjectTouchTarget(createWorker);

    await scrollRegion.evaluate((element) => {
      element.scrollTop = element.scrollHeight;
    });
    await expect
      .poll(() => scrollRegion.evaluate((element) => element.scrollTop))
      .toBeGreaterThan(0);
    await expect(createWorker).toBeInViewport({ ratio: 1 });
    await expect(dismiss).toBeInViewport({ ratio: 1 });

    await expect(createWorker).toBeEnabled();
    await createWorker.tap();
    await testPage.setViewportSize(normalViewport);

    let workerTaskId = "";
    await expect
      .poll(async () => {
        const view = await readLifecycleProject(apiClient, seedData.workspaceId, project.id);
        workerTaskId =
          view.workers.find((worker) => worker.title === workerTitle)?.worker_task_id ?? "";
        return workerTaskId;
      })
      .not.toBe("");
    await waitForLatestSessionDone(
      apiClient,
      workerTaskId,
      1,
      "Waiting for the phone worker report",
      120_000,
    );
    await expect
      .poll(async () => {
        const view = await readLifecycleProject(apiClient, seedData.workspaceId, project.id);
        return view.workers.find((worker) => worker.worker_task_id === workerTaskId)?.review_state;
      })
      .toBe("reviewable");

    await lifecycle.getByRole("tab", { name: "Reports", exact: true }).tap();
    const report = lifecycle.getByTestId(`agent-project-worker-${workerTaskId}`);
    await expect(report).toContainText("The project worker report is ready for review.");
    const requestChanges = report.getByRole("button", { name: "Request changes", exact: true });
    await assertProjectTouchTarget(requestChanges);
    await requestChanges.tap();
    const requestForm = report.locator("form").filter({
      has: testPage.getByRole("textbox", { name: "What should the worker change?" }),
    });
    const message = requestForm.getByRole("textbox", { name: "What should the worker change?" });
    const submitChanges = requestForm.getByRole("button", {
      name: "Request changes",
      exact: true,
    });
    await expect(submitChanges).toBeDisabled();
    await message.fill("/e2e:agent-project-worker-report");
    await assertProjectTouchTarget(submitChanges);
    await submitChanges.tap();
    await expect
      .poll(async () => {
        const view = await readLifecycleProject(apiClient, seedData.workspaceId, project.id);
        const worker = view.workers.find((candidate) => candidate.worker_task_id === workerTaskId);
        return { generation: worker?.generation, review_state: worker?.review_state };
      })
      .toEqual({ generation: 2, review_state: "reviewable" });
    const revisedReport = lifecycle.getByTestId(`agent-project-worker-${workerTaskId}`);
    await revisedReport.getByRole("button", { name: "Accept report", exact: true }).tap();
    await expect
      .poll(async () => {
        const view = await readLifecycleProject(apiClient, seedData.workspaceId, project.id);
        return view.workers.find((worker) => worker.worker_task_id === workerTaskId)?.review_state;
      })
      .toBe("accepted");

    await lifecycle.getByRole("tab", { name: "Project history", exact: true }).tap();
    const historyEntry = lifecycle.getByRole("heading", { name: workerTitle, exact: true });
    await expect(historyEntry).toBeVisible();
    await expect(
      lifecycle.getByText("The project worker report is ready for review.", { exact: true }),
    ).toBeVisible();
    const reportLink = lifecycle.getByRole("link", { name: "Open report", exact: true });
    await expect(reportLink).toHaveAttribute("href", new RegExp(`/t/${workerTaskId}\\?report=`));
    await assertProjectTouchTarget(reportLink);
    await prCapture.screenshot("agent-project-lifecycle-phone-history", {
      caption: "Phone project history after requesting changes and accepting the revised report",
    });

    await lifecycle.getByRole("tab", { name: "Settings", exact: true }).tap();
    const delegation = lifecycle.getByRole("combobox", { name: "Coordinator delegation" });
    await expect(delegation.locator('option[value="enforced"]')).toHaveJSProperty("disabled", true);
    await expect(lifecycle).toContainText("Enforced delegation is unavailable:");
    await expect(lifecycle.getByRole("button", { name: "Save delegation" })).toBeDisabled();
    await prCapture.screenshot("agent-project-lifecycle-phone-enforcement", {
      caption: "Phone project settings with enforced delegation unavailable for this profile",
    });
    await dismiss.tap();
    await expect(lifecycle).toBeHidden();
    await expect(
      testPage.getByRole("button", { name: `Actions for ${project.name}`, exact: true }),
    ).toBeFocused();
  } finally {
    await testPage.setViewportSize(normalViewport);
    await fixture.cleanup(projectId || undefined);
  }
});
