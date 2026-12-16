import { expect, test } from "../../fixtures/test-base";
import { KanbanPage } from "../../pages/kanban-page";
import {
  LONG_SUMMARY_DESCRIPTION,
  allowCanonicalTaskReads,
  blockCanonicalTaskReads,
  expectSummarySnapshotWire,
  openDesktopEditFromBoard,
  retryHydration,
  saveTitleOnly,
  seedLongDescriptionTask,
} from "./board-summary-edit-hydration-helpers";

test.describe("board summary edit hydration", () => {
  test("hydrates canonical details, blocks pre-hydration submit, and preserves a long description on a title-only edit", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    const task = await seedLongDescriptionTask(
      apiClient,
      seedData,
      "Board summary long description",
    );
    const kanban = new KanbanPage(testPage);
    await kanban.goto(seedData.workflowId);
    await expect(kanban.taskCard(task.id)).toBeVisible();
    await expectSummarySnapshotWire(testPage, backend.baseUrl, seedData.workflowId);

    await blockCanonicalTaskReads(testPage, task.id);
    const dialog = await openDesktopEditFromBoard(testPage, task.id);
    await expect(testPage.getByTestId("edit-task-hydration-error")).toBeVisible();
    await allowCanonicalTaskReads(testPage, task.id);
    await retryHydration(testPage, dialog);
    await saveTitleOnly(testPage, dialog, task.id, "Board summary title only", false);

    const canonical = await apiClient.getTask(task.id);
    expect(canonical.title).toBe("Board summary title only");
    expect(canonical.description).toBe(LONG_SUMMARY_DESCRIPTION);
  });

  test("renders an active /t/:id task canonically even when the sidebar page is bounded", async ({
    apiClient,
    seedData,
    testPage,
  }) => {
    const task = await seedLongDescriptionTask(apiClient, seedData, "Task detail canonical task");
    await testPage.goto(`/t/${task.id}`);
    await expect(testPage.getByTestId("task-topbar")).toBeVisible();
    await expect
      .poll(async () =>
        testPage.evaluate(
          (taskId) =>
            (
              window as Window & {
                __KANDEV_E2E_STORE__?: {
                  getState: () => {
                    taskOverview: { byId: Record<string, { description?: string }> };
                  };
                };
              }
            ).__KANDEV_E2E_STORE__?.getState().taskOverview.byId[taskId]?.description ?? "",
          task.id,
        ),
      )
      .toBe(LONG_SUMMARY_DESCRIPTION);
  });
});
