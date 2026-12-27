import { test } from "../../fixtures/test-base";
import { checkCompletionGuidance } from "./completion-guidance-helpers";

test("restores the saved signal when Analysis gains a destination", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}, testInfo) => {
  await checkCompletionGuidance({
    page: testPage,
    api: apiClient,
    workspace: seedData.workspaceId,
    testInfo,
    touch: false,
    capture: prCapture,
  });
});
