import { expect, type Page } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { closeTaskListingPanel, openTaskListingPanel } from "../../helpers/task-listing-toolbar";
import { waitForHttp } from "../../helpers/causal-waits";
import type { SidebarTaskQuery } from "../../../lib/types/http";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";

export const SIDEBAR_QUERY_PATH = /\/api\/v1\/workspaces\/[^/]+\/sidebar\/query(?:\?|$)/;

export async function waitForListPreview(page: Page) {
  await waitForFiniteAnimations(page.locator("body"));
  await expect(page.getByText("Kandev update available", { exact: true })).toBeHidden({
    timeout: 15_000,
  });
}

export async function expectDesktopListControls(page: Page) {
  await expect(page.getByTestId("tasks-list-view")).toBeVisible();
  await expect(page.getByTestId("tasks-list-search")).toBeVisible();
  const filters = await openTaskListingPanel(page, "filter");
  await expect(filters.getByTestId("tasks-list-archive-modes")).toBeVisible();
  await closeTaskListingPanel(page, "filter");
  const display = await openTaskListingPanel(page, "display");
  await expect(display.getByTestId("tasks-list-sort")).toBeVisible();
  await expect(display.getByTestId("tasks-list-group")).toBeVisible();
  await closeTaskListingPanel(page, "display");
}

export async function expectSidebarReadFailure(page: Page) {
  // A cold sidebar read can spend 30 seconds recovering before offering manual retry.
  await expect(page.getByTestId("sidebar-task-page-load-error")).toBeVisible({ timeout: 35_000 });
}

export async function openPhoneList(page: Page) {
  await page.setViewportSize({ width: 393, height: 852 });
  const mobile = new MobileKanbanPage(page);
  await mobile.goto();
  await mobile.viewOptionsButton.tap();
  const options = page.getByRole("dialog", { name: "View options" });
  await options.getByRole("radio", { name: "List", exact: true }).tap();
  await expect(page.getByTestId("sidebar-view-chip-row")).toBeVisible();
}

export function waitForSidebarQuery(page: Page, predicate: (query: SidebarTaskQuery) => boolean) {
  return waitForHttp(page, "POST", SIDEBAR_QUERY_PATH, {
    predicate: (response) => {
      try {
        return predicate(response.request().postDataJSON() as SidebarTaskQuery);
      } catch {
        return false;
      }
    },
  });
}

export async function savePhoneWorkspaceView(
  apiClient: ApiClient,
  workspaceId: string,
  view: Record<string, unknown>,
) {
  const id = String(view.id);
  await apiClient.saveUserSettings({
    sidebar_view_state: {
      workspace_id: workspaceId,
      views: [
        {
          id: "view-all-tasks",
          name: "All tasks",
          filters: [],
          sort: { key: "state", direction: "asc" },
          group: "none",
          group_indent: true,
          collapsed_groups: [],
        },
        view,
      ],
      active_view_id: id,
      draft: null,
    },
  });
}
