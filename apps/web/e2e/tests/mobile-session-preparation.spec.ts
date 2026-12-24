import { test } from "../fixtures/test-base";
import { checkPreparation } from "./session-preparation-helpers";

test("shows checkout progress and touch details before chat", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}, info) => {
  await checkPreparation(testPage, apiClient, seedData, info, prCapture);
});
