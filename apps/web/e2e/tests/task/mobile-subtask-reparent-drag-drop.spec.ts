import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { type CDPSession, type Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import { SessionPage } from "../../pages/session-page";
import { settledBoundingBox } from "../../helpers/settled-box";

/**
 * Touch-drags a task row's handle onto a nest drop zone via CDP touch events.
 * dnd-kit's TouchSensor needs the 250ms delay to elapse and then >5px of
 * travel before the drag activates; the nest zone renders only once the drag
 * is live, so its box is resolved mid-drag. The sheet scrolls, so both the
 * source handle and the target zone are scrolled into view before their
 * coordinates are read.
 */
async function touchDragRowToNestZone(
  page: Page,
  cdp: CDPSession,
  handleLocator: ReturnType<Page["locator"]>,
  zoneLocator: ReturnType<Page["locator"]>,
) {
  const handleBox = await settledBoundingBox(handleLocator);
  const startX = handleBox.x + handleBox.width / 2;
  const startY = handleBox.y + handleBox.height / 2;
  await cdp.send("Input.dispatchTouchEvent", {
    type: "touchStart",
    touchPoints: [{ x: startX, y: startY }],
  });
  await dwell(
    page,
    350,
    "library-timer",
    "dnd-kit's TouchSensor arms a 250ms activation timer on touchStart and only starts the drag if the touch is still held when it fires; nothing renders while that timer runs",
  );
  await cdp.send("Input.dispatchTouchEvent", {
    type: "touchMove",
    touchPoints: [{ x: startX + 14, y: startY }],
  });
  // The zone appearing is the signal that the drag went live, and asserting
  // it is itself the wait -- no settle needed before or after.
  await expect(zoneLocator).toBeVisible();
  const to = await settledBoundingBox(zoneLocator);
  const endX = to.x + to.width / 2;
  const endY = to.y + to.height / 2;
  for (let i = 1; i <= 10; i++) {
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchMove",
      touchPoints: [
        { x: startX + ((endX - startX) * i) / 10, y: startY + ((endY - startY) * i) / 10 },
      ],
    });
  }
  await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
}

