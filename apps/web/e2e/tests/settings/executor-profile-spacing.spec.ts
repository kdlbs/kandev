import { test } from "../../fixtures/test-base";
import {
  expectExecutorProfileCardsSeparated,
  expectExecutorProfileGroupsSeparated,
} from "./executor-profile-spacing-helpers";

test.describe("executor profile card spacing", () => {
  test("separates cards on edit and create pages", async ({ seedData, testPage }) => {
    await testPage.goto(`/settings/executors/${seedData.worktreeExecutorProfileId}`);
    await expectExecutorProfileGroupsSeparated(testPage);
    await testPage.getByRole("tab", { name: "Environment" }).click();
    await expectExecutorProfileGroupsSeparated(testPage);

    await testPage.goto("/settings/executors/new/worktree");
    await expectExecutorProfileCardsSeparated(testPage);
  });
});
