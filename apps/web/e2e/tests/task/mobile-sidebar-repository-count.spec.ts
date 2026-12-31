import { test, expect } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import {
  LONG_REPOSITORY_NAME,
  REPOSITORY_NAMES,
  seedRepositoryCountTasks,
  showSidebarView,
} from "./sidebar-repository-count-helpers";
import {
  readPreviousSidebarViewState,
  restoreSidebarViewState,
} from "./sidebar-running-first-activity-sort-helpers";

// @covers AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.18 AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.20
test("the phone task menu names the repositories that the row counts", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  const previous = await readPreviousSidebarViewState(apiClient, seedData.workspaceId);
  const tasks = await seedRepositoryCountTasks(apiClient, seedData, backend.tmpDir);
  try {
    await showSidebarView(apiClient, seedData.workspaceId, "none");
    await testPage.goto(`/t/${tasks.one.id}`);
    const list = await openPhoneTaskSwitcher(testPage);
    const row = (id: string) => list.locator(`[data-task-row-id="${id}"]`);
    const sheet = testPage.getByTestId("sidebar-task-action-sheet");
    const names = sheet.getByTestId("task-menu-repositories").getByRole("listitem");
    const openMenu = async (id: string) => {
      await row(id).getByRole("button", { name: "Task actions" }).tap();
      await expect(sheet).toBeVisible();
      await waitForFiniteAnimations(sheet);
    };
    const closeMenu = async () => {
      await sheet.getByRole("button", { name: "Close" }).tap();
      await expect(sheet).toBeHidden();
    };

    const count = row(tasks.three.id).getByTestId("task-repository-count");
    await expect(count).toHaveText("+2");
    await expect(row(tasks.long.id).getByTestId("task-repository-count")).toBeInViewport();
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot("mobile-sidebar-repository-count", {
      caption: "The phone task switcher counts the other repositories of a task.",
    });

    await openMenu(tasks.three.id);
    await expect(names).toHaveText(REPOSITORY_NAMES);
    await prCapture.screenshot("mobile-task-menu-repositories", {
      caption: "The phone task menu names every repository of the task.",
    });
    await closeMenu();

    await openMenu(tasks.long.id);
    await expect(names).toHaveText([LONG_REPOSITORY_NAME, "cloud-api"]);
    await assertNoDocumentHorizontalOverflow(testPage);
    await closeMenu();

    await openMenu(tasks.one.id);
    await expect(names).toHaveCount(0);
    await closeMenu();

    await count.tap();
    await expect(testPage).toHaveURL(new RegExp(`/t/${tasks.three.id}`));
  } finally {
    await restoreSidebarViewState(apiClient, seedData.workspaceId, previous);
  }
});
