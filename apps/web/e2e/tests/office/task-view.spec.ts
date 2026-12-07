import { expect, test } from "../../fixtures/office-fixture";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import { closeTaskListingPanel, openTaskListingPanel } from "../../helpers/task-listing-toolbar";
import type { ApiClient } from "../../helpers/api-client";

type SavedOfficeTaskFilters = {
  statuses?: string[];
  priorities?: string[];
  assignee_ids?: string[];
  project_ids?: string[];
};

async function updateOfficeTaskFilters(
  apiClient: ApiClient,
  workspaceId: string,
  filters: SavedOfficeTaskFilters,
) {
  const response = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
    office_task_filters: { workspace_id: workspaceId, ...filters },
  });
  expect(response.ok).toBeTruthy();
}

const studioProjects = [
  ["Atlas", "low"],
  ["Beacon", "medium"],
  ["Cinder", "high"],
] as const;

async function seedStudioProjects(apiClient: ApiClient, workspaceId: string, workflowId: string) {
  const projectIds = new Map<string, string>();
  let beaconArrivalId = "";
  let beaconDepartureId = "";
  for (const [name, priority] of studioProjects) {
    const res = await apiClient.rawRequest(
      "POST",
      `/api/v1/office/workspaces/${workspaceId}/projects`,
      { name },
    );
    expect(res.ok).toBeTruthy();
    const body = await res.json();
    const projectId = body.project?.id ?? body.id;
    projectIds.set(name, projectId);
    let parentId: string | undefined;
    for (const title of ["Arrival", "Departure"]) {
      const task = await apiClient.rawRequest("POST", "/api/v1/tasks", {
        title: name + " " + title,
        description: "",
        workspace_id: workspaceId,
        workflow_id: workflowId,
        project_id: projectId,
        priority,
        parent_id: parentId,
      });
      expect(task.ok).toBeTruthy();
      if (name === "Beacon") {
        const created = await task.json();
        const createdId = created.task?.id ?? created.id;
        expect(createdId).toBeTruthy();
        if (title === "Arrival") {
          parentId = createdId;
          beaconArrivalId = createdId;
        } else {
          beaconDepartureId = createdId;
        }
      }
    }
  }
  return { projectIds, beaconArrivalId, beaconDepartureId };
}

