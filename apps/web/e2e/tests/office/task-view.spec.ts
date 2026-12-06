import { expect, test } from "../../fixtures/office-fixture";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";

// @covers AC-OFFICE-TASK-VIEW-001.1 AC-OFFICE-TASK-VIEW-001.2 AC-OFFICE-TASK-VIEW-001.3
test("groups studio projects and restores the filtered, sorted task list after refresh", async ({
  apiClient,
  officeSeed,
  testPage: page,
}, testInfo) => {
  const names = ["Atlas", "Beacon", "Cinder"];
  const projectIds = new Map<string, string>();
  for (const name of names) {
    const res = await apiClient.rawRequest(
      "POST",
      `/api/v1/office/workspaces/${officeSeed.workspaceId}/projects`,
      { name },
    );
    expect(res.ok).toBeTruthy();
    const body = await res.json();
    const projectId = body.project?.id ?? body.id;
    projectIds.set(name, projectId);
    for (const title of ["Arrival", "Departure"]) {
      const task = await apiClient.rawRequest("POST", "/api/v1/tasks", {
        title: name + " " + title,
        description: "",
        workspace_id: officeSeed.workspaceId,
        workflow_id: officeSeed.workflowId,
        project_id: projectId,
      });
      expect(task.ok).toBeTruthy();
    }
  }
  watchWs(page);
  const taskListPath = /\/api\/v1\/office\/workspaces\/[^/]+\/tasks$/;
  const waitForPage = (project: string | null, more = false) =>
    waitForHttp(page, "GET", taskListPath, {
      predicate: (response) => {
        const query = new URL(response.url()).searchParams;
        return query.get("project") === project && query.has("cursor") === more;
      },
    });
  const waitForFilterSave = () =>
    waitForHttp(page, "PATCH", /\/api\/v1\/user\/settings$/, {
      predicate: (response) => Boolean(response.request().postDataJSON().office_task_filters),
    });
  const initial = waitForPage(null);
  await page.goto("/office/tasks");
  await initial;
  const button = (name: string) => page.getByRole("button", { name, exact: true });
  await button("Group by").click();
  await button("Project").click();
  await page.keyboard.press("Escape");
  for (const name of names)
    await expect(page.getByRole("heading", { name, exact: true })).toBeVisible();
  await expect(button("Project")).toBeHidden();
  await page.screenshot({ path: testInfo.outputPath("grouped.png") });
  await testInfo.attach("Grouped studio projects", {
    path: testInfo.outputPath("grouped.png"),
    contentType: "image/png",
  });
  await button("Sort").click();
  await button("Title").click();
  await button("Asc").click();
  await page.keyboard.press("Escape");
  await button("Filter").click();
  const select = page.getByRole("combobox", { name: "Project" });
  const cinderId = projectIds.get("Cinder")!;
  const cinderPage = waitForPage(cinderId);
  const saved = waitForFilterSave();
  await select.selectOption({ label: "Cinder" });
  await Promise.all([cinderPage, saved]);
  await page.keyboard.press("Escape");
  const restored = waitForPage(cinderId);
  await page.reload();
  await restored;
  await expect(page.getByRole("heading", { name: "Cinder", exact: true })).toBeVisible();
  await expect(page.getByText(/^Cinder (Arrival|Departure)$/)).toHaveText([
    "Cinder Arrival",
    "Cinder Departure",
  ]);
  await expect(page.getByRole("heading", { name: "Atlas", exact: true })).toHaveCount(0);
  await button("Filter").click();
  await expect(select.locator("option:checked")).toHaveText("Cinder");
  const allProjects = waitForPage(null);
  const cleared = waitForFilterSave();
  await select.selectOption("");
  await Promise.all([allProjects, cleared]);
  await page.keyboard.press("Escape");
  await expect(page.getByRole("heading", { name: "Atlas", exact: true })).toBeVisible();
  // Reduce the server page size so the desired project has no cards on the first page.
  await page.route(`**/workspaces/${officeSeed.workspaceId}/tasks?**`, async (route) => {
    const url = new URL(route.request().url());
    url.searchParams.set("limit", "1");
    await route.continue({ url: url.href });
  });
  const unfiltered = waitForPage(null);
  await page.reload();
  const { tasks } = await (await unfiltered).json();
  expect(tasks).toHaveLength(1);
  const otherName = names.find((name) => !tasks[0].title.startsWith(name + " "))!;
  const otherId = projectIds.get(otherName)!;
  await page.getByTestId("task-view-board").click();
  await button("Filter").click();
  const filtered = waitForPage(otherId);
  const boardSaved = waitForFilterSave();
  await select.selectOption({ label: otherName });
  await Promise.all([filtered, boardSaved]);
  await page.keyboard.press("Escape");
  const projectCards = page.getByText(new RegExp(`^${otherName} (Arrival|Departure)$`));
  await expect(projectCards).toHaveCount(1);
  const next = waitForPage(otherId, true);
  await button("Load more").click();
  await next;
  await expect(projectCards).toHaveCount(2);
  await apiClient.saveUserSettings({
    office_task_filters: { workspace_id: officeSeed.workspaceId, project_ids: [] },
  });
});
