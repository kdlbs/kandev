import { test } from "../../fixtures/test-base";
import { checkToolImages } from "./tool-result-images.helpers";

test("tool images support phone previews and reload", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}, info) => {
  await checkToolImages(testPage, apiClient, seedData, info, prCapture);
});
