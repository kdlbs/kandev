import { test } from "../../fixtures/test-base";
import { runStreamGapJourney } from "./stream-gap-helpers";

test.use({ locale: "en-US", timezoneId: "UTC" });

test.describe("agent stream gap catch-up on a phone", () => {
  test.describe.configure({ retries: 0 });

  test("recovers two delayed wakes without a message", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(180_000);
    await runStreamGapJourney({
      page: testPage,
      apiClient,
      seedData,
      backend,
      prCapture,
      messageDuringGap: false,
      surface: "phone",
    });
  });

  test("keeps two delayed wakes above a message sent during the gap", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(180_000);
    await runStreamGapJourney({
      page: testPage,
      apiClient,
      seedData,
      backend,
      prCapture,
      messageDuringGap: true,
      surface: "phone",
    });
  });
});
