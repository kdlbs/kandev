import { test } from "../../fixtures/test-base";
import { checkToolImages } from "./tool-result-images.helpers";

test("tool images survive live delivery, replay and reload", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}, info) => {
  await checkToolImages(testPage, apiClient, seedData, info, prCapture);
});
