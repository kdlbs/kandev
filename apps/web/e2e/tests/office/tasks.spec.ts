import type { Locator, Page } from "@playwright/test";
import { test, expect } from "../../fixtures/office-fixture";
import { officeTopbarTitle } from "../../helpers/office-topbar";
import { waitForHttp } from "../../helpers/causal-waits";
import {
  assertVerticalCentersAligned,
  expectElementsNotToIntersect,
  expectLocatorContainedBy,
  requireBox,
} from "../../helpers/layout-assertions";
import { closeTaskListingPanel, openTaskListingPanel } from "../../helpers/task-listing-toolbar";

async function assertGroupedColumnsAligned(page: Page, row: Locator, taskId: string) {
  const pairs = [
    [page.getByTestId("office-task-group-column-title"), row.locator("[data-office-task-open]")],
    [
      page.getByTestId("office-task-group-column-priority"),
      row.getByTestId(`office-task-row-column-priority-${taskId}`),
    ],
    [
      page.getByTestId("office-task-group-column-project"),
      row.getByTestId(`office-task-row-column-project-${taskId}`),
    ],
    [
      page.getByTestId("office-task-group-column-labels"),
      row.getByTestId(`office-task-row-column-labels-${taskId}`),
    ],
  ] as const;
  for (const [heading, field] of pairs) {
    const headingBox = await requireBox(heading, "task column heading");
    const fieldBox = await requireBox(field, "task row field");
    expect(fieldBox.x).toBeCloseTo(headingBox.x, 0);
  }
}

