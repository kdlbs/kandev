import { test } from "../../fixtures/test-base";
import {
  checkImmediateDelete,
  checkLateDeleteFailureAfterNavigation,
} from "./sidebar-immediate-delete-helpers";

test("delete shows a busy row, recovers on failure, and removes on success", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  await checkImmediateDelete({ page: testPage, api: apiClient, seed: seedData, mobile: true });
});

test("phone Tasks page reports a late delete failure after navigating away", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  await testPage.setViewportSize({ width: 360, height: 780 });
  await checkLateDeleteFailureAfterNavigation({
    page: testPage,
    api: apiClient,
    seed: seedData,
  });
});