// @covers AC-OFFICE-TASK-VIEW-001.1 AC-OFFICE-TASK-VIEW-001.2 AC-OFFICE-TASK-VIEW-001.3
test("groups studio projects and restores the filtered, sorted task list after refresh", async ({
  apiClient,
  officeSeed,
  testPage: page,
}, testInfo) => {
  const { projectIds, beaconArrivalId, beaconDepartureId } = await seedStudioProjects(
    apiClient,
    officeSeed.workspaceId,
    officeSeed.workflowId,
  );
  const { settings } = await apiClient.getUserSettings();
  const savedFilters = (
    settings.office_task_filters_by_workspace as Record<string, SavedOfficeTaskFilters> | undefined
  )?.[officeSeed.workspaceId];
  await updateOfficeTaskFilters(apiClient, officeSeed.workspaceId, {
    statuses: [],
    priorities: [],
    assignee_ids: [],
    project_ids: [],
  });

  try {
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
    const groupBy = async (value: "priority" | "parent" | "project") => {
      const display = await openTaskListingPanel(page, "display");
      await display.getByTestId("office-task-group-select").click();
      await page.getByTestId(`office-task-group-option-${value}`).click();
      await closeTaskListingPanel(page, "display");
    };
    await groupBy("priority");
    const priorityLabels = page
      .getByTestId("office-task-grouped-list-priority")
      .locator("[data-testid^='office-task-group-name-priority-']");
    await expect(priorityLabels).toHaveText(["High", "Medium", "Low"]);
    await page.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("priority-groups-desktop.png"),
    });

    await groupBy("parent");
    const search = page.getByTestId("office-task-search");
    const childOnly = waitForHttp(page, "GET", /\/office\/workspaces\/[^/]+\/tasks\/search$/, {
      predicate: (response) => new URL(response.url()).searchParams.get("q") === "Beacon Departure",
    });
    await search.fill("Beacon Departure");
    await childOnly;
    const parentGroup = page.getByTestId(`office-task-group-parent-${beaconArrivalId}`);
    await expect(parentGroup).toBeVisible();
    await expect(parentGroup.getByTestId(`office-task-row-${beaconDepartureId}`)).toBeVisible();
    await expect(
      parentGroup.getByTestId(`office-task-group-toggle-parent-${beaconArrivalId}`),
    ).toContainText("Beacon Arrival");
    await search.clear();
    await expect(
      page
        .getByTestId("office-task-group-parent-no-parent")
        .getByTestId(`office-task-row-${beaconArrivalId}`),
    ).toBeVisible();

    await groupBy("project");
    for (const projectId of projectIds.values()) {
      await expect(page.getByTestId(`office-task-group-project-${projectId}`)).toBeVisible();
    }
    const beaconGroup = page.getByTestId(`office-task-group-project-${projectIds.get("Beacon")}`);
    const beaconArrival = beaconGroup.getByTestId(`office-task-row-${beaconArrivalId}`);
    const beaconDeparture = beaconGroup.getByTestId(`office-task-row-${beaconDepartureId}`);
    await expect(beaconDeparture).toBeVisible();
    const [arrivalBox, departureBox] = await Promise.all([
      beaconArrival.locator("[data-office-task-open]").boundingBox(),
      beaconDeparture.locator("[data-office-task-open]").boundingBox(),
    ]);
    expect(arrivalBox).not.toBeNull();
    expect(departureBox).not.toBeNull();
    expect(departureBox!.x).toBeGreaterThan(arrivalBox!.x);
    await page.screenshot({ path: testInfo.outputPath("grouped.png") });
    await testInfo.attach("Grouped studio projects", {
      path: testInfo.outputPath("grouped.png"),
      contentType: "image/png",
    });
    const display = await openTaskListingPanel(page, "display");
    await display.getByTestId("office-task-sort-select").click();
    await page.getByRole("option", { name: "Title", exact: true }).click();
    await page.getByTestId("office-task-sort-asc").click();
    await closeTaskListingPanel(page, "display");

    const filter = await openTaskListingPanel(page, "filter");
    const select = filter.getByTestId("office-task-project-select");
    const cinderId = projectIds.get("Cinder")!;
    const cinderPage = waitForPage(cinderId);
    const saved = waitForFilterSave();
    await select.selectOption({ label: "Cinder" });
    await Promise.all([cinderPage, saved]);
    await closeTaskListingPanel(page, "filter");
    const restored = waitForPage(cinderId);
    await page.reload();
    await restored;
    await expect(page.getByTestId(`office-task-group-project-${cinderId}`)).toBeVisible();
    await expect(page.getByText(/^Cinder (Arrival|Departure)$/)).toHaveText([
      "Cinder Arrival",
      "Cinder Departure",
    ]);
    await expect(
      page.getByTestId(`office-task-group-project-${projectIds.get("Atlas")}`),
    ).toHaveCount(0);
    const reopenedFilter = await openTaskListingPanel(page, "filter");
    const reopenedSelect = reopenedFilter.getByTestId("office-task-project-select");
    await expect(reopenedSelect.locator("option:checked")).toHaveText("Cinder");
    const allProjects = waitForPage(null);
    const cleared = waitForFilterSave();
    await reopenedSelect.selectOption("");
    await Promise.all([allProjects, cleared]);
    await closeTaskListingPanel(page, "filter");
    await expect(
      page.getByTestId(`office-task-group-project-${projectIds.get("Atlas")}`),
    ).toBeVisible();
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
    const [otherName] = studioProjects.find(([name]) => !tasks[0].title.startsWith(name + " "))!;
    const otherId = projectIds.get(otherName)!;
    await page.getByTestId("task-listing-view-board").click();
    const boardFilter = await openTaskListingPanel(page, "filter");
    const boardProjectSelect = boardFilter.getByTestId("office-task-project-select");
    const filtered = waitForPage(otherId);
    const boardSaved = waitForFilterSave();
    await boardProjectSelect.selectOption({ label: otherName });
    await Promise.all([filtered, boardSaved]);
    await closeTaskListingPanel(page, "filter");
    const projectCards = page.getByText(new RegExp(`^${otherName} (Arrival|Departure)$`));
    await expect(projectCards).toHaveCount(1);
    const next = waitForPage(otherId, true);
    await page.getByRole("button", { name: "Load more", exact: true }).click();
    await next;
    await expect(projectCards).toHaveCount(2);
  } finally {
    await updateOfficeTaskFilters(apiClient, officeSeed.workspaceId, {
      statuses: savedFilters?.statuses ?? [],
      priorities: savedFilters?.priorities ?? [],
      assignee_ids: savedFilters?.assignee_ids ?? [],
      project_ids: savedFilters?.project_ids ?? [],
    });
    for (const projectId of projectIds.values()) {
      const deleted = await apiClient.rawRequest("DELETE", `/api/v1/office/projects/${projectId}`);
      expect(deleted.ok).toBe(true);
    }
  }
});
