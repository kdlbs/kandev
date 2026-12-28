import { test, expect } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { openPhoneList } from "./mobile-list-helpers";
import {
  expectSidebarRootOrder,
  readPreviousSidebarColorPatch,
  readPreviousSidebarViewState,
  restoreSidebarSortColors,
  restoreSidebarViewState,
  saveSidebarRunningRankView,
} from "./sidebar-running-first-activity-sort-helpers";

test.describe.configure({ retries: 0 });

const DEFAULT_VIEW = {
  id: "view-all-tasks",
  name: "All tasks",
  filters: [],
  sort: { key: "state", direction: "asc" },
  group: "none",
  group_indent: true,
  collapsed_groups: [],
};

async function saveWorkspaceView(
  apiClient: ApiClient,
  workspaceId: string,
  views: Array<Record<string, unknown>>,
  activeViewId: string,
) {
  await apiClient.saveUserSettings({
    sidebar_view_state: {
      workspace_id: workspaceId,
      views,
      active_view_id: activeViewId,
      draft: null,
    },
  });
}

test("saved views: phone List selects the saved view for its active workspace", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const token = `phone-view-${Date.now()}`;
  const viewA = {
    ...DEFAULT_VIEW,
    id: `${token}-a`,
    name: "Workspace A mobile view",
    filters: [{ id: `${token}-filter-a`, dimension: "titleMatch", op: "matches", value: token }],
  };
  const viewB = { ...DEFAULT_VIEW, id: `${token}-b`, name: "Workspace B mobile view" };
  const archivedView = {
    ...DEFAULT_VIEW,
    id: `${token}-archived`,
    name: "Archived",
    filters: [{ id: `${token}-filter-archived`, dimension: "archived", op: "is", value: true }],
  };
  const taskA = await apiClient.createTask(seedData.workspaceId, `${token} A result`, {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const taskOther = await apiClient.createTask(seedData.workspaceId, `unrelated-${Date.now()}`, {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const archivedTask = await apiClient.createTask(
    seedData.workspaceId,
    `${token} archived result`,
    {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    },
  );
  await apiClient.archiveTask(archivedTask.id);
  const previousSettings = await apiClient.getUserSettings();
  const previousA = await readPreviousSidebarViewState(apiClient, seedData.workspaceId);
  const other = await apiClient.createWorkspace(`${token} other workspace`);
  await apiClient.createWorkflow(other.id, `${token} workflow`, "simple");
  const previousB = await readPreviousSidebarViewState(apiClient, other.id);
  const previousWorkspaceId = previousSettings.settings.workspace_id;
  const previousLayout = previousSettings.settings.kanban_view_mode;

  await saveWorkspaceView(
    apiClient,
    seedData.workspaceId,
    [DEFAULT_VIEW, viewA, archivedView],
    archivedView.id,
  );
  await saveWorkspaceView(apiClient, other.id, [DEFAULT_VIEW, viewB], viewB.id);

  try {
    await openPhoneList(testPage);
    const tabs = testPage.getByTestId("sidebar-view-chip-row");
    const chipA = tabs.getByTestId("sidebar-view-chip").filter({ hasText: viewA.name });
    const archivedChip = tabs.getByTestId("sidebar-view-chip").filter({ hasText: "Archived" });
    await expect(archivedChip).toBeVisible();
    await expect(archivedChip).toHaveAttribute("data-active", "true");
    await archivedChip.scrollIntoViewIfNeeded();
    await expect(
      testPage.getByTestId("sidebar-task-item").filter({ hasText: archivedTask.title }),
    ).toBeVisible();
    await expect(
      testPage.getByTestId("sidebar-task-item").filter({ hasText: taskOther.title }),
    ).toHaveCount(0);
    await prCapture.screenshot("mobile-list-views-before", {
      caption: "Archived saved view and its results in the phone List before switching tabs.",
    });
    const header = testPage
      .locator("header")
      .filter({ has: testPage.getByTestId("mobile-topbar-page-context") });
    const [headerBox, chipBox, firstTaskBox] = await Promise.all([
      header.boundingBox(),
      archivedChip.boundingBox(),
      testPage.getByTestId("sidebar-task-item").first().boundingBox(),
    ]);
    expect(headerBox).not.toBeNull();
    expect(chipBox).not.toBeNull();
    expect(firstTaskBox).not.toBeNull();
    if (!headerBox || !chipBox || !firstTaskBox) return;
    expect(chipBox.height).toBeGreaterThanOrEqual(44);
    const face = await archivedChip.evaluate((element) => {
      const style = getComputedStyle(element);
      const bounds = element.getBoundingClientRect();
      return {
        className: element.className,
        height: bounds.height,
        backgroundClip: style.backgroundClip,
        borderTop: style.borderTopWidth,
        borderBottom: style.borderBottomWidth,
        paddingTop: style.paddingTop,
        paddingBottom: style.paddingBottom,
        top: bounds.top + Number.parseFloat(style.borderTopWidth),
        bottom: bounds.bottom - Number.parseFloat(style.borderBottomWidth),
        edgeHitTest: [
          [bounds.left + 1, bounds.top + bounds.height / 2],
          [bounds.right - 1, bounds.top + bounds.height / 2],
        ].map(([x, y]) => {
          const hit = document.elementFromPoint(x, y);
          return Boolean(hit && (hit === element || element.contains(hit)));
        }),
      };
    });
    await test.info().attach("mobile-list-view-geometry", {
      body: JSON.stringify(
        {
          viewport: testPage.viewportSize(),
          headerBox,
          chipBox,
          firstTaskBox,
          face,
        },
        null,
        2,
      ),
      contentType: "application/json",
    });
    expect(face.edgeHitTest).toEqual([true, true]);
    expect(face.height).toBe(44);
    expect(face.bottom - face.top).toBe(36);
    expect(face.backgroundClip).toBe("padding-box");
    expect(face.top - headerBox.y - headerBox.height).toBeGreaterThanOrEqual(8);
    expect(firstTaskBox.y - face.bottom).toBeGreaterThanOrEqual(8);

    for (const width of [767]) {
      await testPage.setViewportSize({ width, height: 852 });
      await expect(archivedChip).toBeVisible();
      const responsiveGeometry = await archivedChip.evaluate((element) => {
        const bounds = element.getBoundingClientRect();
        const style = getComputedStyle(element);
        return {
          height: bounds.height,
          backgroundClip: style.backgroundClip,
          borderTop: style.borderTopWidth,
          borderBottom: style.borderBottomWidth,
        };
      });
      expect(responsiveGeometry.height).toBe(44);
      expect(responsiveGeometry.backgroundClip).toBe("padding-box");
      expect(responsiveGeometry.borderTop).toBe("4px");
      expect(responsiveGeometry.borderBottom).toBe("4px");
    }
    await testPage.setViewportSize({ width: 768, height: 852 });
    await expect(tabs).toHaveCount(0);
    const desktopViewPicker = testPage.getByTestId("tasks-view-picker");
    await expect(desktopViewPicker).toBeVisible();
    await desktopViewPicker.click();
    const desktopViewsMenu = testPage
      .getByRole("menu")
      .filter({ has: testPage.getByTestId("sidebar-view-chip") });
    await expect(
      desktopViewsMenu.getByTestId("sidebar-view-chip").filter({ hasText: "Archived" }),
    ).toHaveAttribute("data-active", "true");
    await testPage.keyboard.press("Escape");
    await testPage.setViewportSize({ width: 393, height: 852 });
    await expect(archivedChip).toBeVisible();

    await expect(tabs.getByTestId("sidebar-view-chip").filter({ hasText: viewB.name })).toHaveCount(
      0,
    );
    await expect(testPage.getByTestId("tasks-list-archive-modes")).toHaveCount(0);

    const allTasksChip = tabs.getByTestId("sidebar-view-chip").filter({ hasText: "All tasks" });
    await archivedChip.tap({ position: { x: chipBox.width - 2, y: chipBox.height / 2 } });
    await expect(
      testPage.getByTestId("sidebar-task-item").filter({ hasText: archivedTask.title }),
    ).toBeVisible();
    await allTasksChip.scrollIntoViewIfNeeded();
    const allTasksBox = await allTasksChip.boundingBox();
    expect(allTasksBox).not.toBeNull();
    if (!allTasksBox) return;
    await allTasksChip.tap({ position: { x: 2, y: allTasksBox.height / 2 } });
    await expect(
      testPage.getByTestId("sidebar-task-item").filter({ hasText: taskOther.title }),
    ).toBeVisible();
    await expect(
      testPage.getByTestId("sidebar-task-item").filter({ hasText: archivedTask.title }),
    ).toHaveCount(0);
    await prCapture.screenshot("mobile-list-views-all-tasks", {
      caption: "All tasks saved view and its results in the phone List after switching tabs.",
    });
    await chipA.tap();
    await expect(
      testPage.getByTestId("sidebar-task-item").filter({ hasText: taskA.title }),
    ).toBeVisible();
    await expect(
      testPage.getByTestId("sidebar-task-item").filter({ hasText: taskOther.title }),
    ).toHaveCount(0);

    await testPage.getByTestId("app-nav-trigger").tap();
    await testPage.getByTestId("mobile-workspace-trigger").tap();
    await testPage.getByTestId(`mobile-workspace-item-${other.id}`).tap();
    await testPage.goto("/tasks");
    await expect(testPage.getByTestId("sidebar-view-chip-row")).toBeVisible();
    const workspaceBTabs = testPage.getByTestId("sidebar-view-chip-row");
    await expect(
      workspaceBTabs.getByTestId("sidebar-view-chip").filter({ hasText: viewB.name }),
    ).toBeVisible();
    await expect(
      workspaceBTabs.getByTestId("sidebar-view-chip").filter({ hasText: viewA.name }),
    ).toHaveCount(0);
    await expect(
      workspaceBTabs.getByTestId("sidebar-view-chip").filter({ hasText: viewB.name }),
    ).toHaveAttribute("data-active", "true");
  } finally {
    await restoreSidebarViewState(apiClient, seedData.workspaceId, previousA);
    await restoreSidebarViewState(apiClient, other.id, previousB);
    await apiClient.saveUserSettings({
      workspace_id: previousWorkspaceId ?? seedData.workspaceId,
      ...(previousLayout === undefined ? {} : { kanban_view_mode: previousLayout }),
    });
  }
});

test("keeps phone List content readable while scrolled to its last task", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const token = `phone-scroll-${Date.now()}`;
  const created = await Promise.all(
    Array.from({ length: 14 }, (_, index) =>
      apiClient.createTask(
        seedData.workspaceId,
        `${token} task ${String(index + 1).padStart(2, "0")}`,
        {
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
        },
      ),
    ),
  );

  await openPhoneList(testPage);
  const rows = testPage.getByTestId("sidebar-task-item");
  await expect(rows).toHaveCount(created.length);
  const scrollArea = testPage.getByTestId("mobile-tasks-list-scroll");
  await expect
    .poll(() => scrollArea.evaluate((element) => element.scrollHeight - element.clientHeight))
    .toBeGreaterThan(0);
  await scrollArea.evaluate((element) => {
    element.scrollTop = Math.floor(element.scrollHeight / 2);
  });
  await expect.poll(() => scrollArea.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
  await prCapture.screenshot("mobile-list-scrolled", {
    caption: "The phone List keeps its task rows visible as the list scrolls.",
  });
  await scrollArea.evaluate((element) => {
    element.scrollTop = element.scrollHeight;
  });
  await expect
    .poll(() => scrollArea.evaluate((element) => element.scrollTop + element.clientHeight))
    .toBeGreaterThanOrEqual((await scrollArea.evaluate((element) => element.scrollHeight)) - 1);
  await expect(rows.last()).toBeVisible();
  await prCapture.screenshot("mobile-list-end", {
    caption: "The final phone List row remains visible at the end of the scroll area.",
  });
});

test("view options: the left List control edits the selected saved view and discards its draft", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const previous = await readPreviousSidebarViewState(apiClient, seedData.workspaceId);
  const view = {
    ...DEFAULT_VIEW,
    id: `phone-editor-${Date.now()}`,
    name: "Phone editor view",
    sort: { key: "lastActivityAt", direction: "desc" },
  };
  await saveWorkspaceView(apiClient, seedData.workspaceId, [DEFAULT_VIEW, view], view.id);
  const savedState = await readPreviousSidebarViewState(apiClient, seedData.workspaceId);

  try {
    await openPhoneList(testPage);
    await testPage.getByTestId("mobile-topbar-page-context").tap();
    const options = testPage.getByRole("dialog", { name: "View options" });
    const editor = options.getByTestId("mobile-list-view-editor");
    await expect(editor.getByTestId("sidebar-filter-active-view-name")).toHaveText(view.name);
    await expect(editor.getByTestId("mobile-list-view-editor-scroll")).toHaveCSS(
      "overflow-y",
      "auto",
    );
    await editor.getByTestId("sidebar-sort-settings-toggle").tap();
    await expect(editor.getByTestId("sidebar-sort-chain-editor")).toBeVisible();

    await editor.getByTestId("sidebar-group-settings-toggle").tap();
    await editor.getByTestId("group-key-select").tap();
    await testPage.getByRole("option", { name: "Workflow step", exact: true }).tap();
    await expect(editor.getByTestId("mobile-list-view-draft-footer")).toBeVisible();
    await editor.getByTestId("view-discard-button").tap();
    await expect(editor.getByTestId("mobile-list-view-draft-footer")).toHaveCount(0);
    await expect
      .poll(() => readPreviousSidebarViewState(apiClient, seedData.workspaceId))
      .toEqual(savedState);
  } finally {
    await restoreSidebarViewState(apiClient, seedData.workspaceId, previous);
  }
});

test("phone List saves a draft as a separate view and restores it on reload", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const { workspaceId } = seedData;
  const previous = await readPreviousSidebarViewState(apiClient, workspaceId);
  await saveWorkspaceView(apiClient, workspaceId, [DEFAULT_VIEW], DEFAULT_VIEW.id);
  try {
    await openPhoneList(testPage);
    await testPage.getByTestId("mobile-topbar-page-context").tap();
    const editor = testPage.getByTestId("mobile-list-view-editor");
    await editor.getByTestId("sidebar-group-settings-toggle").tap();
    await editor.getByTestId("group-key-select").tap();
    await testPage.getByRole("option", { name: "Workflow step", exact: true }).tap();
    await editor.getByTestId("view-save-as-button").tap();
    await editor.getByTestId("view-save-as-name-input").fill("By step");
    await editor.getByTestId("view-save-as-confirm").tap();
    await expect
      .poll(async () => {
        const saved = await readPreviousSidebarViewState(apiClient, workspaceId);
        return saved?.views.find((view) => view.id === saved.active_view_id)?.name;
      })
      .toBe("By step");
    const saved = await readPreviousSidebarViewState(apiClient, workspaceId);
    expect(saved?.views.find((view) => view.id === DEFAULT_VIEW.id)?.group).toBe("none");
    await testPage.reload();
    await expect(
      testPage.getByTestId("sidebar-view-chip").filter({ hasText: "By step" }),
    ).toHaveAttribute("data-active", "true");
  } finally {
    await restoreSidebarViewState(apiClient, workspaceId, previous);
  }
});

test("search toggle: phone List reveals a focused temporary search without saved writes", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const token = `phone-search-${Date.now()}`;
  const matchingTask = await apiClient.createTask(seedData.workspaceId, `${token} match`, {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const otherTask = await apiClient.createTask(seedData.workspaceId, `${token} other`, {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const previousViews = await readPreviousSidebarViewState(apiClient, seedData.workspaceId);
  try {
    await openPhoneList(testPage);
    await expect(testPage.getByTestId("mobile-list-search-row")).toHaveCount(0);
    await expect(testPage.getByTestId("mobile-list-search-toggle")).toBeVisible();
    await testPage.getByTestId("mobile-list-search-toggle").tap();
    const search = testPage.getByTestId("mobile-list-search-input");
    await expect(search).toBeFocused();
    await search.fill(token + " match");
    await expect(
      testPage.getByTestId("sidebar-task-item").filter({ hasText: matchingTask.title }),
    ).toBeVisible();
    await expect(
      testPage.getByTestId("sidebar-task-item").filter({ hasText: otherTask.title }),
    ).toHaveCount(0);
    expect(await readPreviousSidebarViewState(apiClient, seedData.workspaceId)).toEqual(
      previousViews,
    );
  } finally {
    await restoreSidebarViewState(apiClient, seedData.workspaceId, previousViews);
  }
});

test("sort chain: phone List applies Running, Red, Orange, then activity before paging", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  const token = `phone-chain-${Date.now()}`;
  const previousViews = await readPreviousSidebarViewState(apiClient, seedData.workspaceId);
  const previousColors = await readPreviousSidebarColorPatch(apiClient);
  const taskOptions = {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  };
  const runningRed = await apiClient.createTask(
    seedData.workspaceId,
    `${token} running red`,
    taskOptions,
  );
  const runningOrange = await apiClient.createTask(
    seedData.workspaceId,
    `${token} running orange`,
    taskOptions,
  );
  const idleRedOld = await apiClient.createTask(
    seedData.workspaceId,
    `${token} idle red old`,
    taskOptions,
  );
  const idleRedNew = await apiClient.createTask(
    seedData.workspaceId,
    `${token} idle red new`,
    taskOptions,
  );
  const idleOrange = await apiClient.createTask(
    seedData.workspaceId,
    `${token} idle orange`,
    taskOptions,
  );
  for (let offset = 0; offset < 100; offset += 10) {
    await Promise.all(
      Array.from({ length: 10 }, (_, index) =>
        apiClient.seedTask(seedData.workspaceId, `${token} filler ${offset + index}`, taskOptions),
      ),
    );
  }
  const { session_id: redSession } = await apiClient.seedTaskSession(runningRed.id, {
    state: "RUNNING",
    startedAt: new Date(Date.now() - 60_000).toISOString(),
  });
  const { session_id: orangeSession } = await apiClient.seedTaskSession(runningOrange.id, {
    state: "RUNNING",
    startedAt: new Date(Date.now() - 60_000).toISOString(),
  });
  await apiClient.setPrimarySession(redSession);
  await apiClient.setPrimarySession(orangeSession);
  await apiClient.saveUserSettings({
    sidebar_task_color_patch: {
      colors: {
        [runningRed.id]: "red",
        [runningOrange.id]: "orange",
        [idleRedOld.id]: "red",
        [idleRedNew.id]: "red",
        [idleOrange.id]: "orange",
      },
      if_missing: false,
    },
  });
  await apiClient.updateTaskTitle(idleRedNew.id, `${token} idle red newest`);
  const viewId = `${token}-view`;
  await saveSidebarRunningRankView(apiClient, seedData, viewId, token);

  try {
    await openPhoneList(testPage);
    const list = testPage.getByTestId("mobile-tasks-list-scroll");
    await expect(list.getByTestId("sidebar-page-controls")).toContainText("Page 1 of 2");
    await expectSidebarRootOrder(
      list,
      [runningRed.id, runningOrange.id, idleRedNew.id, idleRedOld.id, idleOrange.id],
      [runningRed.id, runningOrange.id, idleRedNew.id, idleRedOld.id, idleOrange.id],
    );
    await list.getByRole("button", { name: "Next" }).click();
    await expect(list.getByTestId("sidebar-page-controls")).toContainText("Page 2 of 2");
    await expect(
      list
        .locator("[data-task-row-id]")
        .filter({ hasText: `${token} filler` })
        .first(),
    ).toBeVisible();
  } finally {
    await restoreSidebarViewState(apiClient, seedData.workspaceId, previousViews);
    await restoreSidebarSortColors(
      apiClient,
      [runningRed.id, runningOrange.id, idleRedOld.id, idleRedNew.id, idleOrange.id],
      previousColors,
    );
  }
});

test("pagination: phone List keeps task browsing bounded and row navigation usable", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  const token = `phone-pagination-${Date.now()}`;
  const previousViews = await readPreviousSidebarViewState(apiClient, seedData.workspaceId);
  for (let offset = 0; offset < 100; offset += 10) {
    await Promise.all(
      Array.from({ length: 10 }, (_, index) =>
        apiClient.seedTask(seedData.workspaceId, `${token} row ${offset + index}`, {
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
        }),
      ),
    );
  }
  const navigationTask = await apiClient.createTask(seedData.workspaceId, `${token} navigation`, {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const { session_id: navigationSession } = await apiClient.seedTaskSession(navigationTask.id, {
    state: "COMPLETED",
    completedAt: new Date().toISOString(),
  });
  await apiClient.setPrimarySession(navigationSession);
  const viewId = `${token}-view`;
  await saveWorkspaceView(
    apiClient,
    seedData.workspaceId,
    [
      {
        ...DEFAULT_VIEW,
        id: viewId,
        name: `${token} saved view`,
        filters: [{ id: `${token}-filter`, dimension: "titleMatch", op: "matches", value: token }],
        sort: { key: "lastActivityAt", direction: "desc" },
      },
    ],
    viewId,
  );

  try {
    await openPhoneList(testPage);
    const list = testPage.getByTestId("mobile-tasks-list-scroll");
    await expect(list.getByTestId("sidebar-page-controls")).toContainText("Page 1 of 2");
    const pagination = list.getByTestId("sidebar-page-controls");
    await pagination.getByRole("button", { name: "Next" }).click();
    await expect(pagination).toContainText("Page 2 of 2");
    await pagination.getByRole("button", { name: "Previous" }).click();
    await expect(pagination).toContainText("Page 1 of 2");
    await list
      .getByTestId("sidebar-task-item")
      .filter({ hasText: `${token} navigation` })
      .click();
    await expect(testPage).toHaveURL(new RegExp(`/t/${navigationTask.id}$`));
  } finally {
    await restoreSidebarViewState(apiClient, seedData.workspaceId, previousViews);
  }
});
