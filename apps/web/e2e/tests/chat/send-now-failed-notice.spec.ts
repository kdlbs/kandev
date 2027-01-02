import { test } from "../../fixtures/test-base";
import { exerciseSendNowFailedNotice } from "../../helpers/send-now-failed-notice";

test("shows a persisted warning after a failed Send Now attempt", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}, testInfo) => {
  await exerciseSendNowFailedNotice({
    page: testPage,
    apiClient,
    seedData,
    testInfo,
    prCapture,
    mobile: false,
  });
});
