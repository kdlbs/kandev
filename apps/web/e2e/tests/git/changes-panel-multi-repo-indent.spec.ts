import { test } from "../../fixtures/test-base";
import { exerciseRepositoryChanges } from "./changes-panel-roots";

// @covers AC-UI-CHANGES-ROOTS-001.6
test("groups both trees, actions and pull requests under each repository", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  test.setTimeout(180_000);
  await testPage.setViewportSize({ width: 1640, height: 1280 });
  await exerciseRepositoryChanges({ testPage, apiClient, seedData, backend, prCapture }, false);
});
