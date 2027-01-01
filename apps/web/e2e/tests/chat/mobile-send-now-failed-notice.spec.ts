import { test } from "../../fixtures/test-base";
import { exerciseSendNowFailedNotice } from "../../helpers/send-now-failed-notice";

test("shows a persisted Send Now failure warning on a phone", async ({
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
    mobile: true,
  });
});
