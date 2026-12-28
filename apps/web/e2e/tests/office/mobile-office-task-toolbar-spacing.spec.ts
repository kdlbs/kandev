import { expect, test } from "../../fixtures/office-fixture";
import { requireBox } from "../../helpers/layout-assertions";
import { openMobileOfficeBoard } from "../../helpers/office-mobile-board";

test.describe("Office task toolbar spacing on mobile", () => {
  test("keeps toolbar actions 16 pixels above the board", async ({ testPage }) => {
    await testPage.goto("/office/tasks");
    await openMobileOfficeBoard(testPage);

    const toolbar = testPage.getByTestId("office-task-toolbar");
    const board = testPage.getByTestId("mobile-task-board");
    await expect(toolbar).toBeVisible();
    await expect(board).toBeVisible();

    const [toolbarBox, boardBox] = await Promise.all([
      requireBox(toolbar, "Office task toolbar"),
      requireBox(board, "Office task board"),
    ]);
    expect(boardBox.y - (toolbarBox.y + toolbarBox.height)).toBeCloseTo(16, 0);
  });
});
