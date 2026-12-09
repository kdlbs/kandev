import { expect, test } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import {
  LONG_SUMMARY_DESCRIPTION,
  allowCanonicalTaskReads,
  blockCanonicalTaskReads,
  openMobileEditFromDrawer,
  retryHydration,
  saveTitleOnly,
  seedLongDescriptionTask,
} from "./board-summary-edit-hydration-helpers";

test.describe("mobile board summary edit hydration", () => {
  test("phone drawer edit blocks until canonical hydration, retries, and preserves the long description", async ({
    apiClient,
    seedData,
    testPage,
  }) => {
    const task = await seedLongDescriptionTask(
      apiClient,
      seedData,
      "Mobile summary long description",
    );
    await testPage.goto(`/t/${task.id}`);
    await new SessionPage(testPage).waitForLoad();

    await blockCanonicalTaskReads(testPage, task.id);
    const dialog = await openMobileEditFromDrawer(testPage, task.id);
    await expect(testPage.getByTestId("edit-task-hydration-error")).toBeVisible();
    await allowCanonicalTaskReads(testPage, task.id);
    await retryHydration(testPage, dialog);
    await saveTitleOnly(testPage, dialog, task.id, "Mobile summary title only", true);

    const canonical = await apiClient.getTask(task.id);
    expect(canonical.title).toBe("Mobile summary title only");
    expect(canonical.description).toBe(LONG_SUMMARY_DESCRIPTION);
  });
});