test.describe("Tasks (Issues)", () => {
  test("tasks list renders multiple persisted tasks, identifiers and newly created tasks after reload", async ({
    testPage,
    apiClient,
    officeApi,
    officeSeed,
  }) => {
    expect(officeSeed.workspaceId).toBeTruthy();
    expect(officeSeed.agentId).toBeTruthy();
    const titles = ["Task List Alpha", "Task List Beta"];
    const created = [];
    for (const title of titles)
      created.push(
        await apiClient.createTask(officeSeed.workspaceId, title, {
          workflow_id: officeSeed.workflowId,
        }),
      );
    const { tasks } = (await officeApi.listTasks(officeSeed.workspaceId)) as {
      tasks: Array<Record<string, unknown>>;
    };
    expect(Array.isArray(tasks)).toBe(true);
    for (const task of created)
      expect(tasks.find((entry) => entry.id === task.id)).toMatchObject({ title: task.title });

    await testPage.goto("/office/tasks");
    await expect(officeTopbarTitle(testPage)).toHaveText(/Tasks/i, { timeout: 10_000 });
    const main = testPage.locator("main");
    for (const title of titles) await expect(main.getByText(title, { exact: true })).toBeVisible();
    const row = main.getByTestId(`office-task-row-${created[0].id}`);
    await expect(row.locator(".font-mono")).toBeAttached();
    await officeApi.updateTaskStatus(created[0].id, "in_progress", "Starting work");
    await expect(main.getByText(titles[0], { exact: true })).toBeVisible();
    await apiClient.createTask(officeSeed.workspaceId, "Task Created While List Open", {
      workflow_id: officeSeed.workflowId,
    });
    await testPage.reload();
    for (const title of [...titles, "Task Created While List Open"])
      await expect(main.getByText(title, { exact: true })).toBeVisible({ timeout: 10_000 });
  });

  test("subtasks are expanded and nested by default", async ({
    testPage,
    apiClient,
    officeApi,
    officeSeed,
  }) => {
    const parentTitle = "Default Expanded Parent";
    const childTitle = "Default Expanded Child";
    const parent = await apiClient.createTask(officeSeed.workspaceId, parentTitle, {
      workflow_id: officeSeed.workflowId,
    });
    const child = await apiClient.createTask(officeSeed.workspaceId, childTitle, {
      workflow_id: officeSeed.workflowId,
      parent_id: parent.id,
    });
    const parentResponse = (await officeApi.getTask(parent.id)) as {
      task: Record<string, unknown>;
    };
    expect(parentResponse.task).toMatchObject({ id: parent.id, title: parentTitle });
    const childResponse = (await officeApi.getTask(child.id)) as { task: Record<string, unknown> };
    expect(childResponse.task).toMatchObject({ id: child.id, title: childTitle });
    expect(childResponse.task.parentId).toBe(parent.id);

    await testPage.goto("/office/tasks");

    await expect(testPage.getByText(parentTitle)).toBeVisible({ timeout: 10_000 });
    await expect(testPage.getByText(childTitle)).toBeVisible();

    const parentTitleBox = await testPage.getByText(parentTitle).boundingBox();
    const childTitleBox = await testPage.getByText(childTitle).boundingBox();
    expect(parentTitleBox).not.toBeNull();
    expect(childTitleBox).not.toBeNull();
    expect(childTitleBox!.x).toBeGreaterThan(parentTitleBox!.x + 16);

    const parentRow = testPage.getByTestId(`office-task-row-${parent.id}`);
    await parentRow.getByRole("button", { name: "Collapse" }).click();
    await expect(testPage.getByText(childTitle)).toBeHidden();
  });

  test("priority grouping updates after an inline priority edit", async ({
    testPage,
    apiClient,
    officeApi,
    officeSeed,
  }) => {
    const task = await apiClient.createTask(officeSeed.workspaceId, "Inline Group Priority Task", {
      workflow_id: officeSeed.workflowId,
      priority: "high",
    });

    await testPage.goto("/office/tasks");
    await testPage.getByTestId("task-listing-display-button").click();
    await testPage.getByTestId("office-task-group-select").click();
    await testPage.getByTestId("office-task-group-option-priority").click();
    await testPage.keyboard.press("Escape");
    await expect(testPage.getByTestId("task-listing-display-content")).toBeHidden();

    const row = testPage.getByTestId(`office-task-row-${task.id}`);
    await expect(
      testPage
        .getByTestId("office-task-group-priority-high")
        .getByTestId(`office-task-row-${task.id}`),
    ).toBeVisible();
    await row.getByTestId("priority-picker-trigger").click();
    await row.getByTestId("priority-picker-option-low").click();

    await expect(
      testPage
        .getByTestId("office-task-group-priority-low")
        .getByTestId(`office-task-row-${task.id}`),
    ).toBeVisible({
      timeout: 15_000,
    });
    const saved = (await officeApi.getTask(task.id)) as {
      task: { priority?: string };
    };
    expect(saved.task.priority).toBe("low");
  });

  test("keeps grouped rows flat and their disclosures and properties aligned", async ({
    testPage,
    apiClient,
    officeApi,
    officeSeed,
  }) => {
    const workspaceId = officeSeed.workspaceId;
    const workflowId = officeSeed.workflowId;
    const project = await officeApi.createProject(
      workspaceId,
      "Long project name for the customer incident communication portal",
    );
    const parent = await apiClient.createTask(workspaceId, "Review the incident delivery plan", {
      workflow_id: workflowId,
      priority: "high",
    });
    const labelName = `review-ready-${Date.now()}`;
    const addedLabel = (await officeApi.addLabel(workspaceId, parent.id, labelName)) as {
      label: { color: string };
    };
    const child = await apiClient.createTask(workspaceId, "Check email templates", {
      workflow_id: workflowId,
      parent_id: parent.id,
      priority: "high",
    });
    const lowPriorityTask = await apiClient.createTask(workspaceId, "Publish the incident guide", {
      workflow_id: workflowId,
      priority: "low",
    });
    const updated = await apiClient.rawRequest("PATCH", `/api/v1/office/tasks/${parent.id}`, {
      project_id: project.id,
      status: "in_review",
    });
    expect(updated.status).toBe(200);

    await testPage.setViewportSize({ width: 1600, height: 900 });
    await testPage.goto("/office/tasks");
    const display = await openTaskListingPanel(testPage, "display");
    await display.getByTestId("office-task-group-select").click();
    await testPage.getByTestId("office-task-group-option-priority").click();
    await closeTaskListingPanel(testPage, "display");

    const group = testPage.getByTestId("office-task-group-priority-high");
    const lowGroup = testPage.getByTestId("office-task-group-priority-low");
    const groupHeader = group.getByTestId("office-task-group-header-priority-high");
    const columnHeaders = testPage.getByTestId("office-task-group-column-headers");
    const parentRow = group.getByTestId(`office-task-row-${parent.id}`);
    const childRow = group.getByTestId(`office-task-row-${child.id}`);
    const disclosure = parentRow.getByRole("button", { name: "Collapse", exact: true });
    const title = parentRow.locator("[data-office-task-open]");
    const projectControl = parentRow.getByTestId("project-picker-trigger");
    const projectChevron = projectControl.locator("svg.tabler-icon-chevron-down");
    const labelChip = parentRow.getByTestId(`office-task-label-chip-${parent.id}-0`);

    await expect(columnHeaders).toBeVisible();
    for (const column of ["title", "priority", "project", "labels"])
      await expect(testPage.getByTestId(`office-task-group-column-${column}`)).toBeVisible();
    await expect(group.getByTestId("office-task-group-name-priority-high")).toHaveText("High");
    await expect(childRow).toBeVisible();
    await expect(groupHeader).toHaveClass(/bg-muted\/75/);
    await expect(groupHeader).toHaveCSS("border-bottom-width", "0px");
    await expect(group).toHaveCSS("border-left-width", "0px");
    await expect(parentRow).toHaveCSS("border-radius", "0px");
    await expect(labelChip).toContainText(labelName);
    await expect(labelChip).toHaveClass(/border-border\/80/);
    await expect(labelChip.locator("[data-label-color]")).toHaveAttribute(
      "data-label-color",
      addedLabel.label.color,
    );
    expect((await requireBox(parentRow, "compact parent row")).height).toBeLessThanOrEqual(42);
    await assertVerticalCentersAligned(disclosure, title, "parent disclosure and title");
    await expectLocatorContainedBy(projectChevron, projectControl, "project chevron");
    await expectElementsNotToIntersect(projectControl, parentRow.getByText(/^In review$/i));
    const parentProject = await requireBox(projectControl, "parent project");
    const childProject = await requireBox(
      childRow.getByTestId("project-picker-trigger"),
      "child project",
    );
    expect(parentProject.x).toBeCloseTo(childProject.x, 0);
    const highPriorityLabel = parentRow.getByTestId("priority-picker-trigger").getByText("High", {
      exact: true,
    });
    const lowPriorityLabel = lowGroup
      .getByTestId(`office-task-row-${lowPriorityTask.id}`)
      .getByTestId("priority-picker-trigger")
      .getByText("Low", { exact: true });
    expect((await requireBox(highPriorityLabel, "high priority label")).x).toBeCloseTo(
      (await requireBox(lowPriorityLabel, "low priority label")).x,
      0,
    );

    await assertGroupedColumnsAligned(testPage, parentRow, parent.id);

    await disclosure.click();
    await expect(childRow).toBeHidden();
    await expect(group.getByTestId("office-task-group-count-priority-high")).toHaveText("2");
  });

  test("restores a searched task when a priority edit fails under an active filter", async ({
    testPage,
    apiClient,
    officeSeed,
  }) => {
    const title = "Search rollback task";
    const task = await apiClient.createTask(officeSeed.workspaceId, title, {
      workflow_id: officeSeed.workflowId,
      priority: "high",
    });
    await testPage.goto("/office/tasks");
    const filter = await openTaskListingPanel(testPage, "filter");
    const checkbox = filter
      .getByTestId("office-task-filter-controls")
      .getByRole("checkbox", { name: "High", exact: true });
    const [saved] = await Promise.all([
      waitForHttp(testPage, "PATCH", /\/api\/v1\/user\/settings$/, {
        predicate: (response) => Boolean(response.request().postDataJSON().office_task_filters),
      }),
      checkbox.check(),
    ]);
    expect(saved.ok()).toBe(true);
    await closeTaskListingPanel(testPage, "filter");
    const searched = waitForHttp(testPage, "GET", /\/office\/workspaces\/[^/]+\/tasks\/search$/);
    await testPage.getByTestId("office-task-search").fill(title);
    await searched;
    const row = testPage.getByTestId(`office-task-row-${task.id}`);
    const updatePath = `/api/v1/office/tasks/${task.id}`;
    await testPage.route(`**${updatePath}`, (route) =>
      route.request().method() === "PATCH"
        ? route.fulfill({ status: 409, json: { error: "Priority change rejected" } })
        : route.continue(),
    );
    const priority = row.getByTestId("priority-picker-trigger");
    await priority.click();
    const rejected = waitForHttp(testPage, "PATCH", new RegExp(`${updatePath}$`));
    await row.getByTestId("priority-picker-option-low").click();
    expect((await rejected).status()).toBe(409);
    await expect(priority).toContainText("High");
    const reset = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      office_task_filters: { workspace_id: officeSeed.workspaceId, priorities: [] },
    });
    expect(reset.ok).toBe(true);
  });

  test("sorts loaded and searched Office Board cards by title", async ({
    testPage,
    apiClient,
    officeSeed,
  }) => {
    const titles = ["Board ordering Alpha", "Board ordering Zulu"];
    for (const title of titles) {
      await apiClient.createTask(officeSeed.workspaceId, title, {
        workflow_id: officeSeed.workflowId,
      });
    }
    await testPage.goto("/office/tasks");
    await testPage.getByTestId("task-listing-view-board").click();
    await testPage.getByTestId("task-listing-display-button").click();
    await testPage.getByTestId("office-task-sort-select").click();
    await testPage.getByRole("option", { name: "Title", exact: true }).click();
    await testPage.getByTestId("office-task-sort-asc").click();
    await testPage.keyboard.press("Escape");
    const cards = testPage.getByTestId("board-column-todo").getByText(/^Board ordering /);
    await expect(cards).toHaveText(titles);

    const searched = waitForHttp(testPage, "GET", /\/office\/workspaces\/[^/]+\/tasks\/search$/);
    await testPage.getByTestId("office-task-search").fill("Board ordering");
    await searched;
    await testPage.getByTestId("task-listing-display-button").click();
    await testPage.getByTestId("office-task-sort-desc").click();
    await testPage.keyboard.press("Escape");
    await expect(cards).toHaveText([...titles].reverse());
  });

  test("opens a wide task peek and restores the list row focus when it closes", async ({
    testPage,
    apiClient,
    officeSeed,
  }) => {
    const title = `Wide ${"W".repeat(54)}`;
    const description = `Long detail text ${"B".repeat(2400)}`;
    const task = await apiClient.createTask(officeSeed.workspaceId, title, {
      workflow_id: officeSeed.workflowId,
      description,
    });

    await testPage.setViewportSize({ width: 1600, height: 900 });
    await testPage.goto("/office/tasks");
    const row = testPage.getByTestId(`office-task-row-${task.id}`);
    await expect(row).toBeVisible({ timeout: 10_000 });
    const sourceTitle = row.getByText(title, { exact: true });
    await expect(sourceTitle).toBeVisible();
    expect((await requireBox(sourceTitle, "source row title")).width).toBeGreaterThanOrEqual(100);
    await expectLocatorContainedBy(sourceTitle, row, "source row title");
    await row.scrollIntoViewIfNeeded();
    await row.focus();
    const main = testPage.locator('main[data-office-route="/office/tasks"]');
    await main.evaluate((element) => {
      element.scrollTop = Math.min(120, element.scrollHeight - element.clientHeight);
    });
    await row.scrollIntoViewIfNeeded();
    const listScrollBefore = await main.evaluate((element) => element.scrollTop);
    await row.locator("[data-office-task-open]").click();

    await expect(testPage).toHaveURL(new RegExp(`/office/tasks\\?peek=${task.id}$`));
    const pane = testPage.getByTestId("office-task-peek-panel");
    await expect(pane).toBeVisible();
    const [rowBox, paneBox] = await Promise.all([
      requireBox(row, "source task row"),
      requireBox(pane, "task detail pane"),
    ]);
    expect(rowBox.x + rowBox.width).toBeLessThanOrEqual(paneBox.x + 1);
    await expect(testPage.getByTestId("office-task-open-full")).toHaveAttribute(
      "href",
      `/office/tasks/${task.id}`,
    );
    const paneTitle = pane.getByTestId("office-task-title");
    await expect(paneTitle).toHaveText(title);
    await expect(paneTitle).toHaveCount(1);
    await expect(pane.getByTestId("office-task-properties-trigger")).toBeVisible();
    const body = pane.getByTestId("office-task-body-content");
    const bodyBox = await requireBox(body, "task detail scroll area");
    expect(bodyBox.x).toBeGreaterThanOrEqual(paneBox.x - 1);
    expect(bodyBox.x + bodyBox.width).toBeLessThanOrEqual(paneBox.x + paneBox.width + 1);
    await expectLocatorContainedBy(paneTitle, body, "detail title");
    const detailDescription = pane.getByTestId("office-task-description");
    await expect(detailDescription).toContainText(description);
    const [titleMetrics, descriptionMetrics] = await Promise.all([
      paneTitle.evaluate((element) => ({
        clientWidth: element.clientWidth,
        height: element.getBoundingClientRect().height,
        scrollWidth: element.scrollWidth,
      })),
      detailDescription.evaluate((element) => ({
        clientWidth: element.clientWidth,
        height: element.getBoundingClientRect().height,
        scrollWidth: element.scrollWidth,
      })),
    ]);
    expect(titleMetrics.scrollWidth).toBeLessThanOrEqual(titleMetrics.clientWidth);
    expect(titleMetrics.height).toBeGreaterThan(40);
    expect(descriptionMetrics.scrollWidth).toBeLessThanOrEqual(descriptionMetrics.clientWidth);
    expect(descriptionMetrics.height).toBeGreaterThan(100);
    const bodyWidth = await body.evaluate((element) => ({
      clientWidth: element.clientWidth,
      scrollWidth: element.scrollWidth,
    }));
    expect(bodyWidth.scrollWidth).toBeLessThanOrEqual(bodyWidth.clientWidth);

    const rowProperties = row.getByTestId(`office-task-row-properties-${task.id}`);
    await rowProperties.click();
    const propertiesDialog = testPage.getByRole("dialog", { name: "Properties" });
    await expect(propertiesDialog).toBeVisible();
    await expect(propertiesDialog.getByTestId("priority-picker-trigger")).toBeVisible();
    await expect(propertiesDialog.getByTestId("project-picker-trigger")).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(propertiesDialog).toBeHidden();
    await expect(pane).toBeVisible();

    const mainScrollBeforeDetailScroll = await main.evaluate((element) => element.scrollTop);
    await body.evaluate((element) => {
      element.scrollTop = element.scrollHeight;
    });
    expect(await body.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
    await expect(main).toHaveJSProperty("scrollTop", mainScrollBeforeDetailScroll);

    await testPage.getByTestId("office-task-peek-close").click();
    await expect(testPage).toHaveURL(/\/office\/tasks$/);
    await expect(row).toBeVisible();
    await expect(row.locator("[data-office-task-open]")).toBeFocused();
    await expect(main).toHaveJSProperty("scrollTop", listScrollBefore);
  });

  test("task search returns matching results and an empty array for no match", async ({
    apiClient,
    officeApi,
    officeSeed,
  }) => {
    await apiClient.createTask(officeSeed.workspaceId, "Searchable Unique Task XYZ987", {
      workflow_id: officeSeed.workflowId,
    });

    const results = await officeApi.searchTasks(officeSeed.workspaceId, "XYZ987");
    const tasks = (results as { tasks: Record<string, unknown>[] }).tasks;
    expect(tasks.length).toBeGreaterThan(0);
    const found = tasks.find(
      (t) =>
        (t as Record<string, unknown>).title &&
        ((t as Record<string, unknown>).title as string).includes("XYZ987"),
    );
    expect(found).toBeDefined();
    const empty = (await officeApi.searchTasks(
      officeSeed.workspaceId,
      "NORESULT_NONEXISTENT_TOKEN_99999",
    )) as { tasks: unknown[] };
    expect(Array.isArray(empty.tasks)).toBe(true);
    expect(empty.tasks).toHaveLength(0);
  });

  test("dragging a card to another column changes the task status", async ({
    testPage,
    apiClient,
    officeApi,
    officeSeed,
  }) => {
    // Fillers pile up in todo (the CREATED wire state normalizes there - see
    // office-task-normalize.ts's STATUS_MAP - and it's where a task created
    // with no workflow_step_id lands) so that column is visibly taller than
    // the empty in_progress column. Flex row stretch then makes in_progress
    // span the same height on screen, but its droppable was previously sized
    // to its own (empty) content - about one min-h box. Dropping in the
    // resulting blank space, not at the column's own reported center, is
    // what actually exercises that gap.
    for (let i = 0; i < 6; i++) {
      await apiClient.createTask(officeSeed.workspaceId, `Filler ${i}`, {
        workflow_id: officeSeed.workflowId,
      });
    }
    const task = await apiClient.createTask(officeSeed.workspaceId, "Board Drag Task", {
      workflow_id: officeSeed.workflowId,
    });

    await testPage.goto("/office/tasks");
    await testPage.getByTestId("task-listing-view-board").click();

    const card = testPage.getByTestId(`board-card-${task.id}`);
    await expect(card).toBeVisible({ timeout: 15_000 });

    const tallColumn = testPage.getByTestId("board-column-todo");
    const target = testPage.getByTestId("board-column-in_progress");
    await expect(target).toBeVisible();
    // The drop must actually move the card, so it cannot already live there.
    await expect(target.getByTestId(`board-card-${task.id}`)).toHaveCount(0);

    const from = await card.boundingBox();
    const tallBox = await tallColumn.boundingBox();
    const targetBox = await target.boundingBox();
    expect(from).not.toBeNull();
    expect(tallBox).not.toBeNull();
    expect(targetBox).not.toBeNull();

    // The drop point's Y comes from the tall todo column's real height, not
    // from the target column's own reported box - so a target droppable
    // that under-reports its own height (the exact shape of the bug this
    // reproduces) cannot make the test pass by construction.
    const dropX = targetBox!.x + targetBox!.width / 2;
    const dropY = tallBox!.y + tallBox!.height - 10;

    // dnd-kit's PointerSensor needs a real pointer path, not a single jump:
    // the 8px activation distance only trips on intermediate moves.
    await testPage.mouse.move(from!.x + from!.width / 2, from!.y + from!.height / 2);
    await testPage.mouse.down();
    await testPage.mouse.move(dropX, dropY, { steps: 12 });
    await testPage.mouse.up();

    // The card lands in the target column...
    await expect(target.getByTestId(`board-card-${task.id}`)).toBeVisible({ timeout: 15_000 });

    // ...and the move is persisted, not just an optimistic store patch.
    await expect
      .poll(
        async () => {
          const persisted = (await officeApi.getTask(task.id)) as { task: { status: string } };
          return persisted.task.status;
        },
        { timeout: 15_000 },
      )
      .toBe("in_progress");
  });

  test("dragging a searched card updates the visible search result", async ({
    testPage,
    apiClient,
    officeApi,
    officeSeed,
  }) => {
    for (let i = 0; i < 6; i++) {
      await apiClient.createTask(officeSeed.workspaceId, `Searched Board Filler ${i}`, {
        workflow_id: officeSeed.workflowId,
      });
    }
    const task = await apiClient.createTask(officeSeed.workspaceId, "Searched Board Drag Task", {
      workflow_id: officeSeed.workflowId,
    });

    await testPage.goto("/office/tasks");
    await testPage.getByTestId("task-listing-view-board").click();

    const searchInput = testPage.getByPlaceholder(/search tasks/i);
    const searchResponse = testPage.waitForResponse(
      (response) =>
        response.url().includes("/tasks/search?") &&
        response.request().method() === "GET" &&
        response.ok(),
    );
    await searchInput.fill("Searched Board");
    await searchResponse;

    const card = testPage.getByTestId(`board-card-${task.id}`);
    await expect(card).toBeVisible({ timeout: 15_000 });

    const tallColumn = testPage.getByTestId("board-column-todo");
    const target = testPage.getByTestId("board-column-in_progress");
    await expect(target.getByTestId(`board-card-${task.id}`)).toHaveCount(0);

    const from = await card.boundingBox();
    const tallBox = await tallColumn.boundingBox();
    const targetBox = await target.boundingBox();
    expect(from).not.toBeNull();
    expect(tallBox).not.toBeNull();
    expect(targetBox).not.toBeNull();

    await testPage.mouse.move(from!.x + from!.width / 2, from!.y + from!.height / 2);
    await testPage.mouse.down();
    await testPage.mouse.move(
      targetBox!.x + targetBox!.width / 2,
      tallBox!.y + tallBox!.height - 10,
      { steps: 12 },
    );
    await testPage.mouse.up();

    await expect
      .poll(
        async () => {
          const persisted = (await officeApi.getTask(task.id)) as { task: { status: string } };
          return persisted.task.status;
        },
        { timeout: 15_000 },
      )
      .toBe("in_progress");
    await expect(target.getByTestId(`board-card-${task.id}`)).toBeVisible({ timeout: 15_000 });
  });
});
