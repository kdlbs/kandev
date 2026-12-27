import { test } from "../../fixtures/test-base";
import { verifyLocalMarkdownLinks } from "../../helpers/local-markdown-links";
test("opens original local links and images on a phone", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180000);
  await verifyLocalMarkdownLinks(testPage, apiClient, seedData);
});
