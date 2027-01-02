import { test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import { openCollectionSettingFromTaskCloud } from "./remote-metrics-collection-off-flow";

useRegularMode();

// @covers AC-PLATFORM-REMOTE-METRICS-001.1, AC-PLATFORM-REMOTE-METRICS-001.4
test("shows resources without the status bar setting and links to collection", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  await openCollectionSettingFromTaskCloud(
    { page: testPage, api: apiClient, seedData, capture: prCapture },
    false,
  );
});
