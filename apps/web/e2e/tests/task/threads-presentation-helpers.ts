import { expect, type Locator, type Page, type TestInfo } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { watchWs } from "../../helpers/causal-waits";
import { waitForLatestSessionDone } from "../../helpers/session";
import type { ThreadViewApi, ThreadViewDraftApi } from "../../../lib/types/http-user-settings";

export type ThreadPresentationSettings = {
  thread_views: ThreadViewApi[];
  thread_active_view_id: string;
  thread_view_draft: ThreadViewDraftApi | null;
};

export async function captureThreadSettings(
  apiClient: ApiClient,
): Promise<ThreadPresentationSettings> {
  const { settings } = await apiClient.getUserSettings();
  return {
    thread_views: settings.thread_views as ThreadViewApi[],
    thread_active_view_id: settings.thread_active_view_id as string,
    thread_view_draft: settings.thread_view_draft as ThreadViewDraftApi | null,
  };
}

export async function seedThreadPresentation(
  apiClient: ApiClient,
  presentation: {
    layout: "columns" | "grid";
    autoHideComposer?: boolean;
    maxChats?: number | null;
  },
) {
  await apiClient.saveUserSettings({
    thread_views: [
      {
        id: "view-presentation",
        name: "Presentation",
        task_scope: { mode: "all", task_ids: [] },
        filters: [],
        sort: { key: "title", direction: "asc" },
        max_columns: presentation.maxChats === undefined ? 5 : presentation.maxChats,
        layout: presentation.layout,
        auto_hide_composer: presentation.autoHideComposer ?? false,
      },
    ],
    thread_active_view_id: "view-presentation",
    thread_view_draft: null,
  });
}

export async function startPresentationThread(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  description = "/e2e:simple-message",
) {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  await waitForLatestSessionDone(apiClient, task.id, 1, `presentation turn for ${title}`);
  return task;
}

export async function openFullThreadView(page: Page, apiClient: ApiClient, seedData: SeedData) {
  const bravo = await startPresentationThread(apiClient, seedData, "Bravo");
  const charlie = await startPresentationThread(apiClient, seedData, "Charlie");
  await seedThreadPresentation(apiClient, { layout: "columns", maxChats: 2 });
  const gateway = watchWs(page);
  await Promise.all([gateway.waitForResponse("user.subscribe"), page.goto("/threads")]);
  const board = page.getByTestId("threads-board");
  const column = (id: string) => board.getByTestId(`thread-column-${id}`);
  const expectOrder = async (first: string, second: string) => {
    await expect
      .poll(async () => (await threadBoxes(board)).map((tile) => tile.id))
      .toEqual([first, second]);
  };
  await expectOrder(bravo.id, charlie.id);
  await expect(column(bravo.id).getByTestId("session-chat")).toBeVisible();
  async function createThread(title: string) {
    const [event, task] = await Promise.all([
      gateway.waitForEvent("task.created", { where: (payload) => payload.title === title }),
      startPresentationThread(apiClient, seedData, title),
    ]);
    expect(event.payload.task_id).toBe(task.id);
    return task.id;
  }
  return { board, column, bravoId: bravo.id, expectOrder, createThread };
}

export async function threadBoxes(board: Locator) {
  return board.locator("[data-thread-column-id]").evaluateAll((tiles) =>
    tiles.map((tile) => {
      const box = tile.getBoundingClientRect();
      return {
        id: tile.getAttribute("data-thread-column-id"),
        x: box.x,
        y: box.y,
        width: box.width,
        height: box.height,
      };
    }),
  );
}

export async function expectTwoRows(board: Locator) {
  await expect
    .poll(async () => {
      const [first, second, third] = await threadBoxes(board);
      return (
        first &&
        second &&
        third &&
        Math.abs(first.x - second.x) < 1 &&
        second.y > first.y + first.height &&
        third.x > first.x &&
        Math.abs(first.y - third.y) < 1
      );
    })
    .toBe(true);
}

export async function capturePresentation(page: Page, testInfo: TestInfo, name: string) {
  const path = testInfo.outputPath(`${name}.png`);
  await page.screenshot({ path, animations: "disabled" });
  await testInfo.attach(name, { path, contentType: "image/png" });
}