test.describe("Mobile subtask re-parenting by drag and drop", () => {
  test("re-parents a subtask onto another root with a touch drag", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const placement = {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    };
    const oldParent = await apiClient.createTask(
      seedData.workspaceId,
      "Mobile reparent old parent",
      placement,
    );
    const newParent = await apiClient.createTask(
      seedData.workspaceId,
      "Mobile reparent new parent",
      placement,
    );
    const child = await apiClient.createTask(seedData.workspaceId, "Mobile reparent child", {
      ...placement,
      parent_id: oldParent.id,
      workspace_mode: "inherit_parent",
    });

    await testPage.goto(`/t/${newParent.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await openPhoneTaskSwitcher(testPage, "click");

    const taskSheet = testPage.getByRole("dialog", { name: "Tasks" });
    const taskBlock = (taskId: string) =>
      taskSheet.locator(`[data-testid="sortable-task-block"][data-task-id="${taskId}"]`);
    await expect(taskBlock(child.id)).toHaveAttribute("data-depth", "1");

    const cdp = await testPage.context().newCDPSession(testPage);
    await touchDragRowToNestZone(
      testPage,
      cdp,
      taskBlock(child.id).getByTestId("sortable-task-handle").first(),
      taskBlock(newParent.id).getByTestId("nest-drop-zone"),
    );

    await expect(taskBlock(newParent.id).locator(`[data-task-id="${child.id}"]`)).toHaveCount(1, {
      timeout: 10_000,
    });

    await expect
      .poll(async () => {
        const task = await apiClient.getTask(child.id);
        const workspace = task.metadata?.workspace as { mode?: string } | undefined;
        return { parentId: task.parent_id ?? "", workspaceMode: workspace?.mode };
      })
      .toEqual({ parentId: newParent.id, workspaceMode: "shared_group" });
  });

  test("long-press opens the context menu without dragging the row", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const placement = {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    };
    const parent = await apiClient.createTask(
      seedData.workspaceId,
      "Menu long-press parent",
      placement,
    );
    const child = await apiClient.createTask(
      seedData.workspaceId,
      "Menu long-press child",
      placement,
    );

    await testPage.goto(`/t/${parent.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await openPhoneTaskSwitcher(testPage, "click");

    const taskSheet = testPage.getByRole("dialog", { name: "Tasks" });
    const taskList = taskSheet.getByTestId("mobile-task-switcher-list");
    // The rendered order is the DOM order of the blocks inside the list.
    // Bounding-box comparisons are unreliable here: content-visibility rows
    // settle lazily, and a hidden desktop-sidebar copy of the tree duplicates
    // the test ids outside the sheet list.
    const orderOf = async () =>
      (
        await taskList
          .locator('[data-testid="sortable-task-block"]')
          .evaluateAll((els) => els.map((el) => el.getAttribute("data-task-id")))
      ).filter((id) => id === parent.id || id === child.id);
    // Wait until both rows are in the DOM: an empty before/after pair would
    // make the order assertion vacuous.
    await expect
      .poll(async () => await orderOf(), { timeout: 10_000 })
      .toEqual(expect.arrayContaining([parent.id, child.id]));
    const beforeOrder = await orderOf();
    expect(beforeOrder).toHaveLength(2);

    // Long-press the row: the TouchSensor arms at 250ms and the context menu
    // opens at ~700ms; opening the menu must cancel that drag.
    const cdp = await testPage.context().newCDPSession(testPage);
    const handle = taskList
      .locator(`[data-testid="sortable-task-block"][data-task-id="${child.id}"]`)
      .getByTestId("sortable-task-handle");
    await handle.scrollIntoViewIfNeeded();
    // Sheet scroll and Radix open animation settle on their own timers before
    // the handle box is measured.
    await dwell(testPage, 100, "library-timer", "sheet scroll settles before measuring the handle");
    const handleBox = await handle.boundingBox();
    if (!handleBox) throw new Error("drag source handle has no bounding box");
    const startX = handleBox.x + handleBox.width / 2;
    const startY = handleBox.y + handleBox.height / 2;
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchStart",
      touchPoints: [{ x: startX, y: startY }],
    });
    // Hold past the dnd-kit TouchSensor arming (250ms) and the long-press
    // contextmenu (~700ms) so the menu opens while the drag is live; the menu
    // must then cancel it.
    await dwell(
      testPage,
      1200,
      "library-timer",
      "long-press hold outlasts the 250ms sensor and ~700ms menu",
    );
    const menuContent = testPage.getByTestId("sidebar-task-action-sheet");
    await expect(menuContent.getByRole("button", { name: /color/i })).toBeVisible();
    await expect(taskList.getByTestId("nest-drop-zone")).toHaveCount(0);
    await expect(handle).not.toHaveCSS("opacity", "0.5");

    // Continue the original gesture into the fixed header without tapping an action.
    const heading = await menuContent.getByRole("heading", { name: "Task actions" }).boundingBox();
    if (!heading) throw new Error("no task actions heading");
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchMove",
      touchPoints: [{ x: heading.x + heading.width / 2, y: heading.y + heading.height / 2 }],
    });
    // Let dnd-kit's sensor process the move before the touch ends.
    await dwell(testPage, 100, "library-timer", "sensor move processing settles before touch end");
    await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });

    // The gesture ended inside the menu: no item action ran, the menu is
    // still open, and neither task was reordered or removed.
    await expect(menuContent).toBeVisible();
    await expect.poll(async () => await orderOf()).toEqual(beforeOrder);
    await expect.poll(async () => (await apiClient.getTask(child.id)).parent_id ?? "").toBe("");

    await menuContent.getByRole("button", { name: "Close", exact: true }).tap();
    await expect(menuContent).toBeHidden();
    const reopenBox = await handle.boundingBox();
    if (!reopenBox) throw new Error("drag source handle has no bounding box after close");
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchStart",
      touchPoints: [
        { x: reopenBox.x + reopenBox.width / 2, y: reopenBox.y + reopenBox.height / 2 },
      ],
    });
    try {
      await expect(menuContent.getByRole("button", { name: /color/i })).toBeVisible();
      await expect(taskList.getByTestId("nest-drop-zone")).toHaveCount(0);
    } finally {
      await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
    }

    await waitForFiniteAnimations(menuContent);
    await expect(menuContent.getByRole("heading", { name: "Task actions" })).toBeVisible();
    const color = menuContent.getByRole("button", { name: /color/i });
    const colorBox = await color.boundingBox();
    if (!colorBox) throw new Error("Color action has no bounding box");
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchStart",
      touchPoints: [{ x: colorBox.x + colorBox.width / 2, y: colorBox.y + colorBox.height / 2 }],
    });
    try {
      await dwell(testPage, 350, "library-timer", "hold the action past the drag activation delay");
      await expect(taskList.getByTestId("nest-drop-zone")).toHaveCount(0);
      await expect(handle).not.toHaveCSS("opacity", "0.5");
    } finally {
      await cdp.send("Input.dispatchTouchEvent", { type: "touchCancel", touchPoints: [] });
      await cdp.detach();
    }
    await expect.poll(orderOf).toEqual(beforeOrder);
  });
});
