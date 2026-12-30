import { test } from "../../fixtures/test-base";
import { configureDevcontainer } from "./devcontainer-profile-helpers";

test("configures a development container profile on mobile", async ({
  apiClient,
  prCapture,
  testPage,
}) => {
  await configureDevcontainer(testPage, apiClient, prCapture, "mobile");
});
