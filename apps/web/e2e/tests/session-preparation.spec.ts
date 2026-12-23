import { test } from "../fixtures/test-base";
import { checkPreparation } from "./session-preparation-helpers";

test("shows checkout progress before chat and recovers on retry", async ({
  testPage,
  apiClient,
  seedData,
}, info) => {
  await checkPreparation(testPage, apiClient, seedData, info);
});
