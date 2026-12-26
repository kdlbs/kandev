import { test } from "../../fixtures/test-base";
import { saveSpriteResources } from "./sprite-resources-flow";

test("saves Sprite resources and shows them after reload", async ({
  testPage,
  apiClient,
  prCapture,
}) => {
  await saveSpriteResources(testPage, apiClient, prCapture, false);
});
