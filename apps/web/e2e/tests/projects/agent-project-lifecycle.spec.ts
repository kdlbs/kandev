import { test, expect } from "../../fixtures/test-base";
import { waitForLatestSessionDone } from "../../helpers/session";
import { setupAgentProjectFixture } from "./agent-projects-fixture";
import {
  createLifecycleProject,
  createLifecycleWorker,
  openLifecycleManager,
  readLifecycleProject,
} from "./agent-project-lifecycle-helpers";

test("desktop project manager reviews a worker report and preserves its history", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}) => {
  test.setTimeout(240_000);
  const fixtureName = `project-lifecycle-desktop-${Date.now()}`;
  const fixture = await setupAgentProjectFixture(apiClient, backend, seedData, fixtureName);
  let projectId = "";
  try {
    const project = await createLifecycleProject(
      apiClient,
      seedData,
      fixture,
      `Lifecycle desktop ${Date.now()}`,
    );
    projectId = project.id;
    await testPage.setViewportSize({ width: 1280, height: 900 });
    await testPage.goto("/");
    const lifecycle = await openLifecycleManager(testPage, project.id, project.name, false);

    const settingsTab = lifecycle.getByRole("tab", { name: "Settings", exact: true });
    await settingsTab.click();
    const delegation = lifecycle.getByRole("combobox", { name: "Coordinator delegation" });
    await expect(delegation.locator('option[value="enforced"]')).toHaveJSProperty("disabled", true);
    await expect(lifecycle).toContainText("Enforced delegation is unavailable:");
    await expect(lifecycle.getByRole("button", { name: "Save delegation" })).toBeDisabled();

    await lifecycle.getByRole("tab", { name: "Workers", exact: true }).click();
    const workerTitle = `Desktop review ${Date.now()}`;
    const workerCreatePath = `/api/v1/workspaces/${seedData.workspaceId}/agent-projects/${project.id}/workers`;
    await testPage.route(
      `**${workerCreatePath}`,
      (route) => route.fulfill({ status: 409, json: { error: "Simulated worker conflict" } }),
      { times: 1 },
    );
    await createLifecycleWorker(
      lifecycle,
      workerTitle,
      false,
      async ({ form, titleInput, promptInput, createButton }) => {
        const conflictResponsePromise = testPage.waitForResponse(
          (response) =>
            response.request().method() === "POST" && response.url().endsWith(workerCreatePath),
        );
        await createButton.click();
        expect((await conflictResponsePromise).status()).toBe(409);
        await expect(lifecycle.getByRole("alert")).toHaveText("Simulated worker conflict");
        await expect(form).toBeVisible();
        await expect(titleInput).toHaveValue(workerTitle);
        await expect(promptInput).toHaveValue("/e2e:agent-project-worker-report");
      },
    );
    let workerTaskId = "";
    await expect
      .poll(async () => {
        const view = await readLifecycleProject(apiClient, seedData.workspaceId, project.id);
        const workers = view.workers.filter((worker) => worker.title === workerTitle);
        workerTaskId = workers[0]?.worker_task_id ?? "";
        return workers.length;
      })
      .toBe(1);
    await waitForLatestSessionDone(
      apiClient,
      workerTaskId,
      1,
      "Waiting for the desktop worker report",
      120_000,
    );
    await expect
      .poll(async () => {
        const view = await readLifecycleProject(apiClient, seedData.workspaceId, project.id);
        return view.workers.find((worker) => worker.worker_task_id === workerTaskId)?.review_state;
      })
      .toBe("reviewable");

    await lifecycle.getByRole("tab", { name: "Reports", exact: true }).click();
    const report = lifecycle.getByTestId(`agent-project-worker-${workerTaskId}`);
    await expect(report).toContainText("The project worker report is ready for review.");
    await expect(report).toContainText("src/worker-result.ts");
    await report.getByRole("button", { name: "Accept report", exact: true }).click();
    await expect
      .poll(async () => {
        const view = await readLifecycleProject(apiClient, seedData.workspaceId, project.id);
        return view.workers.find((worker) => worker.worker_task_id === workerTaskId)?.review_state;
      })
      .toBe("accepted");

    await lifecycle.getByRole("tab", { name: "Project history", exact: true }).click();
    const historyEntry = lifecycle.getByRole("heading", { name: workerTitle, exact: true });
    await expect(historyEntry).toBeVisible();
    const acceptedSummary = lifecycle.getByText("The project worker report is ready for review.", {
      exact: true,
    });
    await expect(acceptedSummary).toBeVisible();
    const openReport = lifecycle.getByRole("link", { name: "Open report", exact: true });
    await expect(openReport).toHaveAttribute("href", new RegExp(`/t/${workerTaskId}\\?report=`));
    const historyResponse = await apiClient.rawRequest(
      "GET",
      `/api/v1/workspaces/${seedData.workspaceId}/agent-projects/${project.id}/history`,
    );
    expect(historyResponse.ok).toBeTruthy();
    const history = (await historyResponse.json()) as {
      items: Array<{ worker_task_id: string; summary: string; archive_state: string }>;
    };
    expect(history.items).toHaveLength(1);
    expect(history.items[0]).toMatchObject({
      worker_task_id: workerTaskId,
      summary: "The project worker report is ready for review.",
      archive_state: "retained",
    });
    await prCapture.screenshot("agent-project-lifecycle-history-desktop", {
      caption: "Desktop project history after accepting a worker report",
    });
    await openReport.click();
    const detail = testPage.getByRole("dialog", { name: workerTitle });
    await expect(detail).toContainText("The project worker report is ready for review.");
    await expect(detail).toContainText("src/worker-result.ts");
    await testPage.keyboard.press("Escape");
    await expect(detail).toBeHidden();
  } finally {
    await fixture.cleanup(projectId || undefined);
  }
});
